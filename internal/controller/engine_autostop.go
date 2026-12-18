/*
Copyright 2026 Firebolt Analytics.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package controller

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strconv"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	computev1alpha1 "github.com/firebolt-db/firebolt-kubernetes-operator/api/v1alpha1"
)

// AutoStop defaults applied when the corresponding spec fields are unset.
// Mirroring the kubebuilder defaults here keeps unit tests that build specs
// as Go literals consistent with CRD-loaded specs.
const (
	DefaultAutoStopIdleTimeout  = 30 * time.Minute
	DefaultAutoStopPollInterval = 1 * time.Minute
	DefaultAutoStopIdleReplicas = int32(0)
	// MinimumAutoStopDeadlineRequeue prevents an untrusted idle-duration
	// sample from forcing a hot reconcile loop near the idle deadline.
	MinimumAutoStopDeadlineRequeue = time.Second
	// DefaultAutoStopWakeTTL limits the age of a previously unaccepted demand.
	DefaultAutoStopWakeTTL = 5 * time.Minute
	// WakeProtectionMultiplier allows startup and handoff beyond two idle windows.
	// A 25-second idle timeout gives 150 seconds, exceeding the 120-second hold.
	WakeProtectionMultiplier = 6
)

// AutoStop reason tokens written to status.autoStopReason. Constants
// are defined in one place so reconciler code, tests, and documentation
// share the exact spelling.
const (
	AutoStopReasonDisabled       = "Disabled"
	AutoStopReasonScheduleActive = "ScheduleActive"
	AutoStopReasonStopped        = "Stopped"
	AutoStopReasonActivity       = "ActivityObserved"
	AutoStopReasonScrapeFailed   = "ScrapeFailed"
	AutoStopReasonIdle           = "Idle"
	AutoStopReasonWakeRequested  = "WakeRequested"
	// AutoStopReasonNotSafeToStop covers an engine whose idle timeout has
	// elapsed while a pod still reports work that a stop would interrupt,
	// such as maintenance.
	AutoStopReasonNotSafeToStop = "NotSafeToStop"
	// AutoStopReasonInitializing covers the first quiet observation on
	// an engine that has no LastActivityTime yet: there is nothing to
	// measure idleFor against, so the decision is "anchor the timestamp
	// and observe again". Distinct from ActivityObserved, which carries
	// the stronger claim that the most recent scrape saw running queries.
	AutoStopReasonInitializing = "Initializing"
)

// AutoStopObservation is the runtime input the autoStop consumes each
// cycle, sourced from a metric scrape over the active generation's pods
// and from wake demand reported by the gateways' wake agents.
type AutoStopObservation struct {
	// ActiveQueries is the point-in-time activity input used by the pure
	// decision model. Production reconciliation derives activity from the
	// Engine's retained idle-duration metric instead.
	ActiveQueries int64

	// ScrapeFailed indicates the metric scrape itself failed (network
	// error, missing metric, RBAC failure). When true the autoStop
	// conservatively treats this as "activity observed" so a broken probe
	// never trips an unintended scale-down.
	ScrapeFailed bool

	// NotSafeToStop indicates that at least one pod of the active generation
	// reported it is not safe to stop. It vetoes idle scale-down without
	// counting as activity: maintenance does not reset the engine's idle
	// duration, so the engine stops at the first check after the work ends.
	NotSafeToStop bool

	// WakeRequestedAt is the most recent moment any gateway received a
	// query for this engine while it had no ready endpoints, as reported
	// by the wake agents and cached by WakeDemandTracker. Nil when no
	// gateway has asked for it recently. The autoStop treats a value
	// within DefaultAutoStopWakeTTL of now as a request to immediately
	// scale up to ActiveReplicas.
	//
	// A timestamp rather than a live count of waiting requests: the client
	// that triggered the wake may well have given up before the operator
	// polled, and its having asked is still the reason to start the
	// engine.
	WakeRequestedAt *time.Time
}

// AutoStopDecision is the output of computeAutoStopDecision and is
// applied by the reconciler: DesiredReplicas may be patched onto
// spec.replicas; activity and accepted wake timestamps may be written to status.
type AutoStopDecision struct {
	// DesiredReplicas is the value spec.replicas should converge to. Equal
	// to the current replica count when no scale change is needed.
	DesiredReplicas int32

	// ScaleAction is true when DesiredReplicas != current spec.replicas.
	ScaleAction bool

	// Reason is the token written to status.autoStopReason.
	Reason string

	// RequeueAfter is the suggested delay before the next autoStop
	// evaluation. Zero means "use the controller's default requeue".
	RequeueAfter time.Duration

	// NewLastActivityTime, when non-nil, is the value to write to
	// status.lastActivityTime. Nil means leave the existing value alone.
	NewLastActivityTime *metav1.Time

	// NewLastWakeDemandTime and NewWakeProtectionUntil must be persisted
	// together before changing replicas.
	NewLastWakeDemandTime  *metav1.Time
	NewWakeProtectionUntil *metav1.Time
}

// computeAutoStopDecision is the pure decision function. It is independent
// of the K8s client and of the wall clock so tests drive it with synthetic
// observations and timestamps.
//
// Precedence (intentional, top-down):
//
//  1. AutoStop disabled or unset → no decision (DesiredReplicas left at
//     spec.Replicas, Reason=Disabled).
//  2. An active schedule window owns the replica target.
//  3. Fresh demand wakes a stopped engine; otherwise it stays stopped.
//  4. Scrape failure or activity refreshes LastActivityTime.
//  5. Accepted wake demand vetoes idle scale-down until its protection expires.
//  6. Otherwise evaluate ordinary idle policy; an engine that is not safe to
//     stop stays up once its idle timeout has elapsed.
func computeAutoStopDecision(
	spec *computev1alpha1.FireboltEngineSpec,
	autoStop *computev1alpha1.AutoStopSpec,
	status *computev1alpha1.FireboltEngineStatus,
	obs AutoStopObservation,
	now time.Time,
) (result AutoStopDecision) {
	if autoStop == nil || !autoStop.Enabled {
		return AutoStopDecision{
			DesiredReplicas: spec.Replicas,
			Reason:          AutoStopReasonDisabled,
		}
	}

	as := autoStop
	pollInterval := DefaultAutoStopPollInterval
	if as.PollInterval != nil && as.PollInterval.Duration > 0 {
		pollInterval = max(as.PollInterval.Duration, computev1alpha1.MinAutoStopPollInterval)
	}
	idleReplicas := DefaultAutoStopIdleReplicas
	if as.IdleReplicas != nil {
		idleReplicas = *as.IdleReplicas
	}

	// Accepted demand outlives the poller's cache, which deliberately drops
	// running engines. Use the original stamp so a replay cannot renew protection.
	idleTimeout := DefaultAutoStopIdleTimeout
	if as.IdleTimeout != nil && as.IdleTimeout.Duration > 0 {
		idleTimeout = as.IdleTimeout.Duration
	}
	protection := wakeProtectionDuration(idleTimeout)
	wake := status.LastWakeDemandTime
	deadline := status.WakeProtectionUntil
	demand := freshWakeDemand(status, obs.WakeRequestedAt, now)
	newDemand := demand != nil
	if newDemand {
		stamp := metav1.NewTime(*demand)
		wake = &stamp
		// Acceptance is independent of the capacity policy chosen below.
		expires := stamp.Add(protection)
		// metav1.Time is persisted at whole-second precision. Round up so a
		// fractional idle timeout neither loses grace nor fails read-back validation.
		if expires.Nanosecond() != 0 {
			expires = expires.Truncate(time.Second).Add(time.Second)
		}
		until := metav1.NewTime(expires)
		deadline = &until
		defer func() {
			result.NewLastWakeDemandTime = &stamp
			result.NewWakeProtectionUntil = &until
		}()
	}
	protected := wake != nil && deadline != nil && !wake.After(now) && now.Before(deadline.Time)

	if scheduleActive(as.Schedule, now) {
		return decisionWithScale(spec.Replicas, as.ActiveReplicas, AutoStopReasonScheduleActive, pollInterval)
	}

	if spec.Replicas == 0 {
		if newDemand || protected {
			return decisionWithScale(0, as.ActiveReplicas, AutoStopReasonWakeRequested, pollInterval)
		}
		return AutoStopDecision{
			DesiredReplicas: 0,
			Reason:          AutoStopReasonStopped,
			RequeueAfter:    pollInterval,
		}
	}

	if obs.ScrapeFailed {
		// Refresh LastActivityTime alongside the no-scale decision: a
		// scrape-failure window must look just as un-idle to the next
		// successful poll as a window full of activity would. Without
		// this, T0 stamps lastActivity, scrapes fail for >IdleTimeout,
		// the first quiet success then computes idleFor from T0 and
		// scales down on a single observation that had no preceding
		// reliable signal. Stamping here makes the safety guarantee
		// hold across the whole failure window, not just within a
		// single decision.
		nowMeta := metav1.NewTime(now)
		return AutoStopDecision{
			DesiredReplicas:     spec.Replicas,
			Reason:              AutoStopReasonScrapeFailed,
			RequeueAfter:        pollInterval,
			NewLastActivityTime: &nowMeta,
		}
	}

	if obs.ActiveQueries > 0 {
		nowMeta := metav1.NewTime(now)
		return AutoStopDecision{
			DesiredReplicas:     spec.Replicas,
			Reason:              AutoStopReasonActivity,
			RequeueAfter:        pollInterval,
			NewLastActivityTime: &nowMeta,
		}
	}

	// A bounded grace period vetoes idle shutdown, without suppressing the
	// schedule target or the activity/failure bookkeeping above.
	if protected {
		return decisionWithScale(spec.Replicas, spec.Replicas, AutoStopReasonWakeRequested,
			min(pollInterval, deadline.Sub(now)))
	}

	if status.LastActivityTime == nil {
		nowMeta := metav1.NewTime(now)
		return AutoStopDecision{
			DesiredReplicas:     spec.Replicas,
			Reason:              AutoStopReasonInitializing,
			RequeueAfter:        pollInterval,
			NewLastActivityTime: &nowMeta,
		}
	}

	idleFor := now.Sub(status.LastActivityTime.Time)
	if idleFor >= idleTimeout && spec.Replicas > idleReplicas {
		if obs.NotSafeToStop {
			// Not activity: no new LastActivityTime, so the idle history
			// survives and the engine stops once it is safe to stop.
			return AutoStopDecision{
				DesiredReplicas: spec.Replicas,
				Reason:          AutoStopReasonNotSafeToStop,
				RequeueAfter:    pollInterval,
			}
		}
		return decisionWithScale(spec.Replicas, idleReplicas, AutoStopReasonIdle, pollInterval)
	}

	return AutoStopDecision{
		DesiredReplicas: spec.Replicas,
		Reason:          AutoStopReasonActivity,
		RequeueAfter:    pollInterval,
	}
}

// freshWakeDemand returns a request that still needs durable acceptance.
func freshWakeDemand(status *computev1alpha1.FireboltEngineStatus, demand *time.Time, now time.Time) *time.Time {
	wake := status.LastWakeDemandTime
	deadline := status.WakeProtectionUntil
	// A schema can retain the demand while pruning its deadline. That pair
	// was never accepted: retry the original fresh request, even after cache
	// eviction or restart. A complete pair remains the replay watermark.
	if deadline == nil && wake != nil && (demand == nil || demand.Before(wake.Time)) {
		demand = &wake.Time
	}
	fresh := demand != nil && !demand.After(now) &&
		now.Sub(*demand) < DefaultAutoStopWakeTTL &&
		(wake == nil || demand.After(wake.Time) || (deadline == nil && demand.Equal(wake.Time)))
	if fresh {
		return demand
	}
	return nil
}

// Saturate durations too large to multiply without overflowing time.Duration.
func wakeProtectionDuration(idleTimeout time.Duration) time.Duration {
	if idleTimeout > time.Duration(math.MaxInt64)/WakeProtectionMultiplier {
		return time.Duration(math.MaxInt64)
	}
	return WakeProtectionMultiplier * idleTimeout
}

// wakeDemand returns the configured demand source, or a no-op when unset.
// Tolerating nil keeps every existing unit test that builds a bare
// FireboltEngineReconciler working without opting into wake.
func (r *FireboltEngineReconciler) wakeDemand() WakeDemandSource {
	if r.WakeDemand == nil {
		return NoWakeDemand{}
	}
	return r.WakeDemand
}

func decisionWithScale(current, desired int32, reason string, requeue time.Duration) AutoStopDecision {
	return AutoStopDecision{
		DesiredReplicas: desired,
		ScaleAction:     desired != current,
		Reason:          reason,
		RequeueAfter:    requeue,
	}
}

func decideAutoStopWithEngineIdle(
	spec *computev1alpha1.FireboltEngineSpec,
	autoStop *computev1alpha1.AutoStopSpec,
	status *computev1alpha1.FireboltEngineStatus,
	obs AutoStopObservation,
	idleDuration *time.Duration,
	now time.Time,
) AutoStopDecision {
	decisionStatus := *status
	var observedLastActivity *metav1.Time
	if idleDuration != nil {
		observed := now.Add(-*idleDuration)
		observedMeta := metav1.NewTime(observed)
		if status.LastActivityTime == nil || observedMeta.After(status.LastActivityTime.Time) {
			decisionStatus.LastActivityTime = &observedMeta
			observedLastActivity = &observedMeta
		}
	}

	decision := computeAutoStopDecision(spec, autoStop, &decisionStatus, obs, now)
	if observedLastActivity != nil {
		decision.NewLastActivityTime = observedLastActivity
	}

	if idleDuration != nil && decision.Reason == AutoStopReasonActivity &&
		decisionStatus.LastActivityTime != nil {
		idleTimeout := DefaultAutoStopIdleTimeout
		if autoStop.IdleTimeout != nil && autoStop.IdleTimeout.Duration > 0 {
			idleTimeout = autoStop.IdleTimeout.Duration
		}
		remaining := idleTimeout - now.Sub(decisionStatus.LastActivityTime.Time)
		if remaining > 0 {
			deadlineRequeue := max(remaining, MinimumAutoStopDeadlineRequeue)
			if decision.RequeueAfter == 0 || deadlineRequeue < decision.RequeueAfter {
				decision.RequeueAfter = deadlineRequeue
			}
		}
	}

	return decision
}

// scheduleActive reports whether `now` falls inside any of the configured
// always-on windows, evaluated in UTC. An empty window list returns false.
//
// For midnight-crossing windows (End < Start) the post-midnight tail is
// anchored to the day on which Start fell, NOT the wall-clock day at `now`.
// e.g., a window {Start: "22:00", End: "02:00", Days: ["Wed"]} matches Thu
// 01:00 UTC because that minute belongs to Wednesday's window even though
// the calendar weekday at `now` reads Thu. The doc on ScheduleWindow.Days
// is the contract this implements.
func scheduleActive(windows []computev1alpha1.ScheduleWindow, now time.Time) bool {
	if len(windows) == 0 {
		return false
	}
	utc := now.UTC()
	today := weekdayCode(utc.Weekday())
	yesterday := weekdayCode(utc.Add(-24 * time.Hour).Weekday())
	minute := utc.Hour()*60 + utc.Minute()
	for _, w := range windows {
		startMin, ok := parseHHMM(w.Start)
		if !ok {
			continue
		}
		endMin, ok := parseHHMM(w.End)
		if !ok {
			continue
		}
		if !windowContains(startMin, endMin, minute) {
			continue
		}
		// Resolve the window's anchor day. Crosses midnight AND we're in
		// the post-midnight tail (minute < endMin) → window started
		// yesterday; otherwise → window started today.
		anchorDay := today
		if endMin < startMin && minute < endMin {
			anchorDay = yesterday
		}
		if dayMatches(w.Days, anchorDay) {
			return true
		}
	}
	return false
}

func dayMatches(days []computev1alpha1.ScheduleDay, today computev1alpha1.ScheduleDay) bool {
	if len(days) == 0 {
		return true
	}
	for _, d := range days {
		if d == today {
			return true
		}
	}
	return false
}

func weekdayCode(d time.Weekday) computev1alpha1.ScheduleDay {
	switch d {
	case time.Monday:
		return "Mon"
	case time.Tuesday:
		return "Tue"
	case time.Wednesday:
		return "Wed"
	case time.Thursday:
		return "Thu"
	case time.Friday:
		return "Fri"
	case time.Saturday:
		return "Sat"
	case time.Sunday:
		return "Sun"
	}
	return ""
}

// parseHHMM parses an "HH:MM" string into a minute-of-day offset (0-1439).
// Returns false on any structural malformity; the CRD pattern catches this
// at admission, this is a defense-in-depth parse for tests and edge cases.
func parseHHMM(s string) (int, bool) {
	if len(s) != 5 || s[2] != ':' {
		return 0, false
	}
	for i, c := range s {
		if i == 2 {
			continue
		}
		if c < '0' || c > '9' {
			return 0, false
		}
	}
	h := int(s[0]-'0')*10 + int(s[1]-'0')
	m := int(s[3]-'0')*10 + int(s[4]-'0')
	if h > 23 || m > 59 {
		return 0, false
	}
	return h*60 + m, true
}

// windowContains reports whether minute (0-1439) is inside [start, end). When
// end < start the window is treated as crossing midnight: it is inside on
// either side of 00:00. start == end is an empty window (returns false) so
// the user cannot accidentally configure a 24h pin via a degenerate window.
func windowContains(start, end, minute int) bool {
	if start == end {
		return false
	}
	if start < end {
		return minute >= start && minute < end
	}
	return minute >= start || minute < end
}

// autoStopStepResult is what runAutoStop reports back to Reconcile.
type autoStopStepResult struct {
	// Decision is the raw decision the pure function produced; useful for
	// tests asserting on Reason without re-deriving it from status.
	Decision AutoStopDecision
	// Patched is true when this step mutated spec.replicas. The caller
	// should expect a follow-up reconcile from the FireboltEngine watch.
	Patched bool
	// RequeueAfter is the suggested follow-up requeue delay; the caller
	// merges it with the main reconcile's RequeueAfter (smallest wins).
	RequeueAfter time.Duration
}

// runAutoStop is the runtime entry point: it scrapes the idle-duration and
// stop-readiness metrics, invokes decideAutoStopWithEngineIdle, and applies
// the decision to the cluster. Returns a no-op result when autoStop is
// disabled or the engine is mid-rollout.
//
// Why only PhaseStable / PhaseStopped: scaling decisions during a
// transition would race with the blue-green flow. Patching spec.replicas
// while computeCreating is waiting for pods to come up would either
// abandon the in-flight generation (spec drift triggers a fresh bump in
// computeCreating) or, worse, cause the autoStop and the rollout to
// fight over the same field. Letting transitions complete first keeps
// the state machine deterministic.
func (r *FireboltEngineReconciler) runAutoStop(
	ctx context.Context,
	engine *computev1alpha1.FireboltEngine,
	classInfo *FireboltEngineClassInfo,
) (autoStopStepResult, error) {
	// AutoStop resolves engine-if-set → class-if-set → nil (disabled),
	// so an engine inherits its class's autoStop policy when it declares
	// none of its own.
	autoStop := effectiveAutoStop(&engine.Spec, classInfo)
	if autoStop == nil || !autoStop.Enabled {
		// AutoStop is off. Clear stale autoStop-driven fields from a
		// previous active cycle so audit tooling never sees values that
		// no longer correspond to a running autoStop. LastScaledAt is
		// left untouched: the doc treats it as historical audit metadata.
		// LastActivityTime is cleared per its API doc contract.
		statusDirty := false
		if engine.Status.AutoStopReason != AutoStopReasonDisabled {
			engine.Status.AutoStopReason = AutoStopReasonDisabled
			statusDirty = true
		}
		if engine.Status.LastActivityTime != nil {
			engine.Status.LastActivityTime = nil
			statusDirty = true
		}
		if engine.Status.LastWakeDemandTime != nil {
			engine.Status.LastWakeDemandTime = nil
			statusDirty = true
		}
		if engine.Status.WakeProtectionUntil != nil {
			engine.Status.WakeProtectionUntil = nil
			statusDirty = true
		}
		if statusDirty {
			if err := r.updateStatus(ctx, engine); err != nil {
				return autoStopStepResult{}, fmt.Errorf("autoStop: clearing stale status: %w", err)
			}
		}
		return autoStopStepResult{}, nil
	}
	if engine.Status.Phase != computev1alpha1.PhaseStable &&
		engine.Status.Phase != computev1alpha1.PhaseStopped {
		return autoStopStepResult{}, nil
	}

	log := logf.FromContext(ctx).WithValues("engine", engine.Name, "component", "autoStop")

	obs := AutoStopObservation{
		WakeRequestedAt: r.wakeDemand().LastDemand(engine.Namespace, engine.Name),
	}
	var idleDuration *time.Duration
	if engine.Spec.Replicas > 0 {
		activity, failed := r.scrapeAutoStopActivity(ctx, engine)
		obs.ScrapeFailed = failed
		if !failed {
			idleDuration = &activity.Idle
			obs.NotSafeToStop = !activity.SafeToStop
		}
	}

	decision := decideAutoStopWithEngineIdle(
		&engine.Spec, autoStop, &engine.Status, obs, idleDuration, time.Now())

	result := autoStopStepResult{
		Decision:     decision,
		RequeueAfter: decision.RequeueAfter,
	}

	// Persist protection before scale-up. A failed spec write can then retry
	// from durable demand even if the poller or operator loses its cache.
	// Do not retry a status conflict using a fresh resourceVersion with this
	// stale spec: the replica update must still conflict with concurrent edits.
	if decision.NewLastWakeDemandTime != nil {
		engine.Status.LastWakeDemandTime = decision.NewLastWakeDemandTime
		engine.Status.WakeProtectionUntil = decision.NewWakeProtectionUntil
		if err := r.Status().Update(ctx, engine); err != nil {
			return result, fmt.Errorf("autoStop: persisting wake demand: %w", err)
		}
		if !engine.Status.LastWakeDemandTime.Equal(decision.NewLastWakeDemandTime) ||
			!engine.Status.WakeProtectionUntil.Equal(decision.NewWakeProtectionUntil) {
			return result, errors.New("autoStop: wake demand was not persisted; update the FireboltEngine CRD")
		}
	}

	// Order matters: r.Update writes the spec subresource and then
	// deserializes the API server's response back into the engine
	// pointer. The response carries the previously-stored Status, so
	// any in-memory Status fields set BEFORE r.Update would be silently
	// clobbered. After persisting wake demand, do the spec write before other
	// status mutations, THEN r.updateStatus to persist them.
	if decision.ScaleAction {
		log.Info("AutoStop scaling spec.replicas",
			"from", engine.Spec.Replicas,
			"to", decision.DesiredReplicas,
			"reason", decision.Reason,
		)
		engine.Spec.Replicas = decision.DesiredReplicas
		if err := r.Update(ctx, engine); err != nil {
			return result, fmt.Errorf("autoStop: failed to patch spec.replicas: %w", err)
		}
		result.Patched = true
	}

	statusDirty := false
	if engine.Status.AutoStopReason != decision.Reason {
		// The hold has no time limit, so make its start visible in the log.
		if decision.Reason == AutoStopReasonNotSafeToStop {
			log.Info("AutoStop holding an idle engine that is not safe to stop",
				"replicas", engine.Spec.Replicas)
		}
		engine.Status.AutoStopReason = decision.Reason
		statusDirty = true
	}
	if decision.NewLastActivityTime != nil {
		engine.Status.LastActivityTime = decision.NewLastActivityTime
		statusDirty = true
	}
	if decision.ScaleAction {
		nowMeta := metav1.Now()
		engine.Status.LastScaledAt = &nowMeta
		statusDirty = true
	}

	if statusDirty {
		if err := r.updateStatus(ctx, engine); err != nil {
			return result, fmt.Errorf("autoStop: failed to update status: %w", err)
		}
	}

	return result, nil
}

// autoStopActivity is what one metric scrape reports about stopping: for a
// single pod, or combined across the active generation.
type autoStopActivity struct {
	// Idle is how long there has been no eligible query activity.
	Idle time.Duration
	// SafeToStop is false while eligible queries or maintenance tasks run.
	SafeToStop bool
}

// scrapeAutoStopActivity combines the active generation's pods: the shortest
// eligibility-filtered idle duration, and whether every pod is safe to stop.
// A zero idle duration from any pod blocks scale-down, and the shortest
// non-zero value identifies the most recent activity across the generation.
//
// We treat "spec.replicas > 0 but no running pods yet" as scrapeFailed for the
// same reason: a half-rolled generation must not be misread as quiet.
func (r *FireboltEngineReconciler) scrapeAutoStopActivity(
	ctx context.Context,
	engine *computev1alpha1.FireboltEngine,
) (autoStopActivity, bool) {
	log := logf.FromContext(ctx).WithValues("engine", engine.Name, "component", "autoStop")
	if engine.Status.ActiveGeneration < 0 {
		return autoStopActivity{}, true
	}

	podList := &corev1.PodList{}
	if err := r.List(ctx, podList,
		client.InNamespace(engine.Namespace),
		client.MatchingLabels{
			LabelEngine:     engine.Name,
			LabelGeneration: strconv.Itoa(engine.Status.ActiveGeneration),
		}); err != nil {
		log.Info("List pods failed, treating poll as activity",
			"error", err.Error())
		return autoStopActivity{}, true
	}

	// Build once per poll; see checkDrainComplete for the rationale.
	scraper := r.newPodMetricScraper(ctx, engine)

	sawRunning := false
	combined := autoStopActivity{Idle: time.Duration(math.MaxInt64), SafeToStop: true}
	for i := range podList.Items {
		pod := &podList.Items[i]
		if pod.Status.Phase != corev1.PodRunning {
			continue
		}
		podActivity, err := scrapePodAutoStopActivity(ctx, scraper, pod)
		if err != nil {
			log.Info("Pod scrape failed, treating poll as activity",
				"pod", pod.Name, "error", err.Error())
			return autoStopActivity{}, true
		}
		if !podActivity.SafeToStop {
			log.V(1).Info("Pod is not safe to stop", "pod", pod.Name)
		}
		combined = combined.withPod(podActivity)
		sawRunning = true
	}
	if !sawRunning {
		return autoStopActivity{}, true
	}
	return combined, false
}

// withPod folds one pod's sample into the generation's: the most recent
// activity wins, and one pod that is not safe to stop is enough.
func (a autoStopActivity) withPod(pod autoStopActivity) autoStopActivity {
	return autoStopActivity{
		Idle:       minimumIdleDuration(a.Idle, pod.Idle),
		SafeToStop: a.SafeToStop && pod.SafeToStop,
	}
}

func minimumIdleDuration(current, sample time.Duration) time.Duration {
	if sample < current {
		return sample
	}
	return current
}

// scrapePodAutoStopActivity reads one pod's idle duration and stop readiness
// from a single scrape, which the engine fills from one snapshot of its state.
//
// The idle metric is required. The stop-readiness metric is not: an engine
// image that does not expose it is stopped on idle duration alone. When the
// metric is present it must be an unlabeled 0 or 1; anything else is an
// error, like an invalid idle duration.
func scrapePodAutoStopActivity(
	ctx context.Context,
	scraper podMetricScraper,
	pod *corev1.Pod,
) (autoStopActivity, error) {
	raw, err := scraper.Scrape(ctx, pod)
	if err != nil {
		return autoStopActivity{}, fmt.Errorf(
			"scraping metrics from pod %s (mode=%s): %w", pod.Name, scraper.Mode(), err)
	}

	idleSeconds, ok := parsePrometheusValue(raw, MetricAutoStopIdleSeconds)
	// float64 rounds MaxInt64 up to 2^63, so equality would overflow too.
	maxSeconds := float64(math.MaxInt64) / float64(time.Second)
	if !ok || math.IsNaN(idleSeconds) || math.IsInf(idleSeconds, 0) ||
		idleSeconds < 0 || idleSeconds >= maxSeconds {
		return autoStopActivity{}, fmt.Errorf(
			"auto-stop idle metric missing or invalid on pod %s", pod.Name)
	}

	safeToStop := true
	if value, found, valid := parsePrometheusSample(raw, MetricSafeToStop); found {
		if !valid {
			return autoStopActivity{}, fmt.Errorf(
				"stop-readiness metric unreadable on pod %s", pod.Name)
		}
		if value != 0 && value != 1 {
			return autoStopActivity{}, fmt.Errorf(
				"stop-readiness metric on pod %s is %v, want 0 or 1", pod.Name, value)
		}
		safeToStop = value == 1
	}

	return autoStopActivity{
		Idle:       time.Duration(idleSeconds * float64(time.Second)),
		SafeToStop: safeToStop,
	}, nil
}
