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
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	computev1alpha1 "github.com/firebolt-db/firebolt-kubernetes-operator/api/v1alpha1"
	"github.com/firebolt-db/firebolt-kubernetes-operator/internal/metrics"
)

// fixedNow returns a deterministic UTC instant used by the autoStop tests.
// Wednesday 2026-04-29 13:00 UTC, so day-of-week tests aren't ambiguous.
func fixedNow() time.Time {
	return time.Date(2026, time.April, 29, 13, 0, 0, 0, time.UTC)
}

func ptr[T any](v T) *T { return &v }

func enabledAutoStopSpec() *computev1alpha1.AutoStopSpec {
	return &computev1alpha1.AutoStopSpec{
		Enabled:        true,
		ActiveReplicas: 3,
		IdleReplicas:   ptr(int32(0)),
		IdleTimeout:    &metav1.Duration{Duration: 30 * time.Minute},
		PollInterval:   &metav1.Duration{Duration: time.Minute},
	}
}

func TestComputeAutoStopDecision_DisabledIsNoOp(t *testing.T) {
	t.Parallel()
	spec := &computev1alpha1.FireboltEngineSpec{Replicas: 3}
	d := computeAutoStopDecision(spec, spec.AutoStop, &computev1alpha1.FireboltEngineStatus{}, AutoStopObservation{}, fixedNow())
	if d.ScaleAction {
		t.Fatalf("expected no scale action, got DesiredReplicas=%d", d.DesiredReplicas)
	}
	if d.Reason != AutoStopReasonDisabled {
		t.Fatalf("reason: want %q got %q", AutoStopReasonDisabled, d.Reason)
	}
	if d.NewLastActivityTime != nil {
		t.Fatal("disabled autoStop must not stamp activity")
	}
}

func TestComputeAutoStopDecision_ScheduleWinsOverIdleAndStopped(t *testing.T) {
	t.Parallel()

	now := fixedNow() // 13:00 UTC Wednesday
	as := enabledAutoStopSpec()
	as.Schedule = []computev1alpha1.ScheduleWindow{
		{Start: "08:00", End: "18:00"}, // every day
	}

	cases := []struct {
		name       string
		replicas   int32
		wantScale  bool
		wantTarget int32
	}{
		{"stopped engine wakes via schedule", 0, true, 3},
		{"running engine pinned at max", 2, true, 3},
		{"already at max stays put", 3, false, 3},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			spec := &computev1alpha1.FireboltEngineSpec{
				Replicas: tc.replicas,
				AutoStop: as,
			}
			d := computeAutoStopDecision(spec, spec.AutoStop, &computev1alpha1.FireboltEngineStatus{}, AutoStopObservation{}, now)
			if d.Reason != AutoStopReasonScheduleActive {
				t.Fatalf("reason: want %q got %q", AutoStopReasonScheduleActive, d.Reason)
			}
			if d.DesiredReplicas != tc.wantTarget {
				t.Fatalf("desired: want %d got %d", tc.wantTarget, d.DesiredReplicas)
			}
			if d.ScaleAction != tc.wantScale {
				t.Fatalf("scale action: want %v got %v", tc.wantScale, d.ScaleAction)
			}
		})
	}
}

func TestComputeAutoStopDecision_StoppedHonorsScheduleDays(t *testing.T) {
	t.Parallel()

	// Wednesday 13:00 UTC; window is Mon-Fri 08:00-18:00 → matches.
	as := enabledAutoStopSpec()
	as.Schedule = []computev1alpha1.ScheduleWindow{
		{Start: "08:00", End: "18:00", Days: []computev1alpha1.ScheduleDay{"Mon", "Tue", "Wed", "Thu", "Fri"}},
	}
	spec := &computev1alpha1.FireboltEngineSpec{Replicas: 0, AutoStop: as}
	d := computeAutoStopDecision(spec, spec.AutoStop, &computev1alpha1.FireboltEngineStatus{}, AutoStopObservation{}, fixedNow())
	if d.Reason != AutoStopReasonScheduleActive || d.DesiredReplicas != 3 {
		t.Fatalf("Wednesday weekday window did not match: %+v", d)
	}

	// Restrict to weekend only — Wednesday should fall through to Stopped.
	as.Schedule[0].Days = []computev1alpha1.ScheduleDay{"Sat", "Sun"}
	d = computeAutoStopDecision(spec, spec.AutoStop, &computev1alpha1.FireboltEngineStatus{}, AutoStopObservation{}, fixedNow())
	if d.Reason != AutoStopReasonStopped || d.DesiredReplicas != 0 {
		t.Fatalf("weekend-only window must not match Wednesday: %+v", d)
	}
}

func TestComputeAutoStopDecision_ActivityRefreshesLastActivity(t *testing.T) {
	t.Parallel()

	spec := &computev1alpha1.FireboltEngineSpec{
		Replicas: 3,
		AutoStop: enabledAutoStopSpec(),
	}
	priorActivity := metav1.NewTime(fixedNow().Add(-2 * time.Hour))
	status := &computev1alpha1.FireboltEngineStatus{LastActivityTime: &priorActivity}

	d := computeAutoStopDecision(spec, spec.AutoStop, status, AutoStopObservation{ActiveQueries: 1}, fixedNow())

	if d.ScaleAction {
		t.Fatal("activity must not trigger a scale action")
	}
	if d.Reason != AutoStopReasonActivity {
		t.Fatalf("reason: want %q got %q", AutoStopReasonActivity, d.Reason)
	}
	if d.NewLastActivityTime == nil {
		t.Fatal("expected activity to refresh LastActivityTime")
	}
	if !d.NewLastActivityTime.Time.Equal(fixedNow()) {
		t.Fatalf("LastActivityTime: want %v got %v", fixedNow(), d.NewLastActivityTime.Time)
	}
}

func TestComputeAutoStopDecision_ScrapeFailedNeverScalesDown(t *testing.T) {
	t.Parallel()

	spec := &computev1alpha1.FireboltEngineSpec{
		Replicas: 3,
		AutoStop: enabledAutoStopSpec(),
	}
	// Stale lastActivity that would otherwise be far past idleTimeout.
	stale := metav1.NewTime(fixedNow().Add(-24 * time.Hour))
	status := &computev1alpha1.FireboltEngineStatus{LastActivityTime: &stale}

	d := computeAutoStopDecision(spec, spec.AutoStop, status, AutoStopObservation{ScrapeFailed: true}, fixedNow())

	if d.ScaleAction {
		t.Fatal("scrape failure must not trigger scale-down")
	}
	if d.Reason != AutoStopReasonScrapeFailed {
		t.Fatalf("reason: want %q got %q", AutoStopReasonScrapeFailed, d.Reason)
	}
	// Scrape failure must stamp LastActivityTime so a subsequent quiet
	// observation doesn't compute idleFor against pre-failure data and
	// scale down on a single sample. See multi-cycle test below.
	if d.NewLastActivityTime == nil || !d.NewLastActivityTime.Time.Equal(fixedNow()) {
		t.Fatalf("scrape failure must refresh LastActivityTime to now (got %v)", d.NewLastActivityTime)
	}
}

// TestComputeAutoStopDecision_ExtendedScrapeFailureThenQuietHoldsScaleDown
// is the regression for a multi-cycle scenario the single-observation test
// above does not cover: activity at T0, scrape failures from T0+1m through
// T0+IdleTimeout+1m, then a successful quiet observation. Without
// LastActivityTime being refreshed during the failure window, idleFor would
// be computed from T0 and trigger an immediate scale-down on a single
// quiet sample that had no reliable preceding signal.
func TestComputeAutoStopDecision_ExtendedScrapeFailureThenQuietHoldsScaleDown(t *testing.T) {
	t.Parallel()

	spec := &computev1alpha1.FireboltEngineSpec{
		Replicas: 3,
		AutoStop: enabledAutoStopSpec(), // IdleTimeout = 30m
	}
	t0 := time.Date(2026, time.April, 29, 12, 0, 0, 0, time.UTC)
	status := &computev1alpha1.FireboltEngineStatus{}

	// T0: activity observed, lastActivity stamped at T0.
	d := computeAutoStopDecision(spec, spec.AutoStop, status,
		AutoStopObservation{ActiveQueries: 1}, t0)
	if d.NewLastActivityTime == nil {
		t.Fatal("expected activity at T0 to stamp lastActivity")
	}
	status.LastActivityTime = d.NewLastActivityTime

	// T0+1m..T0+45m: scrapes fail. None must scale down, all must
	// keep refreshing lastActivity so the quiet sample at T0+46m
	// computes idleFor from a recent timestamp, not from T0.
	for offset := time.Minute; offset <= 45*time.Minute; offset += time.Minute {
		d := computeAutoStopDecision(spec, spec.AutoStop, status,
			AutoStopObservation{ScrapeFailed: true}, t0.Add(offset))
		if d.ScaleAction {
			t.Fatalf("scale-down at +%v during scrape-failure window", offset)
		}
		if d.NewLastActivityTime == nil {
			t.Fatalf("at +%v: scrape failure must keep stamping lastActivity", offset)
		}
		status.LastActivityTime = d.NewLastActivityTime
	}

	// T0+46m: scrapes recover, returns 0 queries. Must not scale down
	// because lastActivity was kept fresh through the failure window.
	d = computeAutoStopDecision(spec, spec.AutoStop, status,
		AutoStopObservation{}, t0.Add(46*time.Minute))
	if d.ScaleAction {
		t.Fatal("first quiet observation after long scrape-failure window must not scale down")
	}
}

func TestComputeAutoStopDecision_FirstQuietObservationAnchorsLastActivity(t *testing.T) {
	t.Parallel()

	spec := &computev1alpha1.FireboltEngineSpec{
		Replicas: 3,
		AutoStop: enabledAutoStopSpec(),
	}
	// LastActivityTime nil → first quiet observation should not scale,
	// but should anchor the timestamp so the idle clock starts ticking.
	d := computeAutoStopDecision(spec, spec.AutoStop, &computev1alpha1.FireboltEngineStatus{}, AutoStopObservation{}, fixedNow())

	if d.ScaleAction {
		t.Fatal("first quiet observation must not scale down")
	}
	if d.NewLastActivityTime == nil || !d.NewLastActivityTime.Time.Equal(fixedNow()) {
		t.Fatal("first quiet observation must anchor LastActivityTime to now")
	}
	// Reason must be Initializing rather than ActivityObserved: no
	// queries were observed, we are just anchoring the idle clock.
	if d.Reason != AutoStopReasonInitializing {
		t.Fatalf("reason: want %q got %q", AutoStopReasonInitializing, d.Reason)
	}
}

func TestComputeAutoStopDecision_IdleScalesDownToMin(t *testing.T) {
	t.Parallel()

	spec := &computev1alpha1.FireboltEngineSpec{
		Replicas: 3,
		AutoStop: enabledAutoStopSpec(),
	}
	// idle for 1h, IdleTimeout=30m → must scale down.
	last := metav1.NewTime(fixedNow().Add(-1 * time.Hour))
	status := &computev1alpha1.FireboltEngineStatus{LastActivityTime: &last}

	d := computeAutoStopDecision(spec, spec.AutoStop, status, AutoStopObservation{}, fixedNow())

	if !d.ScaleAction || d.DesiredReplicas != 0 {
		t.Fatalf("expected scale-down to 0, got DesiredReplicas=%d ScaleAction=%v", d.DesiredReplicas, d.ScaleAction)
	}
	if d.Reason != AutoStopReasonIdle {
		t.Fatalf("reason: want %q got %q", AutoStopReasonIdle, d.Reason)
	}
	if d.NewLastActivityTime != nil {
		t.Fatal("scale-down must not refresh LastActivityTime")
	}
}

func TestComputeAutoStopDecision_NotSafeToStopBlocksIdleScaleDown(t *testing.T) {
	t.Parallel()

	spec := &computev1alpha1.FireboltEngineSpec{
		Replicas: 3,
		AutoStop: enabledAutoStopSpec(),
	}
	last := metav1.NewTime(fixedNow().Add(-1 * time.Hour))
	status := &computev1alpha1.FireboltEngineStatus{LastActivityTime: &last}

	d := computeAutoStopDecision(spec, spec.AutoStop, status,
		AutoStopObservation{NotSafeToStop: true}, fixedNow())

	if d.ScaleAction || d.DesiredReplicas != 3 {
		t.Fatalf("an engine that is not safe to stop must stay up, got DesiredReplicas=%d ScaleAction=%v",
			d.DesiredReplicas, d.ScaleAction)
	}
	if d.Reason != AutoStopReasonNotSafeToStop {
		t.Fatalf("reason: want %q got %q", AutoStopReasonNotSafeToStop, d.Reason)
	}
	if d.NewLastActivityTime != nil {
		t.Fatal("work that blocks a stop is not activity: LastActivityTime must stay")
	}
	if d.RequeueAfter != DefaultAutoStopPollInterval {
		t.Fatalf("requeue: want %v got %v", DefaultAutoStopPollInterval, d.RequeueAfter)
	}
}

// The veto applies wherever idle scale-down would: at any replica count
// above idleReplicas, and for any idleReplicas.
func TestComputeAutoStopDecision_NotSafeToStopBlocksEveryIdleScaleDown(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		replicas     int32
		idleReplicas int32
	}{
		{name: "single replica to zero", replicas: 1, idleReplicas: 0},
		{name: "several replicas to zero", replicas: 3, idleReplicas: 0},
		{name: "down to a non-zero idle level", replicas: 3, idleReplicas: 1},
		{name: "one above the idle level", replicas: 2, idleReplicas: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			spec := &computev1alpha1.FireboltEngineSpec{
				Replicas: tt.replicas,
				AutoStop: enabledAutoStopSpec(),
			}
			spec.AutoStop.IdleReplicas = ptr(tt.idleReplicas)
			last := metav1.NewTime(fixedNow().Add(-1 * time.Hour))
			status := &computev1alpha1.FireboltEngineStatus{LastActivityTime: &last}

			blocked := computeAutoStopDecision(spec, spec.AutoStop, status,
				AutoStopObservation{NotSafeToStop: true}, fixedNow())
			if blocked.ScaleAction || blocked.DesiredReplicas != tt.replicas ||
				blocked.Reason != AutoStopReasonNotSafeToStop {
				t.Fatalf("expected the stop to be blocked: %+v", blocked)
			}

			safe := computeAutoStopDecision(spec, spec.AutoStop, status,
				AutoStopObservation{}, fixedNow())
			if !safe.ScaleAction || safe.DesiredReplicas != tt.idleReplicas ||
				safe.Reason != AutoStopReasonIdle {
				t.Fatalf("expected scale-down once safe to stop: %+v", safe)
			}
		})
	}
}

func TestComputeAutoStopDecision_NotSafeToStopBeforeIdleTimeoutIsActivity(t *testing.T) {
	t.Parallel()

	spec := &computev1alpha1.FireboltEngineSpec{
		Replicas: 3,
		AutoStop: enabledAutoStopSpec(),
	}
	last := metav1.NewTime(fixedNow().Add(-5 * time.Minute))
	status := &computev1alpha1.FireboltEngineStatus{LastActivityTime: &last}

	d := computeAutoStopDecision(spec, spec.AutoStop, status,
		AutoStopObservation{NotSafeToStop: true}, fixedNow())

	if d.ScaleAction || d.Reason != AutoStopReasonActivity {
		t.Fatalf("before the idle timeout the reason stays %q: %+v", AutoStopReasonActivity, d)
	}
}

func TestComputeAutoStopDecision_NotSafeToStopAtIdleReplicasDoesNothing(t *testing.T) {
	t.Parallel()

	spec := &computev1alpha1.FireboltEngineSpec{
		Replicas: 1,
		AutoStop: enabledAutoStopSpec(),
	}
	spec.AutoStop.IdleReplicas = ptr(int32(1))
	last := metav1.NewTime(fixedNow().Add(-1 * time.Hour))
	status := &computev1alpha1.FireboltEngineStatus{LastActivityTime: &last}

	d := computeAutoStopDecision(spec, spec.AutoStop, status,
		AutoStopObservation{NotSafeToStop: true}, fixedNow())

	if d.ScaleAction || d.Reason == AutoStopReasonNotSafeToStop {
		t.Fatalf("nothing to block at idleReplicas: %+v", d)
	}
}

func TestComputeAutoStopDecision_IdleScalesToCustomMin(t *testing.T) {
	t.Parallel()

	spec := &computev1alpha1.FireboltEngineSpec{
		Replicas: 5,
		AutoStop: enabledAutoStopSpec(),
	}
	spec.AutoStop.IdleReplicas = ptr(int32(1))

	last := metav1.NewTime(fixedNow().Add(-1 * time.Hour))
	status := &computev1alpha1.FireboltEngineStatus{LastActivityTime: &last}

	d := computeAutoStopDecision(spec, spec.AutoStop, status, AutoStopObservation{}, fixedNow())

	if !d.ScaleAction || d.DesiredReplicas != 1 {
		t.Fatalf("expected scale-down to 1, got DesiredReplicas=%d ScaleAction=%v", d.DesiredReplicas, d.ScaleAction)
	}
}

func TestComputeAutoStopDecision_IdleAtMinDoesNothing(t *testing.T) {
	t.Parallel()

	spec := &computev1alpha1.FireboltEngineSpec{
		Replicas: 1,
		AutoStop: enabledAutoStopSpec(),
	}
	spec.AutoStop.IdleReplicas = ptr(int32(1))

	last := metav1.NewTime(fixedNow().Add(-2 * time.Hour))
	status := &computev1alpha1.FireboltEngineStatus{LastActivityTime: &last}

	d := computeAutoStopDecision(spec, spec.AutoStop, status, AutoStopObservation{}, fixedNow())

	if d.ScaleAction {
		t.Fatal("already at min: must not scale")
	}
}

func TestComputeAutoStopDecision_FreshWakeRequestScalesToMax(t *testing.T) {
	t.Parallel()

	spec := &computev1alpha1.FireboltEngineSpec{
		Replicas: 0,
		AutoStop: enabledAutoStopSpec(),
	}
	wake := fixedNow().Add(-30 * time.Second)
	d := computeAutoStopDecision(spec, spec.AutoStop, &computev1alpha1.FireboltEngineStatus{},
		AutoStopObservation{WakeRequestedAt: &wake}, fixedNow())

	if !d.ScaleAction || d.DesiredReplicas != 3 {
		t.Fatalf("fresh wake must scale to ActiveReplicas: %+v", d)
	}
	if d.Reason != AutoStopReasonWakeRequested {
		t.Fatalf("reason: want %q got %q", AutoStopReasonWakeRequested, d.Reason)
	}
}

func TestComputeAutoStopDecision_StaleWakeRequestIgnored(t *testing.T) {
	t.Parallel()

	spec := &computev1alpha1.FireboltEngineSpec{
		Replicas: 0,
		AutoStop: enabledAutoStopSpec(),
	}
	stale := fixedNow().Add(-2 * DefaultAutoStopWakeTTL)
	d := computeAutoStopDecision(spec, spec.AutoStop, &computev1alpha1.FireboltEngineStatus{},
		AutoStopObservation{WakeRequestedAt: &stale}, fixedNow())

	if d.ScaleAction {
		t.Fatal("stale wake annotation must not trigger scale-up")
	}
	if d.Reason != AutoStopReasonStopped {
		t.Fatalf("reason: want %q got %q", AutoStopReasonStopped, d.Reason)
	}
}

func TestComputeAutoStopDecision_WakeIgnoredWhenAutoStopDisabled(t *testing.T) {
	t.Parallel()

	spec := &computev1alpha1.FireboltEngineSpec{Replicas: 0}
	wake := fixedNow().Add(-1 * time.Second)
	d := computeAutoStopDecision(spec, spec.AutoStop, &computev1alpha1.FireboltEngineStatus{},
		AutoStopObservation{WakeRequestedAt: &wake}, fixedNow())

	if d.ScaleAction {
		t.Fatal("wake must be ignored when autoStop is disabled")
	}
	if d.Reason != AutoStopReasonDisabled {
		t.Fatalf("reason: want %q got %q", AutoStopReasonDisabled, d.Reason)
	}
}

// fakeWakeDemand is a WakeDemandSource returning a fixed timestamp for one
// engine.
type fakeWakeDemand struct {
	namespace string
	engine    string
	at        *time.Time
}

func (f fakeWakeDemand) LastDemand(namespace, engine string) *time.Time {
	if namespace != f.namespace || engine != f.engine {
		return nil
	}
	return f.at
}

// The reconciler must tolerate an unset WakeDemand: that is the shape of
// every install with wake-on-zero disabled, and of most unit tests.
func TestWakeDemandDefaultsToNoDemand(t *testing.T) {
	t.Parallel()
	r := &FireboltEngineReconciler{}
	if got := r.wakeDemand().LastDemand("ns", "engine"); got != nil {
		t.Fatalf("wakeDemand().LastDemand() = %v, want nil when unset", got)
	}
}

func TestWakeDemandSourceIsScopedByNamespaceAndEngine(t *testing.T) {
	t.Parallel()
	at := time.Unix(1_700_000_000, 0)
	r := &FireboltEngineReconciler{
		WakeDemand: fakeWakeDemand{namespace: "ns", engine: "analytics", at: &at},
	}
	if got := r.wakeDemand().LastDemand("ns", "analytics"); got == nil || !got.Equal(at) {
		t.Errorf("LastDemand(ns, analytics) = %v, want %v", got, at)
	}
	// A same-named engine in another namespace is a different engine.
	if got := r.wakeDemand().LastDemand("other", "analytics"); got != nil {
		t.Errorf("LastDemand(other, analytics) = %v, want nil", got)
	}
	if got := r.wakeDemand().LastDemand("ns", "reporting"); got != nil {
		t.Errorf("LastDemand(ns, reporting) = %v, want nil", got)
	}
}

func TestComputeAutoStopDecision_StoppedNoSchedule(t *testing.T) {
	t.Parallel()

	spec := &computev1alpha1.FireboltEngineSpec{
		Replicas: 0,
		AutoStop: enabledAutoStopSpec(),
	}
	d := computeAutoStopDecision(spec, spec.AutoStop, &computev1alpha1.FireboltEngineStatus{}, AutoStopObservation{}, fixedNow())
	if d.ScaleAction || d.DesiredReplicas != 0 {
		t.Fatalf("stopped engine without schedule must remain at 0: %+v", d)
	}
	if d.Reason != AutoStopReasonStopped {
		t.Fatalf("reason: want %q got %q", AutoStopReasonStopped, d.Reason)
	}
}

func TestComputeAutoStopDecision_PollIntervalDefault(t *testing.T) {
	t.Parallel()

	spec := &computev1alpha1.FireboltEngineSpec{
		Replicas: 3,
		AutoStop: &computev1alpha1.AutoStopSpec{
			Enabled:        true,
			ActiveReplicas: 3,
			// PollInterval intentionally unset
		},
	}
	d := computeAutoStopDecision(spec, spec.AutoStop, &computev1alpha1.FireboltEngineStatus{}, AutoStopObservation{ActiveQueries: 1}, fixedNow())
	if d.RequeueAfter != DefaultAutoStopPollInterval {
		t.Fatalf("requeue: want %v got %v", DefaultAutoStopPollInterval, d.RequeueAfter)
	}
}

// A stored poll interval below the minimum must not become the requeue delay:
// the engine controller is shared by every watched namespace, and a
// nanosecond requeue would occupy it with one engine.
func TestComputeAutoStopDecision_PollIntervalBelowMinimumIsRaised(t *testing.T) {
	t.Parallel()

	for _, stored := range []time.Duration{time.Nanosecond, 999 * time.Millisecond} {
		spec := &computev1alpha1.FireboltEngineSpec{
			Replicas: 3,
			AutoStop: &computev1alpha1.AutoStopSpec{
				Enabled:        true,
				ActiveReplicas: 3,
				PollInterval:   &metav1.Duration{Duration: stored},
			},
		}
		d := computeAutoStopDecision(spec, spec.AutoStop, &computev1alpha1.FireboltEngineStatus{}, AutoStopObservation{ActiveQueries: 1}, fixedNow())
		if d.RequeueAfter != computev1alpha1.MinAutoStopPollInterval {
			t.Errorf("pollInterval %v: requeue want %v got %v", stored, computev1alpha1.MinAutoStopPollInterval, d.RequeueAfter)
		}
	}

	// A value at or above the minimum is used as written.
	spec := &computev1alpha1.FireboltEngineSpec{
		Replicas: 3,
		AutoStop: &computev1alpha1.AutoStopSpec{
			Enabled:        true,
			ActiveReplicas: 3,
			PollInterval:   &metav1.Duration{Duration: 2 * time.Second},
		},
	}
	d := computeAutoStopDecision(spec, spec.AutoStop, &computev1alpha1.FireboltEngineStatus{}, AutoStopObservation{ActiveQueries: 1}, fixedNow())
	if d.RequeueAfter != 2*time.Second {
		t.Errorf("requeue want 2s got %v", d.RequeueAfter)
	}
}

func TestDecideAutoStopWithEngineIdle_RecordsShortQueryActivity(t *testing.T) {
	t.Parallel()

	spec := &computev1alpha1.FireboltEngineSpec{Replicas: 3, AutoStop: enabledAutoStopSpec()}
	stale := metav1.NewTime(fixedNow().Add(-time.Hour))
	idle := 10 * time.Second
	d := decideAutoStopWithEngineIdle(
		spec, spec.AutoStop, &computev1alpha1.FireboltEngineStatus{LastActivityTime: &stale},
		AutoStopObservation{}, &idle, fixedNow())

	if d.ScaleAction {
		t.Fatal("recent engine activity must not scale down")
	}
	want := fixedNow().Add(-idle)
	if d.NewLastActivityTime == nil || !d.NewLastActivityTime.Time.Equal(want) {
		t.Fatalf("last activity: want %v got %v", want, d.NewLastActivityTime)
	}
}

func TestDecideAutoStopWithEngineIdle_ZeroIdleUsesNow(t *testing.T) {
	t.Parallel()

	spec := &computev1alpha1.FireboltEngineSpec{Replicas: 3, AutoStop: enabledAutoStopSpec()}
	idle := time.Duration(0)
	d := decideAutoStopWithEngineIdle(
		spec, spec.AutoStop, &computev1alpha1.FireboltEngineStatus{},
		AutoStopObservation{}, &idle, fixedNow())

	if d.ScaleAction || d.NewLastActivityTime == nil || !d.NewLastActivityTime.Time.Equal(fixedNow()) {
		t.Fatalf("zero idle duration must refresh activity to now: %+v", d)
	}
}

func TestDecideAutoStopWithEngineIdle_RequeuesAtExactDeadline(t *testing.T) {
	t.Parallel()

	spec := &computev1alpha1.FireboltEngineSpec{Replicas: 3, AutoStop: enabledAutoStopSpec()}
	idle := 29*time.Minute + 45*time.Second
	d := decideAutoStopWithEngineIdle(
		spec, spec.AutoStop, &computev1alpha1.FireboltEngineStatus{},
		AutoStopObservation{}, &idle, fixedNow())

	if d.ScaleAction {
		t.Fatal("engine is not idle for the full timeout")
	}
	if d.RequeueAfter != 15*time.Second {
		t.Fatalf("requeue: want 15s got %v", d.RequeueAfter)
	}
}

func TestDecideAutoStopWithEngineIdle_ClampsDeadlineRequeue(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		pollInterval time.Duration
		want         time.Duration
	}{
		{name: "default poll", want: MinimumAutoStopDeadlineRequeue},
		{name: "configured poll below the minimum", pollInterval: 250 * time.Millisecond, want: computev1alpha1.MinAutoStopPollInterval},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			spec := &computev1alpha1.FireboltEngineSpec{Replicas: 3, AutoStop: enabledAutoStopSpec()}
			if tt.pollInterval > 0 {
				spec.AutoStop.PollInterval = &metav1.Duration{Duration: tt.pollInterval}
			}
			idle := 30*time.Minute - time.Nanosecond
			d := decideAutoStopWithEngineIdle(
				spec, spec.AutoStop, &computev1alpha1.FireboltEngineStatus{},
				AutoStopObservation{}, &idle, fixedNow())

			if d.RequeueAfter != tt.want {
				t.Fatalf("requeue: want %v got %v", tt.want, d.RequeueAfter)
			}
		})
	}
}

func TestDecideAutoStopWithEngineIdle_ScalesAtDeadline(t *testing.T) {
	t.Parallel()

	spec := &computev1alpha1.FireboltEngineSpec{Replicas: 3, AutoStop: enabledAutoStopSpec()}
	idle := 30 * time.Minute
	d := decideAutoStopWithEngineIdle(
		spec, spec.AutoStop, &computev1alpha1.FireboltEngineStatus{},
		AutoStopObservation{}, &idle, fixedNow())

	if !d.ScaleAction || d.DesiredReplicas != 0 || d.Reason != AutoStopReasonIdle {
		t.Fatalf("expected scale-down at idle deadline: %+v", d)
	}
}

// Work that blocks a stop does not restart the idle timeout: the engine stops
// at the first check after it reports safe to stop again.
func TestDecideAutoStopWithEngineIdle_StopsOnceSafeToStop(t *testing.T) {
	t.Parallel()

	spec := &computev1alpha1.FireboltEngineSpec{Replicas: 3, AutoStop: enabledAutoStopSpec()}
	status := &computev1alpha1.FireboltEngineStatus{}
	now := fixedNow()

	idle := 45 * time.Minute
	blocked := decideAutoStopWithEngineIdle(
		spec, spec.AutoStop, status, AutoStopObservation{NotSafeToStop: true}, &idle, now)
	if blocked.ScaleAction || blocked.Reason != AutoStopReasonNotSafeToStop {
		t.Fatalf("expected the stop to be blocked: %+v", blocked)
	}
	if blocked.NewLastActivityTime == nil || !blocked.NewLastActivityTime.Time.Equal(now.Add(-idle)) {
		t.Fatalf("the engine's own idle history must still be recorded: %v", blocked.NewLastActivityTime)
	}
	status.LastActivityTime = blocked.NewLastActivityTime

	now = now.Add(time.Minute)
	idle += time.Minute
	stopped := decideAutoStopWithEngineIdle(
		spec, spec.AutoStop, status, AutoStopObservation{}, &idle, now)
	if !stopped.ScaleAction || stopped.DesiredReplicas != 0 || stopped.Reason != AutoStopReasonIdle {
		t.Fatalf("expected scale-down at the first safe check: %+v", stopped)
	}
}

func TestDecideAutoStopWithEngineIdle_DoesNotUndoScrapeFailureGrace(t *testing.T) {
	t.Parallel()

	spec := &computev1alpha1.FireboltEngineSpec{Replicas: 3, AutoStop: enabledAutoStopSpec()}
	grace := metav1.NewTime(fixedNow().Add(-5 * time.Minute))
	idle := time.Hour
	d := decideAutoStopWithEngineIdle(
		spec, spec.AutoStop, &computev1alpha1.FireboltEngineStatus{LastActivityTime: &grace},
		AutoStopObservation{}, &idle, fixedNow())

	if d.ScaleAction {
		t.Fatal("an older engine observation must not erase scrape-failure grace")
	}
	if d.NewLastActivityTime != nil {
		t.Fatalf("older observation must not move last activity backward: %v", d.NewLastActivityTime)
	}
}

func TestScheduleActive_CrossesMidnight(t *testing.T) {
	t.Parallel()

	windows := []computev1alpha1.ScheduleWindow{
		{Start: "22:00", End: "02:00"},
	}
	cases := []struct {
		hour, min int
		want      bool
	}{
		{21, 59, false},
		{22, 0, true},
		{23, 30, true},
		{0, 0, true},
		{1, 59, true},
		{2, 0, false},
		{12, 0, false},
	}
	base := time.Date(2026, time.April, 29, 0, 0, 0, 0, time.UTC)
	for _, tc := range cases {
		now := base.Add(time.Duration(tc.hour)*time.Hour + time.Duration(tc.min)*time.Minute)
		got := scheduleActive(windows, now)
		if got != tc.want {
			t.Errorf("at %02d:%02d: want %v got %v", tc.hour, tc.min, tc.want, got)
		}
	}
}

// TestScheduleActive_MidnightCrossWithDaysFilter pins the contract on
// ScheduleWindow.Days for windows that cross midnight: the post-midnight
// tail belongs to the day on which Start fell, NOT the wall-clock weekday.
// The previous implementation filtered against today only, so a window
// like {Start: "22:00", End: "02:00", Days: ["Wed"]} was silently dropped
// at Thu 01:00 UTC even though that minute is part of Wednesday's window.
func TestScheduleActive_MidnightCrossWithDaysFilter(t *testing.T) {
	t.Parallel()

	// Wed 22:00 → Thu 02:00, restricted to Wednesdays.
	windows := []computev1alpha1.ScheduleWindow{
		{Start: "22:00", End: "02:00", Days: []computev1alpha1.ScheduleDay{"Wed"}},
	}

	// 2026-04-29 is a Wednesday; 04-30 is Thursday; 05-01 is Friday.
	cases := []struct {
		name string
		now  time.Time
		want bool
	}{
		{"Wed 21:59 — before window", time.Date(2026, time.April, 29, 21, 59, 0, 0, time.UTC), false},
		{"Wed 22:00 — start", time.Date(2026, time.April, 29, 22, 0, 0, 0, time.UTC), true},
		{"Wed 23:30 — leading half", time.Date(2026, time.April, 29, 23, 30, 0, 0, time.UTC), true},
		{"Thu 00:00 — trailing half (anchor=Wed)", time.Date(2026, time.April, 30, 0, 0, 0, 0, time.UTC), true},
		{"Thu 01:30 — trailing half (anchor=Wed)", time.Date(2026, time.April, 30, 1, 30, 0, 0, time.UTC), true},
		{"Thu 02:00 — end exclusive", time.Date(2026, time.April, 30, 2, 0, 0, 0, time.UTC), false},
		{"Thu 22:00 — wall clock matches but anchor=Thu", time.Date(2026, time.April, 30, 22, 0, 0, 0, time.UTC), false},
		{"Fri 01:30 — wrong-day trailing", time.Date(2026, time.May, 1, 1, 30, 0, 0, time.UTC), false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := scheduleActive(windows, tc.now); got != tc.want {
				t.Errorf("scheduleActive at %v: want %v got %v", tc.now, tc.want, got)
			}
		})
	}
}

func TestScheduleActive_EmptyWindowNeverActive(t *testing.T) {
	t.Parallel()
	windows := []computev1alpha1.ScheduleWindow{{Start: "12:00", End: "12:00"}}
	if scheduleActive(windows, fixedNow()) {
		t.Fatal("start==end window must never be active")
	}
}

func TestScheduleActive_MalformedTimesIgnored(t *testing.T) {
	t.Parallel()
	windows := []computev1alpha1.ScheduleWindow{
		{Start: "ab:cd", End: "12:00"}, // malformed start
		{Start: "12:00", End: "99:99"}, // malformed end
		{Start: "08:00", End: "18:00"}, // valid catch-all
	}
	// fixedNow is 13:00 — should match the third window.
	if !scheduleActive(windows, fixedNow()) {
		t.Fatal("expected last (valid) window to match")
	}
}

func TestParseHHMM(t *testing.T) {
	t.Parallel()
	cases := []struct {
		in     string
		want   int
		wantOK bool
	}{
		{"00:00", 0, true},
		{"23:59", 23*60 + 59, true},
		{"08:30", 8*60 + 30, true},
		{"24:00", 0, false},
		{"12:60", 0, false},
		{"1:23", 0, false},
		{"12-34", 0, false},
		{"abcde", 0, false},
		{"", 0, false},
	}
	for _, tc := range cases {
		got, ok := parseHHMM(tc.in)
		if ok != tc.wantOK || got != tc.want {
			t.Errorf("parseHHMM(%q) = (%d, %v); want (%d, %v)", tc.in, got, ok, tc.want, tc.wantOK)
		}
	}
}

func TestWeekdayCode(t *testing.T) {
	t.Parallel()
	cases := []struct {
		in   time.Weekday
		want computev1alpha1.ScheduleDay
	}{
		{time.Monday, "Mon"},
		{time.Tuesday, "Tue"},
		{time.Wednesday, "Wed"},
		{time.Thursday, "Thu"},
		{time.Friday, "Fri"},
		{time.Saturday, "Sat"},
		{time.Sunday, "Sun"},
	}
	for _, tc := range cases {
		if got := weekdayCode(tc.in); got != tc.want {
			t.Errorf("weekdayCode(%v) = %q; want %q", tc.in, got, tc.want)
		}
	}
}

// TestRunAutoStop_DisabledClearsStaleStatus verifies the API doc contract on
// LastActivityTime ("Cleared when autoStop is disabled"). When autoStop
// is disabled, runAutoStop must clear LastActivityTime, set
// AutoStopReason="Disabled", and preserve LastScaledAt (which is documented
// as audit trail metadata).
func TestRunAutoStop_DisabledClearsStaleStatus(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = clientgoscheme.AddToScheme(scheme)
	_ = computev1alpha1.AddToScheme(scheme)

	stale := metav1.NewTime(fixedNow().Add(-time.Hour))
	scaledAt := metav1.NewTime(fixedNow().Add(-30 * time.Minute))

	engine := &computev1alpha1.FireboltEngine{
		ObjectMeta: metav1.ObjectMeta{Name: "eng", Namespace: "ns"},
		Spec: computev1alpha1.FireboltEngineSpec{
			Replicas: 3,
			// AutoStop deliberately nil — represents "feature disabled".
		},
		Status: computev1alpha1.FireboltEngineStatus{
			Phase:               computev1alpha1.PhaseStable,
			LastActivityTime:    &stale,
			LastScaledAt:        &scaledAt,
			LastWakeDemandTime:  &stale,
			WakeProtectionUntil: &stale,
			AutoStopReason:      AutoStopReasonActivity, // stale token from a prior active cycle
		},
	}

	fc := fake.NewClientBuilder().
		WithScheme(scheme).
		WithObjects(engine).
		WithStatusSubresource(engine).
		Build()

	r := &FireboltEngineReconciler{Client: fc, Scheme: scheme, MetricsRecorder: metrics.NoOpEngineRecorder{}}

	if _, err := r.runAutoStop(context.Background(), engine, nil); err != nil {
		t.Fatalf("runAutoStop: %v", err)
	}

	got := &computev1alpha1.FireboltEngine{}
	if err := fc.Get(context.Background(), types.NamespacedName{Name: "eng", Namespace: "ns"}, got); err != nil {
		t.Fatalf("get: %v", err)
	}

	if got.Status.AutoStopReason != AutoStopReasonDisabled {
		t.Errorf("AutoStopReason: want %q got %q", AutoStopReasonDisabled, got.Status.AutoStopReason)
	}
	if got.Status.LastActivityTime != nil {
		t.Errorf("LastActivityTime: want nil, got %v", got.Status.LastActivityTime)
	}
	if got.Status.LastWakeDemandTime != nil || got.Status.WakeProtectionUntil != nil {
		t.Fatal("disabled auto-stop retained wake protection")
	}
	if got.Status.LastScaledAt == nil || !got.Status.LastScaledAt.Equal(&scaledAt) {
		t.Errorf("LastScaledAt should be preserved as audit metadata, got %v", got.Status.LastScaledAt)
	}
}

// TestRunAutoStop_DisabledIsIdempotent verifies that calling runAutoStop
// repeatedly when autoStop is disabled and status is already in the
// "disabled, clean" state does not produce spurious status writes.
func TestRunAutoStop_DisabledIsIdempotent(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = clientgoscheme.AddToScheme(scheme)
	_ = computev1alpha1.AddToScheme(scheme)

	engine := &computev1alpha1.FireboltEngine{
		ObjectMeta: metav1.ObjectMeta{Name: "eng", Namespace: "ns", ResourceVersion: "1"},
		Spec:       computev1alpha1.FireboltEngineSpec{Replicas: 3},
		Status: computev1alpha1.FireboltEngineStatus{
			Phase:          computev1alpha1.PhaseStable,
			AutoStopReason: AutoStopReasonDisabled,
		},
	}

	fc := fake.NewClientBuilder().
		WithScheme(scheme).
		WithObjects(engine).
		WithStatusSubresource(engine).
		Build()

	r := &FireboltEngineReconciler{Client: fc, Scheme: scheme, MetricsRecorder: metrics.NoOpEngineRecorder{}}

	if _, err := r.runAutoStop(context.Background(), engine, nil); err != nil {
		t.Fatalf("runAutoStop: %v", err)
	}

	got := &computev1alpha1.FireboltEngine{}
	if err := fc.Get(context.Background(), types.NamespacedName{Name: "eng", Namespace: "ns"}, got); err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.ResourceVersion != "1" {
		t.Errorf("expected no status write (resourceVersion unchanged), got %q", got.ResourceVersion)
	}
}

// runAutoStop reads stop readiness from every running pod of the active
// generation and feeds it to the decision. The pods are served by one HTTP
// server that answers by pod IP, so this covers the scrape, the fold across
// pods and the observation the decision receives.
//
// Not parallel: it swaps the shared metrics HTTP client.
func TestRunAutoStop_StopReadinessFromPodScrapes(t *testing.T) {
	const (
		idleLine = "firebolt_auto_stop_idle_seconds 3600\n"
		safe     = idleLine + "firebolt_safe_to_stop 1\n"
		notSafe  = idleLine + "firebolt_safe_to_stop 0\n"
		// An engine image that does not expose stop readiness.
		idleOnly = idleLine
	)

	tests := []struct {
		name         string
		bodies       map[string]string // by pod IP
		wantReplicas int32
		wantReason   string
	}{
		{
			name:         "every pod safe to stop",
			bodies:       map[string]string{"10.0.0.1": safe, "10.0.0.2": safe},
			wantReplicas: 0,
			wantReason:   AutoStopReasonIdle,
		},
		{
			name:         "one pod not safe to stop",
			bodies:       map[string]string{"10.0.0.1": safe, "10.0.0.2": notSafe},
			wantReplicas: 2,
			wantReason:   AutoStopReasonNotSafeToStop,
		},
		{
			name:         "first pod not safe to stop",
			bodies:       map[string]string{"10.0.0.1": notSafe, "10.0.0.2": safe},
			wantReplicas: 2,
			wantReason:   AutoStopReasonNotSafeToStop,
		},
		{
			name:         "stop readiness not exposed",
			bodies:       map[string]string{"10.0.0.1": idleOnly, "10.0.0.2": idleOnly},
			wantReplicas: 0,
			wantReason:   AutoStopReasonIdle,
		},
		{
			name:         "stop readiness exposed by one pod only",
			bodies:       map[string]string{"10.0.0.1": idleOnly, "10.0.0.2": notSafe},
			wantReplicas: 2,
			wantReason:   AutoStopReasonNotSafeToStop,
		},
		{
			name: "unreadable stop readiness is a failed scrape",
			bodies: map[string]string{
				"10.0.0.1": safe,
				"10.0.0.2": idleLine + "firebolt_safe_to_stop{pod=\"a\"} 0\n",
			},
			wantReplicas: 2,
			wantReason:   AutoStopReasonScrapeFailed,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				host, _, err := net.SplitHostPort(req.Host)
				if err != nil {
					t.Errorf("request host %q: %v", req.Host, err)
				}
				body, ok := tt.bodies[host]
				if !ok {
					t.Errorf("scrape of unexpected pod IP %q", host)
				}
				_, _ = w.Write([]byte(body))
			}))
			defer server.Close()

			original := metricsHTTPClient
			metricsHTTPClient = fixedPortPodIPScraper(strings.TrimPrefix(server.URL, "http://")).client
			t.Cleanup(func() { metricsHTTPClient = original })

			engine := &computev1alpha1.FireboltEngine{
				ObjectMeta: metav1.ObjectMeta{Name: "engine", Namespace: "ns"},
				Spec: computev1alpha1.FireboltEngineSpec{
					Replicas: 2,
					AutoStop: &computev1alpha1.AutoStopSpec{
						Enabled: true, ActiveReplicas: 2,
						IdleTimeout: &metav1.Duration{Duration: 30 * time.Minute},
					},
				},
				Status: computev1alpha1.FireboltEngineStatus{Phase: computev1alpha1.PhaseStable},
			}
			objects := []client.Object{engine}
			for ip := range tt.bodies {
				objects = append(objects, &corev1.Pod{
					ObjectMeta: metav1.ObjectMeta{
						Name: "engine-g0-" + ip, Namespace: "ns",
						Labels: map[string]string{LabelEngine: "engine", LabelGeneration: "0"},
					},
					Status: corev1.PodStatus{Phase: corev1.PodRunning, PodIP: ip},
				})
			}
			scheme := wakeTestScheme(t)
			c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(objects...).
				WithStatusSubresource(engine).Build()
			r := &FireboltEngineReconciler{Client: c, Scheme: scheme,
				MetricsRecorder: metrics.NoOpEngineRecorder{}}

			ctx := context.Background()
			result, err := r.runAutoStop(ctx, engine, nil)
			if err != nil {
				t.Fatal(err)
			}
			if err := c.Get(ctx, client.ObjectKeyFromObject(engine), engine); err != nil {
				t.Fatal(err)
			}
			if engine.Spec.Replicas != tt.wantReplicas {
				t.Errorf("spec.replicas: want %d got %d", tt.wantReplicas, engine.Spec.Replicas)
			}
			if result.Patched != (tt.wantReplicas != 2) {
				t.Errorf("Patched: got %v with replicas %d", result.Patched, engine.Spec.Replicas)
			}
			if engine.Status.AutoStopReason != tt.wantReason {
				t.Errorf("status.autoStopReason: want %q got %q", tt.wantReason, engine.Status.AutoStopReason)
			}
		})
	}
}
