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

// Property tests for computeAutoStopDecision. The decision function is
// pure (no K8s client, no real clock), so a uniform random-input rapid
// harness can drive it through every combination of:
//   - autoStop on/off and the (IdleReplicas, ActiveReplicas, IdleTimeout,
//     PollInterval) tuning knobs
//   - status.LastActivityTime nil vs. age in (-1h, +1h] vs. now
//   - obs.ActiveQueries / obs.SuspendedQueries / obs.ScrapeFailed
//   - obs.NotSafeToStop
//   - obs.WakeRequestedAt nil vs. age in (-2*TTL, +TTL]
//   - an optional Schedule window encompassing or not encompassing now
//
// After every draw, the test asserts the precedence-rule invariants
// listed in computeAutoStopDecision's docstring. The previous coverage
// was example-based (engine_autoStop_test.go), which fixes a single
// concrete (spec, obs, time) triple per case; the random sampler reaches
// the cross-product the example tests never enumerate, so a regression
// that re-orders precedence rules or drops a guard surfaces here even
// when no example happens to hit the broken combination.

import (
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"pgregory.net/rapid"

	computev1alpha1 "github.com/firebolt-db/firebolt-kubernetes-operator/api/v1alpha1"
)

// referenceTime is the synthetic "now" the harness anchors every draw to.
// Avoiding wall-clock time keeps reproductions deterministic across
// machines and CI runs.
var referenceTime = time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)

func TestComputeAutoStopDecision_Properties(t *testing.T) {
	t.Run("wake_freshness", func(t *testing.T) {
		rapid.Check(t, func(t *rapid.T) {
			active := int32(rapid.IntRange(1, 10).Draw(t, "activeReplicas"))
			// Even demand just inside the freshness limit remains protected.
			idle := time.Duration(rapid.IntRange(1, 120).Draw(t, "idleMinutes")) * time.Minute
			idleReplicas := int32(0)
			policy := &computev1alpha1.AutoStopSpec{
				Enabled: true, ActiveReplicas: active, IdleReplicas: &idleReplicas,
				IdleTimeout: &metav1.Duration{Duration: idle},
			}
			// Exercise every boundary on every draw. Schedules, activity, and
			// accepted protection must not mask demand acceptance in this check.
			for _, tc := range []struct {
				name   string
				age    time.Duration
				accept bool
			}{
				{name: "now", age: 0, accept: true},
				{name: "just_fresh", age: DefaultAutoStopWakeTTL - time.Nanosecond, accept: true},
				{name: "at_limit", age: DefaultAutoStopWakeTTL},
				{name: "expired", age: DefaultAutoStopWakeTTL + time.Nanosecond},
				{name: "future", age: -time.Nanosecond},
			} {
				for _, replicas := range []int32{0, active + 1} {
					stamp := referenceTime.Add(-tc.age)
					lastActivity := metav1.NewTime(referenceTime.Add(-2 * idle))
					status := &computev1alpha1.FireboltEngineStatus{LastActivityTime: &lastActivity}
					spec := &computev1alpha1.FireboltEngineSpec{Replicas: replicas, AutoStop: policy}
					dec := computeAutoStopDecision(spec, policy, status,
						AutoStopObservation{WakeRequestedAt: &stamp}, referenceTime)
					if tc.accept {
						if dec.NewLastWakeDemandTime == nil || !dec.NewLastWakeDemandTime.Time.Equal(stamp) ||
							dec.NewWakeProtectionUntil == nil || !dec.NewWakeProtectionUntil.After(referenceTime) {
							t.Fatalf("wake freshness: %s replicas=%d did not accept fresh demand: %+v", tc.name, replicas, dec)
						}
					} else if dec.NewLastWakeDemandTime != nil || dec.NewWakeProtectionUntil != nil {
						t.Fatalf("wake freshness: %s replicas=%d accepted ineligible demand: %+v", tc.name, replicas, dec)
					}
					wantReplicas, wantReason := int32(0), AutoStopReasonStopped
					if tc.accept {
						wantReplicas, wantReason = replicas, AutoStopReasonWakeRequested
						if replicas == 0 {
							wantReplicas = active
						}
					} else if replicas > 0 {
						wantReason = AutoStopReasonIdle
					}
					if dec.DesiredReplicas != wantReplicas || dec.Reason != wantReason ||
						dec.ScaleAction != (replicas != wantReplicas) {
						t.Fatalf("wake freshness: %s replicas=%d got %+v, want replicas=%d reason=%s",
							tc.name, replicas, dec, wantReplicas, wantReason)
					}
				}
			}
		})
	})
	// The general draw below rarely lands on an engine that is quiet, past
	// its idle timeout, above idleReplicas and outside any schedule or wake
	// protection. This check draws only such engines, so the stop-readiness
	// veto is exercised on every iteration.
	t.Run("stop_readiness", func(t *testing.T) {
		rapid.Check(t, func(t *rapid.T) {
			idleReplicas := int32(rapid.IntRange(0, 5).Draw(t, "idleReplicas"))
			replicas := idleReplicas + int32(rapid.IntRange(1, 5).Draw(t, "replicasAboveIdle"))
			idle := time.Duration(rapid.IntRange(1, 120).Draw(t, "idleMinutes")) * time.Minute
			policy := &computev1alpha1.AutoStopSpec{
				Enabled: true, ActiveReplicas: replicas, IdleReplicas: &idleReplicas,
				IdleTimeout: &metav1.Duration{Duration: idle},
			}
			spec := &computev1alpha1.FireboltEngineSpec{Replicas: replicas, AutoStop: policy}
			pastTimeout := time.Duration(rapid.IntRange(0, 7200).Draw(t, "secondsPastTimeout")) * time.Second
			last := metav1.NewTime(referenceTime.Add(-idle - pastTimeout))
			status := &computev1alpha1.FireboltEngineStatus{LastActivityTime: &last}
			notSafe := rapid.Bool().Draw(t, "notSafeToStop")

			dec := computeAutoStopDecision(spec, policy, status,
				AutoStopObservation{NotSafeToStop: notSafe}, referenceTime)

			if dec.NewLastActivityTime != nil {
				t.Fatalf("an idle engine's activity timestamp must not move: %+v", dec)
			}
			if notSafe {
				if dec.ScaleAction || dec.DesiredReplicas != replicas ||
					dec.Reason != AutoStopReasonNotSafeToStop {
					t.Fatalf("idle but not safe to stop must hold %d replicas: %+v", replicas, dec)
				}
				return
			}
			if !dec.ScaleAction || dec.DesiredReplicas != idleReplicas || dec.Reason != AutoStopReasonIdle {
				t.Fatalf("idle and safe to stop must scale %d -> %d: %+v", replicas, idleReplicas, dec)
			}
		})
	})
	t.Run("interactions", func(t *testing.T) {
		rapid.Check(t, func(t *rapid.T) {
			in := drawAutoStopInput(t)
			dec := computeAutoStopDecision(in.spec, in.spec.AutoStop, in.status, in.obs, referenceTime)

			assertAutoStopWellFormed(t, in, dec)
			assertAutoStopPrecedence(t, in, dec)
		})
	})
}

// autoStopInput is the materialized random draw the property checker
// consumes. Keeping spec/status/obs together makes the per-property
// assertions short and lets the rapid trace pinpoint which knob produced
// the failure.
type autoStopInput struct {
	spec   *computev1alpha1.FireboltEngineSpec
	status *computev1alpha1.FireboltEngineStatus
	obs    AutoStopObservation
	// Convenience copies of derived inputs the assertions need to inspect
	// without re-reading them from the struct chain.
	autoStopEnabled   bool
	idleReplicas      int32
	activeReplicas    int32
	idleTimeout       time.Duration
	pollInterval      time.Duration
	scheduleActiveNow bool
	wakeFresh         bool
	wakeProtected     bool
}

func drawAutoStopInput(t *rapid.T) autoStopInput {
	enabled := rapid.Bool().Draw(t, "autoStopEnabled")
	activeReplicas := int32(rapid.IntRange(1, 10).Draw(t, "activeReplicas"))
	idleReplicas := int32(rapid.IntRange(0, int(activeReplicas)).Draw(t, "idleReplicas"))
	idle := time.Duration(rapid.IntRange(1, 120).Draw(t, "idleMinutes")) * time.Minute
	poll := time.Duration(rapid.IntRange(10, 300).Draw(t, "pollSeconds")) * time.Second
	replicas := int32(rapid.IntRange(0, 10).Draw(t, "specReplicas"))

	// Schedule: zero or one window covering or not covering referenceTime.
	var schedule []computev1alpha1.ScheduleWindow
	scheduleActiveNow := false
	switch rapid.IntRange(0, 2).Draw(t, "scheduleShape") {
	case 1:
		schedule = scheduleWindowCovering(referenceTime)
		scheduleActiveNow = true
	case 2:
		schedule = scheduleWindowMissing(referenceTime)
	default:
		// no schedule (0)
	}

	as := &computev1alpha1.AutoStopSpec{
		Enabled:        enabled,
		ActiveReplicas: activeReplicas,
		IdleReplicas:   &idleReplicas,
		IdleTimeout:    &metav1.Duration{Duration: idle},
		PollInterval:   &metav1.Duration{Duration: poll},
		Schedule:       schedule,
	}

	spec := &computev1alpha1.FireboltEngineSpec{
		Replicas: replicas,
		AutoStop: as,
	}

	// status.LastActivityTime: nil or a stamp in (-2*idle, +0] of now.
	var status computev1alpha1.FireboltEngineStatus
	if rapid.Bool().Draw(t, "hasLastActivity") {
		ageSec := rapid.IntRange(0, int(2*idle.Seconds())).Draw(t, "lastActivityAgeSec")
		stamp := metav1.NewTime(referenceTime.Add(-time.Duration(ageSec) * time.Second))
		status.LastActivityTime = &stamp
	}

	active := int64(rapid.IntRange(0, 100).Draw(t, "activeQueries"))
	scrapeFailed := rapid.Bool().Draw(t, "scrapeFailed")
	notSafeToStop := rapid.Bool().Draw(t, "notSafeToStop")
	var wakeAt *time.Time
	wakeFresh := false
	if rapid.Bool().Draw(t, "hasWakeStamp") {
		// Age either inside the TTL (fresh) or outside (stale). 0..2*TTL
		// covers both deterministically.
		ageSec := rapid.IntRange(0, int(2*DefaultAutoStopWakeTTL.Seconds())).Draw(t, "wakeAgeSec")
		stamp := referenceTime.Add(-time.Duration(ageSec) * time.Second)
		wakeAt = &stamp
		wakeFresh = referenceTime.Sub(stamp) < DefaultAutoStopWakeTTL
	}

	if rapid.Bool().Draw(t, "hasAcceptedWake") {
		age := rapid.IntRange(0, int(2*DefaultAutoStopWakeTTL.Seconds())).Draw(t, "acceptedWakeAgeSec")
		stamp := metav1.NewTime(referenceTime.Add(-time.Duration(age) * time.Second))
		status.LastWakeDemandTime = &stamp
		acceptedIdle := time.Duration(rapid.IntRange(1, 600).Draw(t, "idleSecondsAtAcceptance")) * time.Second
		until := metav1.NewTime(stamp.Add(6 * acceptedIdle))
		status.WakeProtectionUntil = &until
		wakeFresh = wakeFresh && (wakeAt != nil && wakeAt.After(stamp.Time))
	}

	deadline := status.WakeProtectionUntil
	if wakeFresh {
		until := metav1.NewTime(wakeAt.Add(6 * idle))
		deadline = &until
	}
	protected := deadline != nil && referenceTime.Before(deadline.Time)

	obs := AutoStopObservation{
		ActiveQueries:   active,
		ScrapeFailed:    scrapeFailed,
		NotSafeToStop:   notSafeToStop,
		WakeRequestedAt: wakeAt,
	}

	return autoStopInput{
		spec: spec, status: &status, obs: obs,
		autoStopEnabled:   enabled,
		idleReplicas:      idleReplicas,
		activeReplicas:    activeReplicas,
		idleTimeout:       idle,
		pollInterval:      poll,
		scheduleActiveNow: scheduleActiveNow,
		wakeFresh:         wakeFresh,
		wakeProtected:     protected,
	}
}

// scheduleWindowCovering returns a single window guaranteed to include
// `now` (which is always referenceTime, UTC). Days-of-week and
// start/end times are pinned around the reference timestamp; the window
// is wide enough that small implementation tweaks (e.g. inclusive vs.
// exclusive end) don't make the test flaky.
func scheduleWindowCovering(now time.Time) []computev1alpha1.ScheduleWindow {
	startHour := now.Hour() - 1
	endHour := now.Hour() + 1
	if startHour < 0 {
		startHour = 0
	}
	if endHour > 23 {
		endHour = 23
	}
	return []computev1alpha1.ScheduleWindow{{
		Days:  []computev1alpha1.ScheduleDay{shortWeekday(now.Weekday())},
		Start: formatHM(startHour, 0),
		End:   formatHM(endHour, 0),
	}}
}

// scheduleWindowMissing returns a single window guaranteed NOT to
// include `now`. Same shape as scheduleWindowCovering but on a
// different weekday so the window covers no overlap with the reference
// time.
func scheduleWindowMissing(now time.Time) []computev1alpha1.ScheduleWindow {
	otherDay := now.AddDate(0, 0, -1).Weekday()
	return []computev1alpha1.ScheduleWindow{{
		Days:  []computev1alpha1.ScheduleDay{shortWeekday(otherDay)},
		Start: "00:00",
		End:   "23:59",
	}}
}

// shortWeekday maps a Go time.Weekday into the 3-letter code
// ScheduleDay accepts (Mon, Tue, Wed, Thu, Fri, Sat, Sun).
func shortWeekday(w time.Weekday) computev1alpha1.ScheduleDay {
	codes := []string{"Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"}
	return computev1alpha1.ScheduleDay(codes[w])
}

func formatHM(h, m int) string {
	return pad2(h) + ":" + pad2(m)
}

func pad2(n int) string {
	if n < 10 {
		return "0" + itoaSmall(n)
	}
	return itoaSmall(n)
}

// itoaSmall is a tiny non-allocating int→string for 0..99. The test
// rig pins hours and minutes so the general strconv.Itoa allocator
// would be overkill; the rapid shrinker prefers cheap helpers because
// every shrink retraces the whole property graph.
func itoaSmall(n int) string {
	const digits = "0123456789"
	if n < 10 {
		return string(digits[n])
	}
	return string(digits[n/10]) + string(digits[n%10])
}

// ---------------------------------------------------------------------
// Property assertions
// ---------------------------------------------------------------------

// assertAutoStopWellFormed checks the structural invariants every
// decision must satisfy regardless of input: non-negative replicas,
// ScaleAction matches DesiredReplicas-vs-current, recognized Reason.
func assertAutoStopWellFormed(t *rapid.T, in autoStopInput, dec AutoStopDecision) {
	if dec.DesiredReplicas < 0 {
		t.Fatalf("DesiredReplicas = %d, want >= 0", dec.DesiredReplicas)
	}
	wantScale := dec.DesiredReplicas != in.spec.Replicas
	if dec.ScaleAction != wantScale {
		t.Fatalf("ScaleAction = %v, want %v (DesiredReplicas=%d, current=%d)",
			dec.ScaleAction, wantScale, dec.DesiredReplicas, in.spec.Replicas)
	}
	if !isKnownAutoStopReason(dec.Reason) {
		t.Fatalf("Reason = %q is not in the known reason set", dec.Reason)
	}
}

// isKnownAutoStopReason guards against silently introducing a new
// reason token without updating consumers (status surfacing, metrics,
// docs). Every reason the production code can emit must appear here.
func isKnownAutoStopReason(r string) bool {
	switch r {
	case AutoStopReasonDisabled,
		AutoStopReasonScheduleActive,
		AutoStopReasonStopped,
		AutoStopReasonActivity,
		AutoStopReasonScrapeFailed,
		AutoStopReasonIdle,
		AutoStopReasonWakeRequested,
		AutoStopReasonInitializing,
		AutoStopReasonNotSafeToStop:
		return true
	}
	return false
}

// assertAutoStopPrecedence checks the precedence rules listed in
// computeAutoStopDecision's docstring. Each rule is gated on the
// preconditions that make it the winning branch, so the assertion is
// vacuous when the winning rule is elsewhere; the rapid harness
// reaches every branch over enough draws.
func assertAutoStopPrecedence(t *rapid.T, in autoStopInput, dec AutoStopDecision) {
	if !in.autoStopEnabled {
		// Rule 1: disabled.
		if dec.Reason != AutoStopReasonDisabled {
			t.Fatalf("autoStop disabled, Reason = %q, want %q", dec.Reason, AutoStopReasonDisabled)
		}
		if dec.DesiredReplicas != in.spec.Replicas {
			t.Fatalf("autoStop disabled, DesiredReplicas = %d, want unchanged %d",
				dec.DesiredReplicas, in.spec.Replicas)
		}
		return
	}

	// Rule 3: schedule active wins over idle / stopped.
	if in.scheduleActiveNow {
		if dec.Reason != AutoStopReasonScheduleActive {
			t.Fatalf("scheduleActive, Reason = %q, want %q", dec.Reason, AutoStopReasonScheduleActive)
		}
		if dec.DesiredReplicas != in.activeReplicas {
			t.Fatalf("scheduleActive, DesiredReplicas = %d, want %d",
				dec.DesiredReplicas, in.activeReplicas)
		}
		return
	}

	if (in.wakeFresh || in.wakeProtected) && in.spec.Replicas == 0 {
		if dec.DesiredReplicas != in.activeReplicas || dec.Reason != AutoStopReasonWakeRequested {
			t.Fatalf("fresh demand failed to wake stopped engine: %+v", dec)
		}
		return
	}

	// Rule 4: stopped engine stays stopped when no schedule / wake.
	if in.spec.Replicas == 0 {
		if dec.Reason != AutoStopReasonStopped {
			t.Fatalf("spec.Replicas==0, Reason = %q, want %q", dec.Reason, AutoStopReasonStopped)
		}
		if dec.DesiredReplicas != 0 {
			t.Fatalf("spec.Replicas==0, DesiredReplicas = %d, want 0", dec.DesiredReplicas)
		}
		return
	}

	// Rule 5: scrape failed refreshes lastActivity AND keeps replicas.
	if in.obs.ScrapeFailed {
		if dec.Reason != AutoStopReasonScrapeFailed {
			t.Fatalf("scrapeFailed, Reason = %q, want %q", dec.Reason, AutoStopReasonScrapeFailed)
		}
		if dec.DesiredReplicas != in.spec.Replicas {
			t.Fatalf("scrapeFailed, DesiredReplicas = %d, want unchanged %d",
				dec.DesiredReplicas, in.spec.Replicas)
		}
		if dec.NewLastActivityTime == nil || !dec.NewLastActivityTime.Time.Equal(referenceTime) {
			t.Fatalf("scrapeFailed, NewLastActivityTime = %+v, want now (%v)",
				dec.NewLastActivityTime, referenceTime)
		}
		return
	}

	// Rule 6: active queries refresh lastActivity AND keep replicas.
	if in.obs.ActiveQueries > 0 {
		if dec.Reason != AutoStopReasonActivity {
			t.Fatalf("ActiveQueries>0, Reason = %q, want %q", dec.Reason, AutoStopReasonActivity)
		}
		if dec.DesiredReplicas != in.spec.Replicas {
			t.Fatalf("ActiveQueries>0, DesiredReplicas = %d, want unchanged %d",
				dec.DesiredReplicas, in.spec.Replicas)
		}
		if dec.NewLastActivityTime == nil || !dec.NewLastActivityTime.Time.Equal(referenceTime) {
			t.Fatalf("ActiveQueries>0, NewLastActivityTime = %+v, want now",
				dec.NewLastActivityTime)
		}
		return
	}

	if in.wakeProtected {
		if dec.DesiredReplicas != in.spec.Replicas || dec.Reason != AutoStopReasonWakeRequested {
			t.Fatalf("fresh demand failed to protect running capacity: %+v", dec)
		}
		return
	}

	// Quiet observation past this point. Two sub-cases:

	// Rule 7: first quiet observation initializes anchor.
	if in.status.LastActivityTime == nil {
		if dec.Reason != AutoStopReasonInitializing {
			t.Fatalf("first quiet obs, Reason = %q, want %q", dec.Reason, AutoStopReasonInitializing)
		}
		if dec.DesiredReplicas != in.spec.Replicas {
			t.Fatalf("first quiet obs, DesiredReplicas = %d, want unchanged", dec.DesiredReplicas)
		}
		if dec.NewLastActivityTime == nil || !dec.NewLastActivityTime.Time.Equal(referenceTime) {
			t.Fatalf("first quiet obs, NewLastActivityTime = %+v, want now",
				dec.NewLastActivityTime)
		}
		return
	}

	// Rule 8: idle-timeout reached AND above floor -> scale down, unless
	// the engine is not safe to stop: then no scale, and the idle history
	// is left alone.
	idleFor := referenceTime.Sub(in.status.LastActivityTime.Time)
	if idleFor >= in.idleTimeout && in.spec.Replicas > in.idleReplicas {
		if in.obs.NotSafeToStop {
			if dec.Reason != AutoStopReasonNotSafeToStop {
				t.Fatalf("idle but not safe to stop, Reason = %q, want %q",
					dec.Reason, AutoStopReasonNotSafeToStop)
			}
			if dec.DesiredReplicas != in.spec.Replicas {
				t.Fatalf("idle but not safe to stop, DesiredReplicas = %d, want unchanged %d",
					dec.DesiredReplicas, in.spec.Replicas)
			}
			if dec.NewLastActivityTime != nil {
				t.Fatalf("idle but not safe to stop, NewLastActivityTime = %+v, want nil",
					dec.NewLastActivityTime)
			}
			return
		}
		if dec.Reason != AutoStopReasonIdle {
			t.Fatalf("idleFor=%s >= IdleTimeout=%s and replicas=%d > min=%d, Reason = %q, want %q",
				idleFor, in.idleTimeout, in.spec.Replicas, in.idleReplicas,
				dec.Reason, AutoStopReasonIdle)
		}
		if dec.DesiredReplicas != in.idleReplicas {
			t.Fatalf("idle scale-down, DesiredReplicas = %d, want IdleReplicas=%d",
				dec.DesiredReplicas, in.idleReplicas)
		}
		return
	}

	// Rule 9: not yet idle OR already at floor -> no scale, reason
	// Activity (the production code reports "Activity" as a stable
	// resting reason when nothing else applies).
	if dec.Reason != AutoStopReasonActivity {
		t.Fatalf("quiet-but-not-idle, Reason = %q, want %q", dec.Reason, AutoStopReasonActivity)
	}
	if dec.DesiredReplicas != in.spec.Replicas {
		t.Fatalf("quiet-but-not-idle, DesiredReplicas = %d, want unchanged", dec.DesiredReplicas)
	}
}
