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
	"bufio"
	"bytes"
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	computev1alpha1 "github.com/firebolt-db/firebolt-kubernetes-operator/api/v1alpha1"
)

// DrainProbeError indicates that the drain-readiness probe (pod /metrics
// scrape) could not tell the operator whether an old-generation pod has
// finished serving queries. It does NOT mean the engine itself is
// unhealthy: the active-generation pods may still be serving traffic
// normally. What it does mean is that the blue-green cannot proceed
// past PhaseDraining until the probe works again, because cutting over
// without a clean drain could abort in-flight queries.
//
// Reconcile uses errors.As to detect this and surface it as a
// user-facing ConditionReady=False with Reason=DrainCheckFailing, so a
// broken drain does not look like a silent infinite loop. The original
// error is still returned to controller-runtime so its exponential
// backoff applies to retries; there is no hidden RequeueAfter racing
// with the work-queue rate-limiter.
type DrainProbeError struct {
	Generation int
	PodName    string
	Err        error
}

func (e *DrainProbeError) Error() string {
	return fmt.Sprintf("drain probe failed on pod %s (gen %d): %v", e.PodName, e.Generation, e.Err)
}

func (e *DrainProbeError) Unwrap() error { return e.Err }

// rawEngineResources holds already-fetched cluster resources before the
// status-based guards are applied. Fields are nil / zero when the resource
// was not found or when the caller determined it was not needed.
//
// Separating I/O (getEngineState) from field-population logic
// (assembleEngineState) lets property tests call assembleEngineState
// directly with in-memory data and exercise the same guards as production.
type rawEngineResources struct {
	CurrentSTS         *appsv1.StatefulSet
	CurrentConfigMap   *corev1.ConfigMap
	CurrentHeadlessSvc *corev1.Service
	CurrentPodsReady   bool
	CurrentPodTotal    int
	CurrentPodReady    int

	// ActiveSTS and ActivePodReady describe status.ActiveGeneration, and are
	// fetched only when it differs from the current generation — mid-rollout,
	// where the outgoing generation is still the one serving. Otherwise they
	// are left zero and assembleEngineState reuses the current-generation
	// count, so the steady state costs no extra reads.
	ActiveSTS      *appsv1.StatefulSet
	ActivePodReady int

	DrainingSTS         *appsv1.StatefulSet
	DrainingConfigMap   *corev1.ConfigMap
	DrainingHeadlessSvc *corev1.Service
	// DrainingPodsDrained is the result of the drain check, or true when the
	// caller determined drain should be skipped for spec reasons
	// (RolloutRecreate, DrainCheckEnabled=false). assembleEngineState
	// additionally forces it true when DrainingSTS is nil.
	DrainingPodsDrained bool

	ClusterService *corev1.Service
}

// assembleEngineState builds an EngineState from pre-fetched resources,
// applying the same status-based guards used in getEngineState. It is a
// pure function (no I/O) so that tests can call it with in-memory data.
func assembleEngineState(
	status *computev1alpha1.FireboltEngineStatus,
	raw rawEngineResources,
) (EngineState, error) {
	state := EngineState{ClusterServiceTargetGen: -1}

	currentGen := status.CurrentGeneration

	drainingGen := -1
	if status.DrainingGeneration != nil {
		drainingGen = *status.DrainingGeneration
	}

	if currentGen >= 0 {
		state.CurrentSTS = raw.CurrentSTS
		state.CurrentConfigMap = raw.CurrentConfigMap
		state.CurrentHeadlessSvc = raw.CurrentHeadlessSvc
		if raw.CurrentSTS != nil {
			state.CurrentPodsReady = raw.CurrentPodsReady
			state.CurrentPodTotal = raw.CurrentPodTotal
			state.CurrentPodReady = raw.CurrentPodReady
		}
	}

	// The serving generation's ready count. Same generation as current outside a
	// rollout, so the current count is reused rather than read twice; mid-rollout
	// it is the outgoing generation, fetched separately by the caller. A negative
	// ActiveGeneration means nothing serves yet (first creation), which leaves the
	// count at zero.
	switch activeGen := status.ActiveGeneration; {
	case activeGen < 0:
	case activeGen == currentGen:
		state.ActivePodReady = state.CurrentPodReady
	case raw.ActiveSTS != nil:
		state.ActiveSTS = raw.ActiveSTS
		state.ActivePodReady = raw.ActivePodReady
	}

	if drainingGen >= 0 && drainingGen != currentGen {
		state.DrainingSTS = raw.DrainingSTS
		state.DrainingConfigMap = raw.DrainingConfigMap
		state.DrainingHeadlessSvc = raw.DrainingHeadlessSvc
		if raw.DrainingSTS == nil {
			state.DrainingPodsDrained = true
		} else {
			state.DrainingPodsDrained = raw.DrainingPodsDrained
		}
	}

	if raw.ClusterService != nil {
		state.ClusterService = raw.ClusterService
		if genStr, ok := raw.ClusterService.Spec.Selector[LabelGeneration]; ok {
			g, err := strconv.Atoi(genStr)
			if err != nil {
				return EngineState{}, fmt.Errorf("parsing %s label %q on cluster service: %w",
					LabelGeneration, genStr, err)
			}
			state.ClusterServiceTargetGen = g
		}
	}

	return state, nil
}

// getEngineState reads all cluster resources related to this engine: StatefulSets,
// Services, ConfigMaps, pod readiness and drain status.
func (r *FireboltEngineReconciler) getEngineState(ctx context.Context, engine *computev1alpha1.FireboltEngine, classInfo *FireboltEngineClassInfo) (EngineState, error) {
	log := logf.FromContext(ctx).WithValues("engine", engine.Name)

	engineName := engine.Name
	ns := engine.Namespace
	status := &engine.Status

	currentGen := status.CurrentGeneration

	drainingGen := -1
	if status.DrainingGeneration != nil {
		drainingGen = *status.DrainingGeneration
	}

	var raw rawEngineResources
	var err error

	if currentGen >= 0 {
		if raw.CurrentSTS, err = r.getStatefulSet(ctx, engineName, ns, currentGen); err != nil {
			return EngineState{}, err
		}
		if raw.CurrentConfigMap, err = r.getConfigMap(ctx, engineName, ns, currentGen); err != nil {
			return EngineState{}, err
		}
		if raw.CurrentHeadlessSvc, err = r.getHeadlessService(ctx, engineName, ns, currentGen); err != nil {
			return EngineState{}, err
		}
		if raw.CurrentSTS != nil {
			raw.CurrentPodsReady, raw.CurrentPodTotal, raw.CurrentPodReady, err =
				r.checkPodsReady(ctx, engine, currentGen, int(engine.Spec.Replicas))
			if err != nil {
				return EngineState{}, fmt.Errorf("checkPodsReady (gen %d): %w", currentGen, err)
			}
		}
	}

	// Mid-rollout the generation serving traffic is not the current one, and its
	// ready count is what status.readyReplicas reports. Only read it when the two
	// actually differ: in the steady state assembleEngineState reuses the count
	// above, so this costs nothing outside a transition. expectedReplicas comes
	// from this generation's own StatefulSet rather than the spec, which the new
	// generation may already have changed; only the ready count is consumed here.
	if activeGen := status.ActiveGeneration; activeGen >= 0 && activeGen != currentGen {
		if raw.ActiveSTS, err = r.getStatefulSet(ctx, engineName, ns, activeGen); err != nil {
			return EngineState{}, err
		}
		if raw.ActiveSTS != nil {
			expected := 0
			if raw.ActiveSTS.Spec.Replicas != nil {
				expected = int(*raw.ActiveSTS.Spec.Replicas)
			}
			if _, _, raw.ActivePodReady, err =
				r.checkPodsReady(ctx, engine, activeGen, expected); err != nil {
				return EngineState{}, fmt.Errorf("checkPodsReady (active gen %d): %w", activeGen, err)
			}
		}
	}

	if drainingGen >= 0 && drainingGen != currentGen {
		if raw.DrainingSTS, err = r.getStatefulSet(ctx, engineName, ns, drainingGen); err != nil {
			return EngineState{}, err
		}
		if raw.DrainingConfigMap, err = r.getConfigMap(ctx, engineName, ns, drainingGen); err != nil {
			return EngineState{}, err
		}
		if raw.DrainingHeadlessSvc, err = r.getHeadlessService(ctx, engineName, ns, drainingGen); err != nil {
			return EngineState{}, err
		}

		// Rollout strategy and the drain-check toggle both resolve
		// engine-if-set → class-if-set → operator default, so an engine
		// that inherits recreate / drainCheckEnabled=false from its class
		// skips the drain probe exactly as if it set them directly.
		skipDrain := effectiveRollout(&engine.Spec, classInfo) == computev1alpha1.RolloutRecreate ||
			!effectiveDrainCheckEnabled(&engine.Spec, classInfo)

		// DrainingSTS == nil is handled by assembleEngineState (sets DrainingPodsDrained=true).
		if raw.DrainingSTS != nil && !skipDrain {
			drained, err := r.checkDrainComplete(ctx, engine, drainingGen)
			if err != nil {
				return EngineState{}, fmt.Errorf("checkDrainComplete (gen %d): %w", drainingGen, err)
			}
			raw.DrainingPodsDrained = drained
		} else {
			raw.DrainingPodsDrained = true
		}
	}

	clusterSvcName := engineName + SuffixService
	clusterSvc := &corev1.Service{}
	if err := r.Get(ctx, types.NamespacedName{Name: clusterSvcName, Namespace: ns}, clusterSvc); err != nil {
		if !apierrors.IsNotFound(err) {
			return EngineState{}, fmt.Errorf("failed to get cluster service: %w", err)
		}
		log.Info("Cluster service not found", "name", clusterSvcName)
	} else {
		raw.ClusterService = clusterSvc
	}

	state, err := assembleEngineState(status, raw)
	if err != nil {
		return EngineState{}, err
	}

	if state.ClusterService != nil {
		log.Info("Cluster service state",
			"name", clusterSvcName,
			"targetGen", state.ClusterServiceTargetGen,
			"selectorLabels", clusterSvc.Spec.Selector,
		)
	}

	return state, nil
}

// These three getters differentiate between "resource absent" and "lookup
// failed for some other reason". Returning nil for any error would let a
// transient API failure (RBAC, connection reset, stale cache miss) be
// indistinguishable from NotFound, which in turn would cause computeStable
// to spuriously kick off a new blue-green generation because it interprets
// a nil STS/ConfigMap/HeadlessSvc as "missing — needs a fresh generation".
// We therefore return (obj, nil) on success, (nil, nil) only on NotFound,
// and propagate any other error to the caller so reconciliation retries.
func (r *FireboltEngineReconciler) getStatefulSet(ctx context.Context, engineName, ns string, gen int) (*appsv1.StatefulSet, error) {
	name := genResourceName(engineName, gen, "")
	sts := &appsv1.StatefulSet{}
	if err := r.Get(ctx, types.NamespacedName{Name: name, Namespace: ns}, sts); err != nil {
		if apierrors.IsNotFound(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get StatefulSet %s/%s: %w", ns, name, err)
	}
	return sts, nil
}

func (r *FireboltEngineReconciler) getConfigMap(ctx context.Context, engineName, ns string, gen int) (*corev1.ConfigMap, error) {
	name := genResourceName(engineName, gen, SuffixConfig)
	cm := &corev1.ConfigMap{}
	if err := r.Get(ctx, types.NamespacedName{Name: name, Namespace: ns}, cm); err != nil {
		if apierrors.IsNotFound(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get ConfigMap %s/%s: %w", ns, name, err)
	}
	return cm, nil
}

func (r *FireboltEngineReconciler) getHeadlessService(ctx context.Context, engineName, ns string, gen int) (*corev1.Service, error) {
	name := genResourceName(engineName, gen, SuffixHL)
	svc := &corev1.Service{}
	if err := r.Get(ctx, types.NamespacedName{Name: name, Namespace: ns}, svc); err != nil {
		if apierrors.IsNotFound(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get headless Service %s/%s: %w", ns, name, err)
	}
	return svc, nil
}

// checkPodsReady lists the pods for gen and returns (allReady, total, ready, err).
// allReady is true only when total == expectedReplicas AND every pod is
// PodRunning with PodReady=True. total is len(podList.Items) and ready is
// the subset satisfying the running+ready predicate; ready <= total always.
func (r *FireboltEngineReconciler) checkPodsReady(ctx context.Context, engine *computev1alpha1.FireboltEngine, gen int, expectedReplicas int) (allReady bool, total int, ready int, err error) {
	log := logf.FromContext(ctx).WithValues("engine", engine.Name, "generation", gen)

	podList := &corev1.PodList{}
	if listErr := r.List(ctx, podList, client.InNamespace(engine.Namespace), client.MatchingLabels{
		LabelEngine:     engine.Name,
		LabelGeneration: strconv.Itoa(gen),
	}); listErr != nil {
		return false, 0, 0, fmt.Errorf("failed to list pods: %w", listErr)
	}

	total = len(podList.Items)
	for i := range podList.Items {
		pod := &podList.Items[i]
		if pod.Status.Phase != corev1.PodRunning {
			continue
		}
		for _, cond := range pod.Status.Conditions {
			if cond.Type == corev1.PodReady && cond.Status == corev1.ConditionTrue {
				ready++
				break
			}
		}
	}

	switch {
	case total != expectedReplicas:
		log.Info("Waiting for pods", "have", total, "want", expectedReplicas, "ready", ready)
		return false, total, ready, nil
	case ready < total:
		log.Info("Pods not ready", "ready", ready, "total", total)
		return false, total, ready, nil
	default:
		log.Info("All pods ready", "count", total)
		return true, total, ready, nil
	}
}

func (r *FireboltEngineReconciler) checkDrainComplete(ctx context.Context, engine *computev1alpha1.FireboltEngine, gen int) (bool, error) {
	log := logf.FromContext(ctx).WithValues("engine", engine.Name, "drainingGeneration", gen)

	podList := &corev1.PodList{}
	if err := r.List(ctx, podList, client.InNamespace(engine.Namespace), client.MatchingLabels{
		LabelEngine:     engine.Name,
		LabelGeneration: strconv.Itoa(gen),
	}); err != nil {
		return false, fmt.Errorf("failed to list pods: %w", err)
	}

	if len(podList.Items) == 0 {
		log.Info("No draining pods found, drain complete")
		return true, nil
	}

	// Build once per drain check; the mode is identical for every pod
	// in this generation.
	scraper := r.newPodMetricScraper(ctx, engine)
	maintenanceWaitOver := drainMaintenanceWaitOver(engine.Status.DrainingSince, time.Now())

	for i := range podList.Items {
		pod := &podList.Items[i]
		if pod.Status.Phase != corev1.PodRunning {
			continue
		}

		drained, err := isPodDrained(ctx, scraper, pod, maintenanceWaitOver)
		if err != nil {
			// Surface the probe failure. See DrainProbeError - the
			// caller turns this into a ConditionReady=False with
			// Reason=DrainCheckFailing instead of silently looping.
			return false, &DrainProbeError{Generation: gen, PodName: pod.Name, Err: err}
		}

		if !drained {
			log.Info("Pod still draining", "pod", pod.Name)
			return false, nil
		}
		log.Info("Pod drained", "pod", pod.Name)
	}

	log.Info("All pods drained", "count", len(podList.Items))
	return true, nil
}

// drainMaintenanceWaitOver reports whether DrainMaintenanceTimeout has
// elapsed since the drain started.
func drainMaintenanceWaitOver(drainingSince *metav1.Time, now time.Time) bool {
	return drainingSince != nil && now.Sub(drainingSince.Time) >= DrainMaintenanceTimeout
}

// isPodDrained reports whether the engine pod has finished serving
// queries and maintenance. The signals are firebolt_running_queries +
// firebolt_suspended_queries == 0 (suspended counts idle sessions still
// holding state, so we wait for both before cutting over) and
// firebolt_safe_to_stop == 1. The second is ignored once
// maintenanceWaitOver is true.
//
// Scrape errors propagate; checkDrainComplete wraps them as a
// DrainProbeError so Reconcile can surface ConditionReady=False with
// Reason=DrainCheckFailing. Returning (false, nil) on a broken endpoint
// would stall the blue-green silently forever.
//
// Free function (not a method) so tests can drive it with a fake
// scraper without a Reconciler.
func isPodDrained(ctx context.Context, scraper podMetricScraper, pod *corev1.Pod, maintenanceWaitOver bool) (bool, error) {
	if pod.Status.Phase != corev1.PodRunning {
		return true, nil
	}

	raw, err := scraper.Scrape(ctx, pod)
	if err != nil {
		return false, fmt.Errorf("scraping metrics from pod %s (mode=%s): %w", pod.Name, scraper.Mode(), err)
	}

	running, runningOK := parsePrometheusGauge(raw, MetricRunningQueries)
	suspended, suspendedOK := parsePrometheusGauge(raw, MetricSuspendedQueries)
	if !runningOK || !suspendedOK {
		return false, fmt.Errorf(
			"drain metrics missing from pod %s (running=%t suspended=%t)",
			pod.Name, runningOK, suspendedOK,
		)
	}
	safeToStop, err := parseSafeToStop(raw, pod.Name)
	if err != nil {
		return false, err
	}

	if running != 0 || suspended != 0 {
		return false, nil
	}
	if safeToStop {
		return true, nil
	}
	if !maintenanceWaitOver {
		logf.FromContext(ctx).Info("Pod has no queries but is not safe to stop; waiting for maintenance",
			"pod", pod.Name, "timeout", DrainMaintenanceTimeout)
		return false, nil
	}
	logf.FromContext(ctx).Info("Maintenance wait timed out; retiring pod while it is not safe to stop",
		"pod", pod.Name, "timeout", DrainMaintenanceTimeout)
	return true, nil
}

// latestStatefulSetWarning returns the most recent Warning event recorded
// against sts, or nil when no actionable event exists. Errors fetching events
// are logged and swallowed: this lookup is a best-effort diagnostic to
// surface why pod creation is blocked, never a reconcile-blocking signal,
// so a transient API failure must not poison the main reconcile path.
//
// We deliberately use the Clientset (one-shot List) instead of a
// controller-runtime cached read: Events are high-volume cluster-wide and a
// watch would inflate the controller's cache for a signal we consult only
// when the engine is already known to be stuck. Field-selecting on the STS
// UID keeps the response small and stable across STS recreations.
func (r *FireboltEngineReconciler) latestStatefulSetWarning(ctx context.Context, sts *appsv1.StatefulSet) *corev1.Event {
	if r.Clientset == nil || sts == nil {
		return nil
	}
	log := logf.FromContext(ctx).WithValues("statefulSet", sts.Name)

	events, err := r.Clientset.CoreV1().Events(sts.Namespace).List(ctx, metav1.ListOptions{
		FieldSelector: fmt.Sprintf("involvedObject.uid=%s,type=Warning", string(sts.UID)),
		Limit:         32,
	})
	if err != nil {
		log.Info("Failed to list StatefulSet events; skipping warning propagation",
			"error", err.Error())
		return nil
	}

	return pickLatestWarning(events.Items)
}

// pickLatestWarning returns a copy of the most recent Warning event from the
// supplied slice, or nil when the slice is empty or contains no Warning
// events with a usable message. Recency is keyed on LastTimestamp /
// EventTime / CreationTimestamp (whichever is the freshest non-zero
// timestamp) so both the legacy core/v1 aggregation path and the newer
// events.k8s.io Series path order correctly.
func pickLatestWarning(events []corev1.Event) *corev1.Event {
	var latest *corev1.Event
	var latestAt time.Time
	for i := range events {
		ev := &events[i]
		if ev.Type != corev1.EventTypeWarning {
			continue
		}
		if strings.TrimSpace(ev.Message) == "" {
			continue
		}
		t := eventLastTime(ev)
		if latest == nil || t.After(latestAt) {
			latest = ev
			latestAt = t
		}
	}
	if latest == nil {
		return nil
	}
	out := latest.DeepCopy()
	return out
}

// eventLastTime returns the most recent non-zero timestamp associated with
// an Event, preferring LastTimestamp (legacy aggregation), then EventTime
// (events.k8s.io Series), then CreationTimestamp. A zero return means the
// event has no recorded timestamps at all, which sorts before everything.
func eventLastTime(ev *corev1.Event) time.Time {
	if !ev.LastTimestamp.IsZero() {
		return ev.LastTimestamp.Time
	}
	if !ev.EventTime.IsZero() {
		return ev.EventTime.Time
	}
	return ev.CreationTimestamp.Time
}

// parsePrometheusGauge pulls a single gauge value out of a Prometheus text
// /metrics response. It returns (value, true) on success; (0, false) if the
// metric is missing, has no plain samples, or its value cannot be parsed.
//
// It only understands the subset of the exposition format we need: lines of
// the form "<name> <value>" (no labels). The two engine drain-check gauges
// are published without labels, so this is sufficient. If Core ever adds
// labels to these metrics we will need to revisit; for now a label-annotated
// sample is intentionally ignored by this parser (treated as "not found")
// so the drain check fails closed rather than silently matching a wrong
// series.
func parsePrometheusGauge(body []byte, name string) (int64, bool) {
	v, ok := parsePrometheusValue(body, name)
	if !ok {
		return 0, false
	}
	return int64(v), true
}

// parsePrometheusValue pulls one unlabeled scalar sample from a Prometheus
// text exposition. It accepts the optional sample timestamp form.
func parsePrometheusValue(body []byte, name string) (float64, bool) {
	v, found, valid := parsePrometheusSample(body, name)
	return v, found && valid
}

// parseSafeToStop reads firebolt_safe_to_stop. An absent metric reads as
// safe; a present one must be an unlabeled 0 or 1.
func parseSafeToStop(body []byte, podName string) (bool, error) {
	value, found, valid := parsePrometheusSample(body, MetricSafeToStop)
	if !found {
		return true, nil
	}
	if !valid {
		return false, fmt.Errorf("stop-readiness metric unreadable on pod %s", podName)
	}
	if value != 0 && value != 1 {
		return false, fmt.Errorf("stop-readiness metric on pod %s is %v, want 0 or 1", podName, value)
	}
	return value == 1, nil
}

// parsePrometheusSample is parsePrometheusValue for callers that treat an
// absent metric differently from one that is present but unreadable. found
// reports that the body names the metric at all; valid, that an unlabeled
// sample with a parsable value was read. A metric that appears only with
// labels is found but not valid, so a caller that tolerates absence still
// fails closed on it.
func parsePrometheusSample(body []byte, name string) (v float64, found, valid bool) {
	scanner := bufio.NewScanner(bytes.NewReader(body))
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)
	for scanner.Scan() {
		// The exposition format allows blanks and tabs around and between tokens.
		line := strings.TrimLeft(scanner.Text(), " \t")
		if line == "" || line[0] == '#' {
			continue
		}
		if !strings.HasPrefix(line, name) {
			continue
		}
		rest := line[len(name):]
		if rest == "" || rest[0] == '{' {
			found = true
			continue
		}
		if rest[0] != ' ' && rest[0] != '\t' {
			// A longer metric name that starts with this one.
			continue
		}
		// "<value> [<timestamp>]": the timestamp, when present, is ignored.
		fields := strings.Fields(rest)
		if len(fields) == 0 {
			found = true
			continue
		}
		// Prometheus gauges are float64; counters we care about are
		// integer-valued in practice but we parse as float and clamp to
		// avoid being tripped up by "3.0" vs "3" from exporters.
		parsed, err := strconv.ParseFloat(fields[0], 64)
		if err != nil {
			return 0, true, false
		}
		return parsed, true, true
	}
	return 0, found, false
}
