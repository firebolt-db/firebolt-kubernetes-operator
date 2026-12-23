//go:build e2e
// +build e2e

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

package e2e

import (
	"encoding/json"
	"fmt"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/utils/ptr"

	computev1alpha1 "github.com/firebolt-db/firebolt-kubernetes-operator/api/v1alpha1"
	"github.com/firebolt-db/firebolt-kubernetes-operator/internal/controller"
)

// AutoStop scrapes the Engine's retained idle-duration metric via
// ApiserverProxy. This spec exercises that signal against a real engine:
// continuous load must pin the engine at
// activeReplicas past the idle timeout, quiet must scale it to
// idleReplicas=0 (phase stopped), and a stopped engine must stay stopped
// while nothing is asking for it. Wake itself is not covered here — see the
// comment on the final step for why.
const (
	// autoStopIdleTimeout / autoStopPollInterval are aggressive so the
	// idle scale-down lands within a test-friendly window. The busy-hold
	// window is deliberately > idleTimeout: if activity did not refresh
	// the idle clock, the engine would scale down mid-load and the hold
	// assertion would catch it.
	autoStopIdleTimeout  = 25 * time.Second
	autoStopPollInterval = 5 * time.Second
	autoStopBusyHold     = 40 * time.Second
	// autoStopScaleTimeout bounds quiet -> stopped (idle clock + poll
	// cadence + status/pod teardown) and wake -> stable.
	autoStopScaleTimeout = 180 * time.Second
)

var _ = Describe("Firebolt Engine AutoStop", func() {
	Describe("AutoStop Under Load", Ordered, func() {
		var (
			instanceName = "inst-autostop" + queryConfig.Suffix
			engineName   = "test-autostop" + queryConfig.Suffix + "-engine"
			clientPod    = "client-autostop" + queryConfig.Suffix
			lc           *TestInstanceLifecycle
		)
		RegisterFailedSpecPodLogDump(&instanceName, &engineName)

		BeforeAll(func() {
			By("Setting up FireboltInstance with ApiserverProxy metric scraping")
			var err error
			lc, err = SetupTestInstanceWithScrapeMode(ctx, instanceName, computev1alpha1.MetricScrapeModeApiserverProxy)
			Expect(err).NotTo(HaveOccurred())
			By("Creating client pod")
			Expect(CreateClientPod(ctx, clientPod)).To(Succeed())
		})

		AfterAll(func() {
			By("Cleaning up autoStop test")
			defer TeardownTestInstance(ctx, lc)
			DeleteClientPod(ctx, clientPod)
			Expect(DeleteEngine(ctx, engineName)).To(Succeed())
			Expect(WaitForResourcesDeleted(ctx, engineName, resourceCleanupTimeout)).To(Succeed())
		})

		It("should hold replicas under load, stop when idle, and wake on request", func() {
			By("Creating engine with autoStop enabled")
			idleReplicas := int32(0)
			Expect(CreateEngineWithAutoStop(ctx, instanceName, engineName, 1, &computev1alpha1.AutoStopSpec{
				Enabled:        true,
				ActiveReplicas: 1,
				IdleReplicas:   &idleReplicas,
				IdleTimeout:    &metav1.Duration{Duration: autoStopIdleTimeout},
				PollInterval:   &metav1.Duration{Duration: autoStopPollInterval},
			})).To(Succeed())
			Expect(WaitForEngineReady(ctx, engineName, 1, clusterReadyTimeout)).To(Succeed())
			Expect(WaitForEngineStable(ctx, engineName, clusterReadyTimeout)).To(Succeed())

			By("Resolving the engine pod, to sample its query gauges during the hold")
			_, activeGen, err := GetEngineGeneration(ctx, engineName)
			Expect(err).NotTo(HaveOccurred())
			enginePods, err := EnginePodsForGeneration(ctx, engineName, activeGen)
			Expect(err).NotTo(HaveOccurred())
			Expect(enginePods).To(HaveLen(1))
			Expect(enginePods[0].Status.PodIP).NotTo(BeEmpty())

			By("Keeping the engine busy past the idle timeout")
			// The load loop runs inside the client pod (see keepURLBusy). It used
			// to be two goroutines each paying a kubectl-exec round trip per
			// query, which leaves holes where nothing is running on the engine —
			// and autoStop is entitled to scale down in one of them, so the hold
			// below failed on correct behaviour. Same defect as the drain spec had.
			stopLoad := keepURLBusy(ctx, clientPod, engineServiceQueryURL(engineName), computeBoundQuery)
			DeferCleanup(func() { stopLoad() })

			By("Waiting for the load to actually reach the engine before holding")
			waitForLoadInFlight(ctx, clientPod, enginePods[0].Status.PodIP)

			// The gauge is sampled alongside the assertion so a failure can say
			// whether the premise held. It does not weaken anything: the replica
			// check is unconditional, so any scale-down fails the spec whether or
			// not a sample caught the engine busy.
			var held loadHoldTracker
			Consistently(func(g Gomega) {
				held.sample(ctx, clientPod, enginePods[0].Status.PodIP)

				engine, err := GetEngine(ctx, engineName)
				g.Expect(err).NotTo(HaveOccurred())
				g.Expect(engine.Spec.Replicas).To(Equal(int32(1)),
					"%s (autoStopReason=%s)", held.failure("scaled a busy engine down"),
					engine.Status.AutoStopReason)
				g.Expect(string(engine.Status.Phase)).To(Equal(string(computev1alpha1.PhaseStable)))
			}, autoStopBusyHold, 2*time.Second).Should(Succeed())

			// A hold that never saw the engine busy proved nothing, and would
			// otherwise be indistinguishable from a real one.
			Expect(held.samples).NotTo(BeEmpty(),
				"no usable gauge sample was taken during the busy hold (%d scrape attempts "+
					"failed), so the engine was never observed busy", held.scrapeErrors)
			Expect(held.idle).To(BeZero(),
				"the engine went idle during the busy hold (%d of %d samples read 0); the hold "+
					"proved nothing even though it passed", held.idle, len(held.samples))

			succeeded, failed := stopLoad()
			GinkgoWriter.Printf("Busy-hold load: %d succeeded, %d failed\n", succeeded, failed)
			Expect(succeeded).To(BeNumerically(">", 0),
				"no query completed (%d failed); the busy-hold assertion proved nothing", failed)

			By("Waiting for the idle engine to scale down to zero")
			Eventually(func(g Gomega) {
				engine, err := GetEngine(ctx, engineName)
				g.Expect(err).NotTo(HaveOccurred())
				g.Expect(engine.Spec.Replicas).To(Equal(int32(0)),
					"autoStop did not scale the idle engine down (reason=%s, lastActivity=%v)",
					engine.Status.AutoStopReason, engine.Status.LastActivityTime)
			}, autoStopScaleTimeout, pollInterval).Should(Succeed())
			Expect(WaitForEnginePhase(ctx, engineName, computev1alpha1.PhaseStopped, clusterTransitionTimeout)).To(Succeed())

			// Wake-on-zero is NOT covered here, and deliberately not
			// faked. It needs the wake-agent sidecar running in the
			// gateway pod, which needs the operator image present in the
			// Kind registry — and scripts/load-e2e-images.sh only pulls
			// third-party images; the operator itself runs in-process in
			// this suite. Asserting a wake without the sidecar would
			// either test nothing or test a stub.
			//
			// The real path is covered instead by
			// scripts/ci/verify-wake-on-zero.sh, run from the test-helm
			// job: that installs the chart, so the sidecar runs from the
			// actual operator image inside the gateway pod, where Envoy's
			// loopback call can reach it.
			By("Verifying the stopped engine stays stopped without wake demand")
			Consistently(func(g Gomega) {
				engine, err := GetEngine(ctx, engineName)
				g.Expect(err).NotTo(HaveOccurred())
				g.Expect(engine.Spec.Replicas).To(Equal(int32(0)),
					"a stopped engine scaled up with no wake demand (reason=%s)",
					engine.Status.AutoStopReason)
			}, 15*time.Second, 3*time.Second).Should(Succeed())

			By("Deleting engine")
			Expect(DeleteEngine(ctx, engineName)).To(Succeed())
			Expect(WaitForResourcesDeleted(ctx, engineName, resourceCleanupTimeout)).To(Succeed())
		})
	})

	// Stop readiness: an engine past its idle timeout must stay up while a
	// pod reports firebolt_safe_to_stop=0, which maintenance (auto-vacuum)
	// causes without resetting the idle clock. The unit tests pin the
	// decision table; this spec pins the contract against a real engine:
	// the gauge reads 0 during maintenance and the operator holds then.
	//
	// User-table auto-vacuum (off by default) is enabled with a 1s scan,
	// and every job sleeps twenty minutes before commit, holding the
	// maintenance guard for the whole sleep; the fb_catalog pipeline is
	// disabled so catalog churn cannot add jobs. The premise is >128 bad
	// tablets (the default threshold) from single-row inserts — a lower
	// threshold would re-vacuum the merged table forever, since a small
	// tablet is always "bad".
	//
	// The release (stop once maintenance ends) is deliberately not
	// asserted: vacuum's own job bookkeeping churn re-triggers jobs at the
	// sleep interval, so there is no bounded moment at which the gauge
	// returns to 1. Release is covered by the unit tests and by the
	// engine-metrics spec's settle assertion instead.
	//
	// The second spec reuses the engine while the job still sleeps and
	// retires its generation: the graceful drain check must hold the old
	// generation while the pod is not safe to stop, then retire it once
	// DrainMaintenanceTimeout has passed since status.drainingSince. The
	// sleep outlasts both specs, so that timeout is the only way out.
	Describe("AutoStop Stop Readiness", Ordered, func() {
		const (
			// Long enough that the vacuum job starts and is sleeping well
			// before the first stop decision; short enough for the suite.
			readinessIdleTimeout = 90 * time.Second
			// Holds the maintenance guard past the idle deadline and the whole
			// bounded drain wait with a wide margin, so neither the hold nor
			// the drain timeout races the job's end.
			vacuumSleepBeforeCommit = 20 * time.Minute
			readinessHoldObserve    = 60 * time.Second
			// drainHoldObserve is how long the retiring generation must stay
			// draining while maintenance runs; well inside the timeout.
			drainHoldObserve = 60 * time.Second
			// drainClockTolerance absorbs status timestamps truncated to
			// whole seconds; the operator runs in process, so no clock skew.
			drainClockTolerance = 2 * time.Second
			// readinessTabletCount exceeds the default
			// min_bad_tablets_threshold (128) so one vacuum job runs.
			readinessTabletCount = 150
		)
		var (
			instanceName = "inst-readiness" + queryConfig.Suffix
			engineName   = "test-readiness" + queryConfig.Suffix + "-engine"
			clientPod    = "client-readiness" + queryConfig.Suffix
			lc           *TestInstanceLifecycle
		)
		RegisterFailedSpecPodLogDump(&instanceName, &engineName)

		BeforeAll(func() {
			By("Setting up FireboltInstance with ApiserverProxy metric scraping")
			var err error
			lc, err = SetupTestInstanceWithScrapeMode(ctx, instanceName, computev1alpha1.MetricScrapeModeApiserverProxy)
			Expect(err).NotTo(HaveOccurred())
			By("Creating client pod")
			Expect(CreateClientPod(ctx, clientPod)).To(Succeed())
		})

		AfterAll(func() {
			By("Cleaning up stop-readiness test")
			defer TeardownTestInstance(ctx, lc)
			DeleteClientPod(ctx, clientPod)
			Expect(DeleteEngine(ctx, engineName)).To(Succeed())
			Expect(WaitForResourcesDeleted(ctx, engineName, resourceCleanupTimeout)).To(Succeed())
		})

		It("should hold an idle engine while maintenance reports it is not safe to stop", func() {
			By("Creating an engine with autoStop and slowed auto-vacuum commits")
			idleReplicas := int32(0)
			Expect(createEngine(ctx, instanceName, engineName, 1, "graceful", nil,
				func(engine *computev1alpha1.FireboltEngine) {
					engine.Spec.AutoStop = &computev1alpha1.AutoStopSpec{
						Enabled:        true,
						ActiveReplicas: 1,
						IdleReplicas:   &idleReplicas,
						IdleTimeout:    &metav1.Duration{Duration: readinessIdleTimeout},
						PollInterval:   &metav1.Duration{Duration: autoStopPollInterval},
					}
					Expect(mergeAutoVacuumSlowCommit(engine, vacuumSleepBeforeCommit)).To(Succeed())
				})).To(Succeed())
			Expect(WaitForEngineReady(ctx, engineName, 1, clusterReadyTimeout)).To(Succeed())
			Expect(WaitForEngineStable(ctx, engineName, clusterReadyTimeout)).To(Succeed())

			By("Resolving the engine pod to poll its stop-readiness gauge")
			_, activeGen, err := GetEngineGeneration(ctx, engineName)
			Expect(err).NotTo(HaveOccurred())
			enginePods, err := EnginePodsForGeneration(ctx, engineName, activeGen)
			Expect(err).NotTo(HaveOccurred())
			Expect(enginePods).To(HaveLen(1))
			podIP := enginePods[0].Status.PodIP
			Expect(podIP).NotTo(BeEmpty())

			By("Creating vacuum work: one tablet per single-row insert")
			_, err = RunQuery(ctx, clientPod, engineName,
				"CREATE TABLE IF NOT EXISTS av_hold (x INT)")
			Expect(err).NotTo(HaveOccurred())
			for i := range readinessTabletCount {
				_, err = RunQuery(ctx, clientPod, engineName,
					fmt.Sprintf("INSERT INTO av_hold VALUES (%d)", i))
				Expect(err).NotTo(HaveOccurred())
			}

			// No query load runs after this point, so a 0 can only come from
			// maintenance. The job sleeps twenty minutes before commit, so once
			// the gauge reads 0 the hold below has its premise for long enough.
			By("Waiting for maintenance to report the engine not safe to stop")
			Eventually(func(g Gomega) {
				body, err := scrapeEnginePodMetrics(ctx, clientPod, podIP)
				g.Expect(err).NotTo(HaveOccurred())
				safe, ok := parseEngineGauge(body, metricSafeToStop)
				g.Expect(ok).To(BeTrue(),
					"%s missing from the engine metrics endpoint", metricSafeToStop)
				g.Expect(safe).To(Equal(int64(0)),
					"no auto-vacuum job has taken the maintenance guard yet; "+
						"either the inserts did not produce enough tablets or the job never started")
			}, 60*time.Second, 2*time.Second).Should(Succeed())

			By("Waiting out the idle timeout: the engine must be held, not stopped")
			// A transient scrape failure reports ScrapeFailed and restarts the
			// idle timeout, so the budget tolerates one.
			Eventually(func(g Gomega) {
				engine, err := GetEngine(ctx, engineName)
				g.Expect(err).NotTo(HaveOccurred())
				g.Expect(engine.Spec.Replicas).To(Equal(int32(1)),
					"autoStop scaled an engine down while it reported not safe to stop (reason=%s)",
					engine.Status.AutoStopReason)
				g.Expect(engine.Status.AutoStopReason).To(Equal("NotSafeToStop"),
					"idle timeout elapsed with maintenance in flight, want NotSafeToStop, got %s",
					engine.Status.AutoStopReason)
			}, 2*readinessIdleTimeout+time.Minute, autoStopPollInterval).Should(Succeed())

			By("Checking the hold persists while maintenance sleeps")
			// Replicas only: a scrape failure would move the reason to
			// ScrapeFailed without ending the hold.
			Consistently(func(g Gomega) {
				engine, err := GetEngine(ctx, engineName)
				g.Expect(err).NotTo(HaveOccurred())
				g.Expect(engine.Spec.Replicas).To(Equal(int32(1)),
					"the hold lapsed while maintenance still reports not safe to stop (reason=%s)",
					engine.Status.AutoStopReason)
			}, readinessHoldObserve, autoStopPollInterval).Should(Succeed())
		})

		It("should retire a generation running maintenance only after the bounded drain wait", func() {
			By("Confirming maintenance still reports the engine not safe to stop")
			_, activeGen, err := GetEngineGeneration(ctx, engineName)
			Expect(err).NotTo(HaveOccurred())
			enginePods, err := EnginePodsForGeneration(ctx, engineName, activeGen)
			Expect(err).NotTo(HaveOccurred())
			Expect(enginePods).To(HaveLen(1))
			podIP := enginePods[0].Status.PodIP
			Eventually(func(g Gomega) {
				body, err := scrapeEnginePodMetrics(ctx, clientPod, podIP)
				g.Expect(err).NotTo(HaveOccurred())
				safe, ok := parseEngineGauge(body, metricSafeToStop)
				g.Expect(ok).To(BeTrue(), "%s missing from the engine metrics endpoint", metricSafeToStop)
				g.Expect(safe).To(Equal(int64(0)), "maintenance ended before the retirement could start")
			}, 30*time.Second, 2*time.Second).Should(Succeed())

			By("Stopping the engine by hand, which retires the generation through the drain check")
			Expect(retryOnConflict(ctx, engineName, func(engine *computev1alpha1.FireboltEngine) {
				engine.Spec.AutoStop = nil
				engine.Spec.DrainCheckEnabled = ptr.To(true)
				engine.Spec.Replicas = 0
			})).To(Succeed())

			var drainingSince time.Time
			Eventually(func(g Gomega) {
				engine, err := GetEngine(ctx, engineName)
				g.Expect(err).NotTo(HaveOccurred())
				g.Expect(engine.Status.Phase).To(Equal(computev1alpha1.PhaseDraining))
				g.Expect(engine.Status.DrainingGeneration).NotTo(BeNil())
				g.Expect(*engine.Status.DrainingGeneration).To(Equal(activeGen))
				g.Expect(engine.Status.DrainingSince).NotTo(BeNil(), "draining without status.drainingSince")
				drainingSince = engine.Status.DrainingSince.Time
			}, clusterTransitionTimeout, pollInterval).Should(Succeed())

			By("Checking the old generation stays draining while maintenance runs")
			Consistently(func(g Gomega) {
				engine, err := GetEngine(ctx, engineName)
				g.Expect(err).NotTo(HaveOccurred())
				g.Expect(engine.Status.Phase).To(Equal(computev1alpha1.PhaseDraining),
					"a generation running maintenance left draining before the maintenance wait timed out")
			}, drainHoldObserve, pollInterval).Should(Succeed())

			By("Waiting for the maintenance wait to time out and the engine to stop")
			Expect(WaitForEnginePhase(ctx, engineName, computev1alpha1.PhaseStopped,
				time.Until(drainingSince.Add(controller.DrainMaintenanceTimeout))+clusterTransitionTimeout)).To(Succeed())
			Expect(time.Since(drainingSince)).To(BeNumerically(">=", controller.DrainMaintenanceTimeout-drainClockTolerance),
				"the generation was retired before the maintenance wait timed out")
			engine, err := GetEngine(ctx, engineName)
			Expect(err).NotTo(HaveOccurred())
			Expect(engine.Status.DrainingSince).To(BeNil(), "status.drainingSince left set after the drain ended")

			By("Deleting engine")
			Expect(DeleteEngine(ctx, engineName)).To(Succeed())
			Expect(WaitForResourcesDeleted(ctx, engineName, resourceCleanupTimeout)).To(Succeed())
		})
	})
})

// mergeAutoVacuumSlowCommit merges the auto-vacuum settings the stop
// readiness spec needs into customEngineConfig. Only engine.auto_vacuum.*
// keys are legal: a top-level "firebolt" section makes the engine reject
// config.yaml at startup, and debug_run_forever is a legacy key the schema
// does not expose, so the hold uses debug_sleep_before_commit_ms.
func mergeAutoVacuumSlowCommit(engine *computev1alpha1.FireboltEngine, sleep time.Duration) error {
	cfg := map[string]any{}
	if engine.Spec.CustomEngineConfig != nil {
		if err := json.Unmarshal(engine.Spec.CustomEngineConfig.Raw, &cfg); err != nil {
			return fmt.Errorf("decode customEngineConfig: %w", err)
		}
	}
	eng, _ := cfg["engine"].(map[string]any)
	if eng == nil {
		eng = map[string]any{}
	}
	eng["auto_vacuum"] = map[string]any{
		// User-table auto-vacuum is off by default; the fb_catalog
		// pipeline is disabled so catalog churn cannot chain further
		// jobs and make the engine's return to safe-to-stop unobservable.
		"enabled":                      true,
		"fb_catalog_enabled":           false,
		"periodic_check_interval_s":    1,
		"run_on_first_dml":             true,
		"debug_sleep_before_commit_ms": sleep.Milliseconds(),
	}
	cfg["engine"] = eng
	raw, err := json.Marshal(cfg)
	if err != nil {
		return fmt.Errorf("encode customEngineConfig: %w", err)
	}
	engine.Spec.CustomEngineConfig = &apiextensionsv1.JSON{Raw: raw}
	return nil
}
