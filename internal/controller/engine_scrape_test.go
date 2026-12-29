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
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	computev1alpha1 "github.com/firebolt-db/firebolt-kubernetes-operator/api/v1alpha1"
	"github.com/firebolt-db/firebolt-kubernetes-operator/internal/metrics"
)

// fakeScraper drives the metric consumers without standing up a network server.
type fakeScraper struct {
	mode computev1alpha1.MetricScrapeMode
	resp []byte
	err  error
}

func (f *fakeScraper) Mode() computev1alpha1.MetricScrapeMode {
	if f.mode == "" {
		return computev1alpha1.MetricScrapeModePodIP
	}
	return f.mode
}
func (f *fakeScraper) Scrape(_ context.Context, _ *corev1.Pod) ([]byte, error) {
	return f.resp, f.err
}

func hostPortFromURL(t *testing.T, u string) (string, int) {
	t.Helper()
	u = strings.TrimPrefix(u, "http://")
	h, p, err := net.SplitHostPort(u)
	if err != nil {
		t.Fatalf("split %q: %v", u, err)
	}
	pn, err := strconv.Atoi(p)
	if err != nil {
		t.Fatalf("parse port %q: %v", p, err)
	}
	return h, pn
}

// fixedPortPodIPScraper hijacks the http.Transport dialer so the
// production Scrape URL (PodIP:MetricsPort/MetricsPath) actually
// connects to httptest's random port.
func fixedPortPodIPScraper(realAddr string) *podIPScraper {
	transport := &http.Transport{
		DisableKeepAlives: true,
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			d := net.Dialer{}
			return d.DialContext(ctx, network, realAddr)
		},
	}
	return &podIPScraper{client: &http.Client{Transport: transport}}
}

func TestPodIPScraper_HappyPath(t *testing.T) {
	body := "firebolt_running_queries 0\nfirebolt_suspended_queries 0\n"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.URL.Path != MetricsPath {
			t.Errorf("path: want %q got %q", MetricsPath, req.URL.Path)
		}
		_, _ = w.Write([]byte(body))
	}))
	defer server.Close()

	host, _ := hostPortFromURL(t, server.URL)
	scraper := fixedPortPodIPScraper(strings.TrimPrefix(server.URL, "http://"))
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: "engine-0", Namespace: "ns"},
		Status:     corev1.PodStatus{PodIP: host, Phase: corev1.PodRunning},
	}
	raw, err := scraper.Scrape(context.Background(), pod)
	if err != nil {
		t.Fatalf("scrape: %v", err)
	}
	if string(raw) != body {
		t.Errorf("body: want %q got %q", body, string(raw))
	}
	if scraper.Mode() != computev1alpha1.MetricScrapeModePodIP {
		t.Errorf("Mode: want PodIP got %q", scraper.Mode())
	}
}

func TestPodIPScraper_MissingPodIP(t *testing.T) {
	scraper := &podIPScraper{client: metricsHTTPClient}
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: "engine-0", Namespace: "ns"},
		Status:     corev1.PodStatus{Phase: corev1.PodRunning},
	}
	_, err := scraper.Scrape(context.Background(), pod)
	if err == nil {
		t.Fatal("expected error for empty PodIP, got nil")
	}
	if !strings.Contains(err.Error(), "no PodIP") {
		t.Errorf("error wording: %v", err)
	}
}

func TestReadCappedMetricsBody_AtLimit(t *testing.T) {
	t.Parallel()
	want := bytes.Repeat([]byte("m"), maxMetricsResponseBytes)
	got, err := readCappedMetricsBody(bytes.NewReader(want))
	if err != nil {
		t.Fatalf("readCappedMetricsBody(limit): %v", err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("body: got %d bytes, want %d", len(got), len(want))
	}
}

func TestReadCappedMetricsBody_OverLimit(t *testing.T) {
	t.Parallel()
	// Offer more than the cap so a silent truncate would still return
	// maxMetricsResponseBytes without error. The helper must refuse.
	src := bytes.Repeat([]byte("m"), maxMetricsResponseBytes+4096)
	got, err := readCappedMetricsBody(bytes.NewReader(src))
	if err == nil {
		t.Fatalf("expected error for oversized body, got %d bytes", len(got))
	}
	if !strings.Contains(err.Error(), strconv.Itoa(maxMetricsResponseBytes)) {
		t.Errorf("error should name the cap, got %v", err)
	}
	if got != nil {
		t.Errorf("oversized read must not return a body, got %d bytes", len(got))
	}
}

func TestPodIPScraper_RejectsOversizedBody(t *testing.T) {
	t.Parallel()
	gauges := "firebolt_running_queries 0\nfirebolt_suspended_queries 0\n"
	// Stream well past the cap; the client must stop and error rather
	// than buffer the whole response.
	oversize := gauges + strings.Repeat("# pad\n", (maxMetricsResponseBytes/len("# pad\n"))+8)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, oversize)
	}))
	t.Cleanup(server.Close)

	host, _ := hostPortFromURL(t, server.URL)
	scraper := fixedPortPodIPScraper(strings.TrimPrefix(server.URL, "http://"))
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: "engine-0", Namespace: "ns"},
		Status:     corev1.PodStatus{PodIP: host, Phase: corev1.PodRunning},
	}
	got, err := scraper.Scrape(context.Background(), pod)
	if err == nil {
		t.Fatalf("expected oversized /metrics to fail, got %d bytes", len(got))
	}
	if !strings.Contains(err.Error(), strconv.Itoa(maxMetricsResponseBytes)) {
		t.Errorf("error should name the cap, got %v", err)
	}
}

func TestPodIPScraper_AcceptsBodyAtCap(t *testing.T) {
	t.Parallel()
	gauges := "firebolt_running_queries 0\nfirebolt_suspended_queries 0\n"
	if len(gauges) > maxMetricsResponseBytes {
		t.Fatal("gauge preamble longer than cap")
	}
	body := gauges + strings.Repeat("x", maxMetricsResponseBytes-len(gauges))
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(server.Close)

	host, _ := hostPortFromURL(t, server.URL)
	scraper := fixedPortPodIPScraper(strings.TrimPrefix(server.URL, "http://"))
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: "engine-0", Namespace: "ns"},
		Status:     corev1.PodStatus{PodIP: host, Phase: corev1.PodRunning},
	}
	got, err := scraper.Scrape(context.Background(), pod)
	if err != nil {
		t.Fatalf("scrape at cap: %v", err)
	}
	if string(got) != body {
		t.Fatalf("body: got %d bytes, want %d", len(got), len(body))
	}
}

func TestPodIPScraper_Non200Surfaced(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "metrics handler busy", http.StatusServiceUnavailable)
	}))
	defer server.Close()

	host, _ := hostPortFromURL(t, server.URL)
	scraper := fixedPortPodIPScraper(strings.TrimPrefix(server.URL, "http://"))
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: "engine-0", Namespace: "ns"},
		Status:     corev1.PodStatus{PodIP: host, Phase: corev1.PodRunning},
	}
	_, err := scraper.Scrape(context.Background(), pod)
	if err == nil {
		t.Fatal("expected non-200 to surface as error")
	}
	if !strings.Contains(err.Error(), "503") {
		t.Errorf("expected 503 in error, got %v", err)
	}
}

// Both pod-IP scrape clients must refuse redirects; otherwise a spoofed
// pod can bounce the operator at cloud metadata or other internal URLs.
func TestScrapeHTTPClientsRefuseRedirects(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		client *http.Client
	}{
		{name: "metricsHTTPClient", client: metricsHTTPClient},
		{name: "wakeDemandHTTPClient", client: wakeDemandHTTPClient},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.client.CheckRedirect == nil {
				t.Fatal("CheckRedirect is nil; client would follow Go's default of up to 10 redirects")
			}
			if err := tc.client.CheckRedirect(&http.Request{}, nil); !errors.Is(err, http.ErrUseLastResponse) {
				t.Fatalf("CheckRedirect() = %v, want http.ErrUseLastResponse", err)
			}
		})
	}
}

// A spoofed engine returning 302 to an internal URL must not be chased.
func TestPodIPScraperDoesNotFollowRedirects(t *testing.T) {
	t.Parallel()

	var baitHit atomic.Bool
	bait := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		baitHit.Store(true)
	}))
	t.Cleanup(bait.Close)

	redirector := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, bait.URL+"/latest/meta-data/", http.StatusFound)
	}))
	t.Cleanup(redirector.Close)

	host, _ := hostPortFromURL(t, redirector.URL)
	realAddr := strings.TrimPrefix(redirector.URL, "http://")
	scraper := &podIPScraper{client: &http.Client{
		CheckRedirect: metricsHTTPClient.CheckRedirect,
		Transport: &http.Transport{
			DisableKeepAlives: true,
			DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
				d := net.Dialer{}
				return d.DialContext(ctx, network, realAddr)
			},
		},
	}}
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: "engine-0", Namespace: "ns"},
		Status:     corev1.PodStatus{PodIP: host, Phase: corev1.PodRunning},
	}

	_, err := scraper.Scrape(context.Background(), pod)
	if err == nil {
		t.Fatal("Scrape() succeeded against a redirecting metrics endpoint")
	}
	if !strings.Contains(err.Error(), "302") {
		t.Errorf("error should surface the redirect status, got %v", err)
	}
	if baitHit.Load() {
		t.Fatal("metrics scrape client followed a redirect to the bait server")
	}
}

func TestTrimLeadingSlash(t *testing.T) {
	cases := map[string]string{
		"/metrics":  "metrics",
		"metrics":   "metrics",
		"//metrics": "/metrics",
		"":          "",
		"/":         "",
	}
	for in, want := range cases {
		if got := trimLeadingSlash(in); got != want {
			t.Errorf("trimLeadingSlash(%q) = %q; want %q", in, got, want)
		}
	}
}

// TestResolveMetricScrapeMode covers explicit, empty, and missing
// instance. The default is asserted via MetricScrapeModeDefault so a
// change to the default doesn't fan out across tests.
func TestResolveMetricScrapeMode(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = clientgoscheme.AddToScheme(scheme)
	_ = computev1alpha1.AddToScheme(scheme)

	const ns = "ns"
	const instName = "instance"

	engine := &computev1alpha1.FireboltEngine{
		ObjectMeta: metav1.ObjectMeta{Name: "eng", Namespace: ns},
		Spec:       computev1alpha1.FireboltEngineSpec{InstanceRef: instName},
	}
	instanceWithMode := func(mode computev1alpha1.MetricScrapeMode) *computev1alpha1.FireboltInstance {
		return &computev1alpha1.FireboltInstance{
			ObjectMeta: metav1.ObjectMeta{Name: instName, Namespace: ns},
			Spec:       computev1alpha1.FireboltInstanceSpec{MetricScrapeMode: mode},
		}
	}

	tests := []struct {
		name    string
		objects []client.Object
		want    computev1alpha1.MetricScrapeMode
	}{
		{
			name:    "instance missing falls back to default",
			objects: []client.Object{engine},
			want:    MetricScrapeModeDefault,
		},
		{
			name:    "instance with empty mode falls back to default",
			objects: []client.Object{engine, instanceWithMode("")},
			want:    MetricScrapeModeDefault,
		},
		{
			name:    "explicit PodIP is honored",
			objects: []client.Object{engine, instanceWithMode(computev1alpha1.MetricScrapeModePodIP)},
			want:    computev1alpha1.MetricScrapeModePodIP,
		},
		{
			name:    "explicit ApiserverProxy is honored",
			objects: []client.Object{engine, instanceWithMode(computev1alpha1.MetricScrapeModeApiserverProxy)},
			want:    computev1alpha1.MetricScrapeModeApiserverProxy,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fc := fake.NewClientBuilder().
				WithScheme(scheme).
				WithObjects(tt.objects...).
				Build()
			r := &FireboltEngineReconciler{
				Client:          fc,
				Scheme:          scheme,
				MetricsRecorder: metrics.NoOpEngineRecorder{},
			}
			got := r.resolveMetricScrapeMode(context.Background(), engine)
			if got != tt.want {
				t.Errorf("resolveMetricScrapeMode = %q; want %q", got, tt.want)
			}
		})
	}
}

// TestNewPodMetricScraperDispatch pins the factory's mode -> concrete
// type mapping, including the fail-closed branch for unknown values.
func TestNewPodMetricScraperDispatch(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = clientgoscheme.AddToScheme(scheme)
	_ = computev1alpha1.AddToScheme(scheme)

	const ns = "ns"
	const instName = "instance"

	engine := &computev1alpha1.FireboltEngine{
		ObjectMeta: metav1.ObjectMeta{Name: "eng", Namespace: ns},
		Spec:       computev1alpha1.FireboltEngineSpec{InstanceRef: instName},
	}
	makeInst := func(mode computev1alpha1.MetricScrapeMode) *computev1alpha1.FireboltInstance {
		return &computev1alpha1.FireboltInstance{
			ObjectMeta: metav1.ObjectMeta{Name: instName, Namespace: ns},
			Spec:       computev1alpha1.FireboltInstanceSpec{MetricScrapeMode: mode},
		}
	}

	// A zero-valued *kubernetes.Clientset is enough — we only assert
	// the returned type. The nil-clientset path is in its own test.
	clientset := &kubernetes.Clientset{}

	tests := []struct {
		name    string
		inst    *computev1alpha1.FireboltInstance
		wantTyp string
	}{
		{name: "PodIP", inst: makeInst(computev1alpha1.MetricScrapeModePodIP), wantTyp: "*controller.podIPScraper"},
		{name: "ApiserverProxy", inst: makeInst(computev1alpha1.MetricScrapeModeApiserverProxy), wantTyp: "*controller.apiserverProxyScraper"},
		{name: "default falls through to PodIP", inst: makeInst(""), wantTyp: "*controller.podIPScraper"},
		{name: "unknown mode falls closed", inst: makeInst("Bogus"), wantTyp: "*controller.unknownModeScraper"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fc := fake.NewClientBuilder().
				WithScheme(scheme).
				WithObjects(engine, tt.inst).
				Build()
			r := &FireboltEngineReconciler{
				Client:          fc,
				Scheme:          scheme,
				Clientset:       clientset,
				MetricsRecorder: metrics.NoOpEngineRecorder{},
			}
			s := r.newPodMetricScraper(context.Background(), engine)
			gotTyp := fmt.Sprintf("%T", s)
			if gotTyp != tt.wantTyp {
				t.Errorf("scraper type: want %q got %q", tt.wantTyp, gotTyp)
			}
		})
	}
}

func TestUnknownModeScraperFailsClosed(t *testing.T) {
	s := &unknownModeScraper{mode: "Bogus"}
	pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "p", Namespace: "ns"}}
	_, err := s.Scrape(context.Background(), pod)
	if err == nil || !strings.Contains(err.Error(), "unknown MetricScrapeMode") {
		t.Fatalf("expected unknown-mode error, got %v", err)
	}
}

// TestUnknownModeScraperCarriesReason asserts the error includes both
// the mode token (so a CRD typo is visible) and the reason.
func TestUnknownModeScraperCarriesReason(t *testing.T) {
	s := &unknownModeScraper{mode: "ApiserverProxy", reason: "clientset not initialized"}
	pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "p", Namespace: "ns"}}
	_, err := s.Scrape(context.Background(), pod)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if !strings.Contains(err.Error(), "ApiserverProxy") || !strings.Contains(err.Error(), "clientset") {
		t.Errorf("error should name both the mode and the reason, got %v", err)
	}
}

// TestNewPodMetricScraper_NilClientsetGuard regression-tests the
// typed-nil-in-interface gotcha: ApiserverProxy + nil Clientset must
// produce a fail-closed scraper whose Scrape errors cleanly rather
// than panicking on CoreV1().
func TestNewPodMetricScraper_NilClientsetGuard(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = clientgoscheme.AddToScheme(scheme)
	_ = computev1alpha1.AddToScheme(scheme)

	const ns = "ns"
	const instName = "instance"

	engine := &computev1alpha1.FireboltEngine{
		ObjectMeta: metav1.ObjectMeta{Name: "eng", Namespace: ns},
		Spec:       computev1alpha1.FireboltEngineSpec{InstanceRef: instName},
	}
	inst := &computev1alpha1.FireboltInstance{
		ObjectMeta: metav1.ObjectMeta{Name: instName, Namespace: ns},
		Spec:       computev1alpha1.FireboltInstanceSpec{MetricScrapeMode: computev1alpha1.MetricScrapeModeApiserverProxy},
	}
	fc := fake.NewClientBuilder().WithScheme(scheme).WithObjects(engine, inst).Build()

	r := &FireboltEngineReconciler{
		Client:          fc,
		Scheme:          scheme,
		MetricsRecorder: metrics.NoOpEngineRecorder{},
		// Clientset intentionally left nil.
	}
	s := r.newPodMetricScraper(context.Background(), engine)
	if _, ok := s.(*unknownModeScraper); !ok {
		t.Fatalf("want *unknownModeScraper for nil Clientset, got %T", s)
	}
	pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "p", Namespace: ns}}
	if _, err := s.Scrape(context.Background(), pod); err == nil {
		t.Fatal("expected error from fail-closed scraper, got nil")
	}
}

// TestIsPodDrained_FakeScraper pins the drained boundary: running +
// suspended == 0 -> drained, anything else -> not drained.
func TestIsPodDrained_FakeScraper(t *testing.T) {
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: "engine-0", Namespace: "ns"},
		Status:     corev1.PodStatus{Phase: corev1.PodRunning, PodIP: "10.0.0.1"},
	}

	tests := []struct {
		name        string
		body        string
		wantDrained bool
		wantErr     bool
	}{
		{
			name:        "both zero -> drained",
			body:        "firebolt_running_queries 0\nfirebolt_suspended_queries 0\n",
			wantDrained: true,
		},
		{
			name:        "running non-zero -> not drained",
			body:        "firebolt_running_queries 2\nfirebolt_suspended_queries 0\n",
			wantDrained: false,
		},
		{
			name:        "suspended non-zero -> not drained",
			body:        "firebolt_running_queries 0\nfirebolt_suspended_queries 3\n",
			wantDrained: false,
		},
		{
			name:    "missing gauge -> error",
			body:    "firebolt_running_queries 0\n",
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			scraper := &fakeScraper{resp: []byte(tt.body)}
			drained, err := isPodDrained(context.Background(), scraper, pod, false)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err: want=%v got=%v", tt.wantErr, err)
			}
			if !tt.wantErr && drained != tt.wantDrained {
				t.Errorf("drained: want=%v got=%v", tt.wantDrained, drained)
			}
		})
	}
}

// TestIsPodDrained_Maintenance pins the maintenance half of the drain
// check: firebolt_safe_to_stop must read 1 (or be absent) until the
// maintenance wait is over, while running queries block regardless of it.
func TestIsPodDrained_Maintenance(t *testing.T) {
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: "engine-0", Namespace: "ns"},
		Status:     corev1.PodStatus{Phase: corev1.PodRunning, PodIP: "10.0.0.1"},
	}
	const idle = "firebolt_running_queries 0\nfirebolt_suspended_queries 0\n"
	const busy = "firebolt_running_queries 1\nfirebolt_suspended_queries 0\n"

	tests := []struct {
		name        string
		body        string
		waitOver    bool
		wantDrained bool
		wantErr     bool
	}{
		{name: "metric absent -> drained", body: idle, wantDrained: true},
		{name: "safe to stop -> drained", body: idle + "firebolt_safe_to_stop 1\n", wantDrained: true},
		{name: "maintenance within timeout -> not drained", body: idle + "firebolt_safe_to_stop 0\n", wantDrained: false},
		{name: "maintenance past timeout -> drained", body: idle + "firebolt_safe_to_stop 0\n", waitOver: true, wantDrained: true},
		{name: "queries past timeout -> not drained", body: busy + "firebolt_safe_to_stop 0\n", waitOver: true, wantDrained: false},
		{name: "queries with safe to stop -> not drained", body: busy + "firebolt_safe_to_stop 1\n", wantDrained: false},
		{name: "out of range -> error", body: idle + "firebolt_safe_to_stop 2\n", wantErr: true},
		{name: "unparsable -> error", body: idle + "firebolt_safe_to_stop yes\n", wantErr: true},
		{name: "labeled only -> error", body: idle + "firebolt_safe_to_stop{node=\"0\"} 1\n", wantErr: true},
		{name: "invalid past timeout -> error", body: idle + "firebolt_safe_to_stop NaN\n", waitOver: true, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			scraper := &fakeScraper{resp: []byte(tt.body)}
			drained, err := isPodDrained(context.Background(), scraper, pod, tt.waitOver)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err: want=%v got=%v", tt.wantErr, err)
			}
			if !tt.wantErr && drained != tt.wantDrained {
				t.Errorf("drained: want=%v got=%v", tt.wantDrained, drained)
			}
		})
	}
}

func TestDrainMaintenanceWaitOver(t *testing.T) {
	start := metav1.NewTime(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
	tests := []struct {
		name  string
		since *metav1.Time
		now   time.Time
		want  bool
	}{
		{name: "no recorded start", since: nil, now: start.Add(time.Hour), want: false},
		{name: "just started", since: &start, now: start.Time, want: false},
		{name: "before the timeout", since: &start, now: start.Add(DrainMaintenanceTimeout - time.Second), want: false},
		{name: "at the timeout", since: &start, now: start.Add(DrainMaintenanceTimeout), want: true},
		{name: "past the timeout", since: &start, now: start.Add(DrainMaintenanceTimeout + time.Minute), want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := drainMaintenanceWaitOver(tt.since, tt.now); got != tt.want {
				t.Errorf("drainMaintenanceWaitOver = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestScrapePodAutoStopActivity_IdleDuration(t *testing.T) {
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: "engine-0", Namespace: "ns"},
		Status:     corev1.PodStatus{Phase: corev1.PodRunning, PodIP: "10.0.0.1"},
	}

	tests := []struct {
		name    string
		body    string
		want    time.Duration
		wantErr bool
	}{
		{
			name: "fractional idle duration",
			body: "firebolt_auto_stop_idle_seconds 12.75\n",
			want: 12750 * time.Millisecond,
		},
		{
			name: "active",
			body: "firebolt_auto_stop_idle_seconds 0\n",
			want: 0,
		},
		{name: "missing", body: "unrelated 1\n", wantErr: true},
		{name: "negative", body: "firebolt_auto_stop_idle_seconds -1\n", wantErr: true},
		{name: "not a number", body: "firebolt_auto_stop_idle_seconds NaN\n", wantErr: true},
		{name: "infinite", body: "firebolt_auto_stop_idle_seconds +Inf\n", wantErr: true},
		{name: "duration overflow", body: "firebolt_auto_stop_idle_seconds 1e20\n", wantErr: true},
		{
			name:    "rounded duration boundary",
			body:    "firebolt_auto_stop_idle_seconds 9223372036.854776\n",
			wantErr: true,
		},
		{
			name: "largest representable sample below boundary",
			body: "firebolt_auto_stop_idle_seconds 9223372036.854774\n",
			want: time.Duration(9223372036854774784),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := scrapePodAutoStopActivity(
				context.Background(), &fakeScraper{resp: []byte(tt.body)}, pod)
			if (err != nil) != tt.wantErr {
				t.Fatalf("error: want=%v got=%v", tt.wantErr, err)
			}
			if tt.wantErr {
				return
			}
			if got.Idle != tt.want {
				t.Errorf("idle duration: want %v got %v", tt.want, got.Idle)
			}
		})
	}
}

func TestScrapePodAutoStopActivity_SafeToStop(t *testing.T) {
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: "engine-0", Namespace: "ns"},
		Status:     corev1.PodStatus{Phase: corev1.PodRunning, PodIP: "10.0.0.1"},
	}
	const idle = "firebolt_auto_stop_idle_seconds 3600\n"

	tests := []struct {
		name     string
		body     string
		wantSafe bool
		wantErr  bool
	}{
		{name: "safe", body: idle + "firebolt_safe_to_stop 1\n", wantSafe: true},
		{name: "not safe", body: idle + "firebolt_safe_to_stop 0\n", wantSafe: false},
		{name: "not safe before the idle metric", body: "firebolt_safe_to_stop 0\n" + idle, wantSafe: false},
		// An engine image without the metric is stopped on idle duration alone.
		{name: "metric absent", body: idle, wantSafe: true},
		{name: "not a boolean", body: idle + "firebolt_safe_to_stop 2\n", wantErr: true},
		{name: "fraction", body: idle + "firebolt_safe_to_stop 0.5\n", wantErr: true},
		{name: "negative", body: idle + "firebolt_safe_to_stop -1\n", wantErr: true},
		{name: "not a number", body: idle + "firebolt_safe_to_stop NaN\n", wantErr: true},
		{name: "unparsable", body: idle + "firebolt_safe_to_stop yes\n", wantErr: true},
		// Only an absent metric falls back to idle duration. A form this
		// parser does not read must not be mistaken for absence.
		{name: "labeled", body: idle + "firebolt_safe_to_stop{pod=\"a\"} 0\n", wantErr: true},
		{name: "empty label set", body: idle + "firebolt_safe_to_stop{} 0\n", wantErr: true},
		{name: "tab separated", body: idle + "firebolt_safe_to_stop\t0\n", wantSafe: false},
		{name: "leading blank", body: idle + " firebolt_safe_to_stop 0\n", wantSafe: false},
		// Stop readiness never stands in for a missing idle duration.
		{name: "idle metric absent", body: "firebolt_safe_to_stop 1\n", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := scrapePodAutoStopActivity(
				context.Background(), &fakeScraper{resp: []byte(tt.body)}, pod)
			if (err != nil) != tt.wantErr {
				t.Fatalf("error: want=%v got=%v", tt.wantErr, err)
			}
			if tt.wantErr {
				return
			}
			if got.SafeToStop != tt.wantSafe {
				t.Errorf("safe to stop: want %v got %v", tt.wantSafe, got.SafeToStop)
			}
			if got.Idle != time.Hour {
				t.Errorf("idle duration: want %v got %v", time.Hour, got.Idle)
			}
		})
	}
}

func TestAutoStopActivityWithPod(t *testing.T) {
	combined := autoStopActivity{Idle: time.Duration(math.MaxInt64), SafeToStop: true}
	for _, pod := range []autoStopActivity{
		{Idle: 40 * time.Minute, SafeToStop: true},
		{Idle: 35 * time.Minute, SafeToStop: false},
		{Idle: 50 * time.Minute, SafeToStop: true},
	} {
		combined = combined.withPod(pod)
	}
	if combined.Idle != 35*time.Minute {
		t.Errorf("idle duration: want the shortest, got %v", combined.Idle)
	}
	if combined.SafeToStop {
		t.Error("one pod that is not safe to stop must block the generation")
	}

	allSafe := autoStopActivity{Idle: time.Duration(math.MaxInt64), SafeToStop: true}.
		withPod(autoStopActivity{Idle: time.Minute, SafeToStop: true})
	if !allSafe.SafeToStop {
		t.Error("a generation whose pods are all safe to stop must be safe to stop")
	}
}

func TestParsePrometheusSample(t *testing.T) {
	tests := []struct {
		name      string
		body      string
		want      float64
		wantFound bool
		wantValid bool
	}{
		{name: "present", body: "# TYPE m gauge\nm 1\n", want: 1, wantFound: true, wantValid: true},
		{name: "with timestamp", body: "m 0 1700000000000\n", want: 0, wantFound: true, wantValid: true},
		{name: "absent", body: "other 1\n"},
		{name: "longer name is another metric", body: "m_total 1\n"},
		{name: "tab separated", body: "m\t1\n", want: 1, wantFound: true, wantValid: true},
		{name: "leading blanks", body: "  m 1\n", want: 1, wantFound: true, wantValid: true},
		{name: "tab before the timestamp", body: "m 1\t1700000000000\n", want: 1, wantFound: true, wantValid: true},
		{name: "labeled only is present but unreadable", body: "m{pod=\"a\"} 1\n", wantFound: true},
		{name: "empty label set is present but unreadable", body: "m{} 1\n", wantFound: true},
		{
			name: "unlabeled sample after a labeled one", body: "m{pod=\"a\"} 0\nm 1\n",
			want: 1, wantFound: true, wantValid: true,
		},
		{name: "no value", body: "m\n", wantFound: true},
		{name: "unparsable", body: "m yes\n", wantFound: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, found, valid := parsePrometheusSample([]byte(tt.body), "m")
			if found != tt.wantFound || valid != tt.wantValid {
				t.Fatalf("found/valid: want %v/%v got %v/%v", tt.wantFound, tt.wantValid, found, valid)
			}
			if valid && got != tt.want {
				t.Errorf("value: want %v got %v", tt.want, got)
			}
		})
	}
}

func TestMinimumIdleDuration(t *testing.T) {
	shortest := time.Duration(math.MaxInt64)
	for _, sample := range []time.Duration{30 * time.Second, 12 * time.Second, 20 * time.Second, 0} {
		shortest = minimumIdleDuration(shortest, sample)
	}
	if shortest != 0 {
		t.Fatalf("shortest idle duration: want 0 got %v", shortest)
	}
}
