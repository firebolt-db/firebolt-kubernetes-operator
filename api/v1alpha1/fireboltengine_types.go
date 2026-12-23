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

package v1alpha1

import (
	"time"

	corev1 "k8s.io/api/core/v1"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// EngineStorageSpec configures the per-pod data volume mounted into the
// engine container at the operator's data path (see the DataMountPath
// constant for the current value). Exactly one of PersistentVolumeClaim,
// EmptyDir, or HostPath should be set; if all three are nil the operator
// backs the mount with an emptyDir. Engine data at this mount is
// regenerable cache (authoritative state lives in the metadata service
// and the managed-table S3 bucket), so an ephemeral pod-local volume is
// the safe default and avoids a hard dependency on a dynamic-provisioner
// StorageClass. Opt into a per-pod PVC by setting persistentVolumeClaim
// (with or without explicit fields). The CEL rule below makes the
// three-way mutual exclusion an admission-time error rather than a
// silent "first non-nil wins" race.
// +kubebuilder:validation:XValidation:rule="(has(self.persistentVolumeClaim) ? 1 : 0) + (has(self.emptyDir) ? 1 : 0) + (has(self.hostPath) ? 1 : 0) <= 1",message="storage.persistentVolumeClaim, storage.emptyDir, and storage.hostPath are mutually exclusive"
type EngineStorageSpec struct {
	// PersistentVolumeClaim opts the engine into a per-pod
	// PersistentVolumeClaim synthesized by the StatefulSet controller
	// from a VolumeClaimTemplate. Set the field (even to an empty
	// struct) to enable the PVC backend; the kubebuilder defaults
	// (1Gi, ReadWriteOnce, cluster-default StorageClass) on
	// EnginePersistentVolumeClaimSpec fill in any omitted inner field.
	// When this field is nil the engine falls back to the default
	// emptyDir backend (see the EngineStorageSpec doc above).
	// +optional
	PersistentVolumeClaim *EnginePersistentVolumeClaimSpec `json:"persistentVolumeClaim,omitempty"`

	// EmptyDir backs the engine's data mount with a pod-scoped emptyDir
	// Volume. The mount holds regenerable cache only; authoritative
	// data lives in the metadata service and the managed-table S3
	// bucket (see EngineStorageSpec for the full picture), so volume
	// contents being lost on pod restart is normal engine behavior
	// rather than a durability regression.
	// +optional
	EmptyDir *EngineEmptyDirSpec `json:"emptyDir,omitempty"`

	// HostPath backs the engine's data mount with a directory on the
	// node filesystem. Pods are implicitly node-pinned (the directory only
	// exists where it was created); the path must pre-exist on every
	// node the engine pod could be scheduled onto, with permissions
	// readable by the engine web UID. Use to expose instance-store NVMe on
	// the node.
	// +optional
	HostPath *EngineHostPathSpec `json:"hostPath,omitempty"`
}

// EnginePersistentVolumeClaimSpec configures the per-pod PersistentVolumeClaim
// the StatefulSet controller synthesizes from the VolumeClaimTemplate. Each
// field is optional; omit the whole struct to accept the operator's defaults.
type EnginePersistentVolumeClaimSpec struct {
	// Size is the requested capacity for each engine pod's PVC. Defaults to 1Gi.
	// +kubebuilder:default="1Gi"
	// +optional
	Size resource.Quantity `json:"size,omitempty"`

	// AccessModes for the PVC. Defaults to [ReadWriteOnce], which matches the
	// per-pod ownership model used by the StatefulSet VolumeClaimTemplate.
	// +kubebuilder:default={ReadWriteOnce}
	// +optional
	AccessModes []corev1.PersistentVolumeAccessMode `json:"accessModes,omitempty"`

	// StorageClassName selects the StorageClass for the PVC. Leave nil to use
	// the cluster default. An empty string disables dynamic provisioning.
	// +optional
	StorageClassName *string `json:"storageClassName,omitempty"`
}

// EngineEmptyDirSpec configures an emptyDir-backed engine data volume.
type EngineEmptyDirSpec struct {
	// Medium is the storage medium backing the emptyDir. Leave empty
	// for the default node disk; set to "Memory" for a tmpfs-backed
	// volume sized against the pod's memory limit.
	// +kubebuilder:validation:Enum="";Memory
	// +optional
	Medium corev1.StorageMedium `json:"medium,omitempty"`

	// SizeLimit caps the volume's growth. Optional; nil means
	// unbounded (subject to node disk pressure or pod memory limits
	// for Memory medium).
	// +optional
	SizeLimit *resource.Quantity `json:"sizeLimit,omitempty"`
}

// EngineHostPathSpec configures a hostPath-backed engine data volume.
type EngineHostPathSpec struct {
	// Path is the absolute filesystem path on the host node.
	// +kubebuilder:validation:Pattern=`^/.*`
	Path string `json:"path"`

	// Type enforces a check on Path before mounting (Directory,
	// DirectoryOrCreate, …). See
	// https://kubernetes.io/docs/concepts/storage/volumes/#hostpath
	// for the full enum. Leave nil to skip the check (kubelet default).
	// +optional
	Type *corev1.HostPathType `json:"type,omitempty"`
}

// MaxEngineReplicas bounds spec.replicas and autoStop.activeReplicas. The
// CRD markers repeat it as a literal because markers cannot reference Go
// constants; the controller refuses to render above it for objects stored
// before the CRD bound existed (FB-4770).
const MaxEngineReplicas = 256

// MinAutoStopPollInterval and MinDrainCheckInterval are the shortest intervals
// at which the operator re-checks one engine. The CRD rejects shorter values
// and the controller raises a stored one to the minimum, so a single engine
// cannot requeue itself in a tight loop on a controller that every watched
// namespace shares.
const (
	MinAutoStopPollInterval = time.Second
	MinDrainCheckInterval   = time.Second
)

// AutoStopSpec configures automatic stop and wake-up for a FireboltEngine.
//
// When Enabled is true the operator owns spec.replicas and drives it between
// two fixed levels: ActiveReplicas while the engine is active and IdleReplicas
// (0 by default, which fully stops the engine) once it has been idle for
// IdleTimeout. This is an activity-gated toggle, not proportional autoscaling:
// the engine runs at exactly IdleReplicas or ActiveReplicas, never a value in
// between, and query volume never changes the count. User edits to
// spec.replicas while auto-stop is enabled are converged on the next reconcile.
//
// The engine scales up to ActiveReplicas when a Schedule window is open or a
// wake-up is requested, and scales down to IdleReplicas after IdleTimeout with
// no eligible query activity. Each engine pod reports its current idle
// duration; the shortest duration across the active generation controls
// scale-down. A missing or invalid idle duration prevents scale-down. Each
// pod also reports whether it is safe to stop; a pod that is not, for
// example during maintenance, keeps an idle engine at its current replicas.
// +kubebuilder:validation:XValidation:rule="self.activeReplicas >= (has(self.idleReplicas) ? self.idleReplicas : 0)",message="activeReplicas must be >= idleReplicas"
type AutoStopSpec struct {
	// Enabled turns auto-stop on for this engine. Defaults to false.
	// Enabling it uses the Engine's existing idle history, so an already-idle
	// Engine can scale down on the first successful check without a fresh timeout.
	// +kubebuilder:default=false
	Enabled bool `json:"enabled"`

	// ActiveReplicas is the replica count the engine runs at while active
	// (during a Schedule window or following a wake-up). Required when Enabled
	// is true.
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:validation:Maximum=256
	ActiveReplicas int32 `json:"activeReplicas"`

	// IdleReplicas is the replica count the engine scales down to once
	// IdleTimeout elapses with no query activity. 0 fully stops the engine.
	// Defaults to 0.
	// +kubebuilder:default=0
	// +kubebuilder:validation:Minimum=0
	// +optional
	IdleReplicas *int32 `json:"idleReplicas,omitempty"`

	// IdleTimeout is how long the engine must report no eligible query activity
	// before it scales down to IdleReplicas. Defaults to 30 minutes.
	// +kubebuilder:default="30m"
	// +optional
	IdleTimeout *metav1.Duration `json:"idleTimeout,omitempty"`

	// PollInterval is the maximum interval between activity-metric scrapes. The
	// operator schedules an additional check near the idle deadline when it is
	// sooner, with a one-second minimum delay. Defaults to 1 minute. Must be at
	// least 1 second; the operator treats a shorter stored value as 1 second.
	// +kubebuilder:default="1m"
	// +kubebuilder:validation:XValidation:rule="duration(self) >= duration('1s')",message="pollInterval must be at least 1s"
	// +optional
	PollInterval *metav1.Duration `json:"pollInterval,omitempty"`

	// Schedule is an optional list of UTC time windows during which the engine
	// is held at ActiveReplicas regardless of observed activity. Useful for
	// "always-on during business hours" policies.
	// +optional
	Schedule []ScheduleWindow `json:"schedule,omitempty"`
}

// ScheduleWindow is a recurring UTC time window during which the engine is
// pinned at ActiveReplicas. End may be less than Start to express a window
// that crosses midnight (e.g. 22:00-02:00).
type ScheduleWindow struct {
	// Start is the window opening time in UTC, formatted "HH:MM".
	// +kubebuilder:validation:Pattern=`^([01]\d|2[0-3]):[0-5]\d$`
	Start string `json:"start"`

	// End is the window closing time in UTC, formatted "HH:MM". An End equal
	// to Start is treated as an empty window.
	// +kubebuilder:validation:Pattern=`^([01]\d|2[0-3]):[0-5]\d$`
	End string `json:"end"`

	// Days lists the UTC weekdays the window applies to. Empty means every
	// day. The window is anchored to the day on which Start falls; if End
	// crosses midnight the trailing portion still belongs to the listed day.
	// +optional
	Days []ScheduleDay `json:"days,omitempty"`
}

// ScheduleDay is a UTC weekday code used in ScheduleWindow.Days.
// +kubebuilder:validation:Enum=Mon;Tue;Wed;Thu;Fri;Sat;Sun
type ScheduleDay string

// RolloutStrategy defines how transitions between generations are handled.
// +kubebuilder:validation:Enum=graceful;recreate
type RolloutStrategy string

// RolloutGraceful and RolloutRecreate define the supported rollout strategies.
const (
	RolloutGraceful RolloutStrategy = "graceful"
	RolloutRecreate RolloutStrategy = "recreate"
)

// EnginePhase represents the current phase of the engine transition.
type EnginePhase string

// PhaseStable through PhaseStopped enumerate the lifecycle phases
// of a FireboltEngine during a blue-green rollout.
//
// PhaseStopped is a terminal phase reached when spec.replicas is 0.
// It is structurally identical to PhaseStable: the active generation
// exists (as an empty StatefulSet + headless Service + ConfigMap) and
// any spec drift triggers a new blue-green generation. The distinct
// name exists so kubectl get and GitOps tooling can tell a running
// engine apart from an intentionally parked one.
const (
	PhaseStable    EnginePhase = "stable"
	PhaseCreating  EnginePhase = "creating"
	PhaseSwitching EnginePhase = "switching"
	PhaseDraining  EnginePhase = "draining"
	PhaseCleaning  EnginePhase = "cleaning"
	PhaseStopped   EnginePhase = "stopped"
)

// Condition types for FireboltEngine.
const (
	// ConditionReady is the top-level roll-up condition: True only when
	// the engine is serving traffic on its active generation with all
	// replicas ready, the backing FireboltInstance is healthy, and no
	// transition is in progress. GitOps / ArgoCD-style tooling should
	// key off this condition rather than Phase to decide whether a
	// deployment has converged.
	//
	// Reasons for False:
	//   - Initializing      : status has not been populated yet
	//   - InstanceNotReady  : ConditionInstanceReady is False
	//   - Rolling           : phase is Creating / Switching / Draining / Cleaning
	//   - PhaseFailed       : phase is Failed (terminal; human-gated recovery)
	//   - PodsNotReady      : phase is Stable but active-generation pods
	//                         have not yet reported Ready
	//   - Stopped           : phase is Stopped (spec.replicas is 0);
	//                         the engine is intentionally parked and
	//                         cannot serve traffic until replicas > 0
	//   - ExternalFinalizer : reconcileDelete observed one or more
	//                         non-operator finalizers on owned children
	//                         (StatefulSet / Service / ConfigMap).
	//                         The engine CR is still garbage-collected;
	//                         the condition message and matching
	//                         ExternalFinalizerOnOwnedResource Event
	//                         name the resources and finalizers so the
	//                         operator can identify which external
	//                         controller is holding cleanup back.
	ConditionReady = "Ready"

	// ConditionInstanceReady indicates whether the referenced FireboltInstance
	// has a populated metadata endpoint and instance ID.
	ConditionInstanceReady = "InstanceReady"
)

// FireboltEngineSpec defines the desired state of a Firebolt engine.
//
// The CEL rule freezes spec.metadataEndpointOverride once it has been set
// (or unset) at creation time. The field selects the cross-cluster metadata
// topology the engine's nodes bake into their on-disk configuration; letting
// users mutate it later would silently force a full blue-green rollout (it
// participates in stsMatchesSpec via AnnotationMetadataOverride) and would
// break the instanceInfo-drift invariant computeStable relies on to allow
// in-place recovery of a deleted ConfigMap (rebuild-at-same-gen produces
// byte-identical content only when all ConfigMap inputs are frozen).
// The wording mirrors the set-once pattern on FireboltInstanceSpec.ID,
// adapted for an optional pointer field via has(): absent-on-create may
// still transition to set, but any set value may not subsequently be
// changed or cleared.
// +kubebuilder:validation:XValidation:rule="!has(oldSelf.metadataEndpointOverride) || (has(self.metadataEndpointOverride) && self.metadataEndpointOverride == oldSelf.metadataEndpointOverride)",message="spec.metadataEndpointOverride is immutable once set"
type FireboltEngineSpec struct {
	// InstanceRef is the name of the FireboltInstance in the same namespace
	// that this engine depends on. The engine reconciler will not proceed
	// until the referenced instance has a populated metadata endpoint and
	// instance ID. This field is immutable after creation.
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="instanceRef is immutable"
	InstanceRef string `json:"instanceRef"`

	// EngineClassRef is the name of a class whose pod template is merged
	// underneath this engine's pod template when the StatefulSet is built.
	// The operator resolves the name namespaced-first: FireboltEngineClass
	// in this engine's namespace if present, otherwise
	// ClusterFireboltEngineClass of the same name. Engine spec fields
	// take precedence over class fields; operator defaults sit beneath
	// both. A namespaced object of the same name is an explicit override
	// of the cluster class.
	//
	// Mutable: changing the reference (or editing the resolved class's
	// spec) triggers a new blue-green generation, just like any other
	// pod-template-affecting spec change. The change participates in
	// stsMatchesSpec via an annotation hash so drift is detected
	// deterministically.
	//
	// The validating webhook rejects Create and Update when neither the
	// namespaced nor the cluster object exists, so users see the typo
	// immediately instead of via engine status. Apply ordering matters:
	// GitOps tooling must apply the class before any engine that
	// references it (Argo sync-waves / Flux dependsOn).
	// +kubebuilder:validation:MinLength=1
	// +optional
	EngineClassRef *string `json:"engineClassRef,omitempty"`

	// RequirePreset, when true, keeps the engine from becoming Ready
	// until the namespace has a Ready FireboltEnginePreset object
	// (named "firebolt"; the CRD pins the name so a namespace holds at
	// most one). The default (false / unset) keeps existing engines
	// working in namespaces that have no Preset object. A present but
	// unready Preset object always fails closed, even when this field
	// is unset.
	//
	// The default is applied by the controller, not the CRD, so an unset
	// value stays empty at admission.
	// +optional
	RequirePreset *bool `json:"requirePreset,omitempty"`

	// Replicas is the number of engine nodes. Set to 0 to stop the
	// engine: the operator tears down the active generation (honoring
	// spec.rollout for drain behavior) and leaves the CR in the
	// Stopped phase. Setting replicas back to a non-zero value resumes
	// the engine via a new blue-green generation.
	// +kubebuilder:validation:Minimum=0
	// +kubebuilder:validation:Maximum=256
	Replicas int32 `json:"replicas"`

	// Template is the pod template the operator merges with its
	// own-rendered engine container, data volume, projected ConfigMap,
	// probes, and pod-level securityContext to produce the engine
	// StatefulSet's pod spec. Most users set only
	// template.spec.containers[name=="engine"].image and
	// .resources, plus scheduling fields (nodeSelector / tolerations /
	// affinity / topologySpreadConstraints / priorityClassName /
	// podSecurityContext) and any sidecars / init containers / extra
	// volumes they need.
	//
	// When a FireboltEnginePreset object and/or spec.engineClassRef
	// are present, the operator merges
	// engine > Preset > class > operator default — engine wins on
	// conflict (whole-struct ownership for pointer fields; list-type
	// fields like tolerations / initContainers / sidecars / volumes
	// concatenate lower-layer first).
	//
	// The validating webhook rejects user input on paths the operator
	// owns end-to-end — see FireboltEngineClassPodTemplateRules in
	// operatorauthority.go for the authoritative allowlist. Notably,
	// terminationGracePeriodSeconds is rejected: TGPS is operator-stamped
	// from an internal default (60s), matching the same rejection on the
	// class template.
	//
	// Changes to this field trigger a new blue-green generation.
	// +optional
	Template *corev1.PodTemplateSpec `json:"template,omitempty"`

	// UISidecar enables a built-in UI sidecar (an operator-owned nginx
	// container named "engine-web" serving the Firebolt Engine Web UI, pointed at
	// this engine on localhost) in every pod of this engine. It exposes
	// container port 9100 ("web-ui"); the per-engine headless Service resolves
	// to pod IPs, so the UI is reachable at <pod-ip>:9100 without listing an
	// extra Service port. The "engine-web" container name is reserved: a
	// user-supplied container or init container with that name is rejected.
	//
	// Resolution is engine-if-set → FireboltEngineClass-if-set → operator
	// default (false). The default is applied by the controller, not the CRD,
	// so an unset value here falls through to the referenced class instead of
	// being materialized to false at admission.
	//
	// Toggling this changes the pod template and therefore triggers a new
	// blue-green generation.
	// +optional
	UISidecar *bool `json:"uiSidecar,omitempty"`

	// DrainCheckEnabled controls whether the operator checks the query-count
	// metrics on old-generation pods during graceful rollouts. When false, the
	// operator skips directly to cleaning after switching traffic, without
	// verifying that in-flight queries have completed.
	//
	// Resolution is engine-if-set → FireboltEngineClass-if-set → operator
	// default (true). The default is applied by the controller, not the CRD,
	// so an unset value here falls through to the referenced class instead of
	// being materialized to true at admission.
	// +optional
	DrainCheckEnabled *bool `json:"drainCheckEnabled,omitempty"`

	// DrainCheckInterval controls how often to check if old pods have finished serving queries.
	// Only used when drainCheckEnabled is true. Must be at least 1 second; the
	// operator treats a shorter stored value as 1 second.
	// +kubebuilder:validation:XValidation:rule="duration(self) >= duration('1s')",message="drainCheckInterval must be at least 1s"
	// +optional
	DrainCheckInterval *metav1.Duration `json:"drainCheckInterval,omitempty"`

	// Rollout strategy for transitions: "graceful" waits for drain, "recreate"
	// deletes immediately. Resolution is engine-if-set →
	// FireboltEngineClass-if-set → operator default (graceful). The default is
	// applied by the controller, not the CRD, so an unset value here falls
	// through to the referenced class instead of being materialized to
	// graceful at admission.
	// +optional
	Rollout RolloutStrategy `json:"rollout,omitempty"`

	// MetadataEndpointOverride overrides the metadata endpoint for this engine.
	// If nil, the engine uses Instance.status.metadataEndpoint (with intra-cluster
	// topology-aware routing). Set this for cross-cluster scenarios where the engine
	// connects to a metadata service in a different cluster via private link.
	//
	// Immutable once set: see the struct-level CEL rule on FireboltEngineSpec.
	// +optional
	MetadataEndpointOverride *string `json:"metadataEndpointOverride,omitempty"`

	// Storage configures the per-pod data volume mounted into each engine
	// container. See EngineStorageSpec for the backend choice (emptyDir is
	// the default; persistentVolumeClaim or hostPath are opt-ins). Changes
	// to any field — including switching backends — force a new blue-green
	// generation, because the StatefulSet's VolumeClaimTemplates are
	// immutable and a backend swap necessarily reshapes the pod-template
	// data Volume.
	//
	// Not a Kubernetes pod-template concern: the operator owns the data
	// volume name and the StatefulSet's VolumeClaimTemplates, so this stays
	// on the spec wrapper rather than under spec.template.spec.volumes.
	// +kubebuilder:default={}
	// +optional
	Storage EngineStorageSpec `json:"storage,omitempty"`

	// CustomEngineConfig is a free-form object deep-merged into the rendered
	// engine config.yaml at the root. The rendered document follows the
	// structured schema consumed by `firebolt server` (top-level sections:
	// `auth`, `engine`, `instance`, `logging`, `schema_version`); keys
	// placed in customEngineConfig at the same paths are merged into the
	// corresponding sections, overriding the operator's defaults (e.g.
	// `logging.format`, `logging.level`, `auth.*`). Any additional sections
	// understood by the engine binary may be set at the root.
	//
	// The operator retains authority over identity, routing, and topology
	// paths. The following are silently stripped from user input before the
	// merge and cannot be overridden via this field:
	//
	//   - schema_version
	//   - instance.id
	//   - instance.type
	//   - instance.multi_engine.metadata_endpoint
	//   - engine.id
	//   - engine.nodes
	//   - engine.termination_grace_period
	//
	// Changes to this field trigger a new blue-green generation, since the
	// rendered config.yaml content changes.
	// +kubebuilder:pruning:PreserveUnknownFields
	// +kubebuilder:validation:Schemaless
	// +kubebuilder:validation:Type=object
	// +optional
	CustomEngineConfig *apiextensionsv1.JSON `json:"customEngineConfig,omitempty"`

	// AutoStop configures automatic stop and wake-up for this engine. When
	// omitted or with Enabled=false, spec.replicas is governed entirely by the
	// user. When enabled, the operator owns spec.replicas and drives it between
	// IdleReplicas and ActiveReplicas based on idleness, wake-up requests, and
	// Schedule windows. It is an activity-gated toggle, not proportional
	// autoscaling.
	// +optional
	AutoStop *AutoStopSpec `json:"autoStop,omitempty"`
}

// FireboltEngineStatus defines the observed state of a Firebolt engine.
type FireboltEngineStatus struct {
	// ObservedGeneration is the metadata.generation that was last fully reconciled to stable.
	// +optional
	ObservedGeneration int64 `json:"observedGeneration,omitempty"`

	// CurrentGeneration is the latest generation number created.
	CurrentGeneration int `json:"currentGeneration"`

	// ActiveGeneration is the generation currently serving traffic.
	ActiveGeneration int `json:"activeGeneration"`

	// DrainingGeneration is the generation being drained, if any.
	// +optional
	DrainingGeneration *int `json:"drainingGeneration,omitempty"`

	// DrainingSince is when DrainingGeneration started draining.
	// +optional
	DrainingSince *metav1.Time `json:"drainingSince,omitempty"`

	// Phase is the current lifecycle phase of the engine.
	// +optional
	Phase EnginePhase `json:"phase,omitempty"`

	// LastReconciled is the timestamp of the last reconciliation.
	// +optional
	LastReconciled *metav1.Time `json:"lastReconciled,omitempty"`

	// LastActivityTime is derived from the Engine's auto-stop idle-duration
	// metric. The engine scales down once now() - LastActivityTime reaches
	// spec.autoStop.idleTimeout. Cleared when auto-stop is disabled.
	// +optional
	LastActivityTime *metav1.Time `json:"lastActivityTime,omitempty"`

	// LastWakeDemandTime is the accepted gateway demand timestamp. Re-observing
	// the same timestamp cannot renew protection. Cleared when auto-stop is disabled.
	// +optional
	LastWakeDemandTime *metav1.Time `json:"lastWakeDemandTime,omitempty"`

	// WakeProtectionUntil is LastWakeDemandTime plus six times the effective
	// idle timeout at acceptance, rounded up to whole seconds. Persisted
	// with the demand before scaling;
	// subsequent policy changes do not alter this deadline. Cleared when
	// auto-stop is disabled.
	// +optional
	WakeProtectionUntil *metav1.Time `json:"wakeProtectionUntil,omitempty"`

	// LastScaledAt is the timestamp of the most recent auto-stop-driven
	// mutation of spec.replicas. Distinguishes auto-stop scale events from
	// user edits in audit trails.
	// +optional
	LastScaledAt *metav1.Time `json:"lastScaledAt,omitempty"`

	// AutoStopReason is a short token describing the most recent auto-stop
	// decision: "Idle", "ScheduleActive", "ActivityObserved", "ScrapeFailed",
	// "Disabled", "Stopped", "Initializing", "WakeRequested", "NotSafeToStop".
	// +optional
	AutoStopReason string `json:"autoStopReason,omitempty"`

	// ObservedAuthHash is the auth content-hash (see the internal
	// authHash function) that this engine's current, stable generation
	// was last confirmed to match — copied from the running
	// StatefulSet's own drift-detection annotation once a reconcile finds
	// no drift. Empty when auth is disabled or no generation has
	// stabilized yet.
	//
	// This exists so the instance controller can tell, for its own
	// signing-key rotation state machine, whether every engine in an
	// Instance has actually rolled onto a given signing-keys set —
	// without the instance controller needing to read engine
	// StatefulSets directly or recompute engine-side rendering rules
	// itself. It is intentionally the same hash already used to decide
	// whether an engine needs a new generation (see stsMatchesSpec /
	// annotationsMatchSpec), just surfaced here as this engine's own
	// observed value of it.
	// +optional
	ObservedAuthHash string `json:"observedAuthHash,omitempty"`

	// ObservedEngineTLSHash is the engine-TLS content-hash (see the internal
	// tlsHash function) that this engine's current, stable generation was last
	// confirmed to match — copied from the running StatefulSet's own
	// drift-detection annotation once a reconcile finds no drift. Empty when
	// engine TLS is disabled or no generation has stabilized yet.
	//
	// The instance controller reads this across the engine fleet to decide
	// when the gateway may switch its upstream protocol: it re-encrypts to
	// engines only once every engine has rolled onto a TLS-serving generation
	// (this hash non-empty and matching), and keeps re-encrypting until every
	// engine has drained back to plaintext (this hash empty everywhere). Same
	// hash used to decide whether an engine needs a new generation (see
	// stsMatchesSpec / annotationsMatchSpec), surfaced here as this engine's
	// own observed value.
	// +optional
	ObservedEngineTLSHash string `json:"observedEngineTLSHash,omitempty"`

	// ObservedEngineServingCertFP is the fingerprint of the serving-certificate
	// tls.crt the current stable generation was last confirmed on, recorded once
	// a reconcile finds the generation stable. ObservedEngineServingCertGen
	// records which generation that fingerprint belongs to. computeStable treats a
	// changed fingerprint as an in-place re-issuance — and rolls a fresh
	// generation so running pods stop serving the stale leaf — ONLY when the
	// recorded generation equals the current one. Every new generation issues its
	// own certificate (a fresh key), so its fingerprint legitimately differs from
	// the prior generation's; without the generation guard, an ordinary
	// spec-driven roll would look like a re-issuance and roll forever. A
	// coordinated re-issuance roll cuts over through the #4 trust-bundle gate.
	// Empty/zero when engine TLS is disabled or no generation has stabilized yet;
	// first observation (empty fingerprint) records without rolling. tls.crt is a
	// public certificate.
	// +optional
	ObservedEngineServingCertFP string `json:"observedEngineServingCertFP,omitempty"`

	// ObservedEngineServingCertGen is the generation ObservedEngineServingCertFP
	// was observed at — see that field. Zero when unset.
	// +optional
	ObservedEngineServingCertGen int `json:"observedEngineServingCertGen,omitempty"`

	// ReadyReplicas is how many pods of activeGeneration are running and
	// passing their readiness probe. It is observed, not desired: it counts
	// what serves traffic right now, so it trails spec.replicas while a
	// generation comes up and reads 0 for a stopped engine or one whose first
	// generation has not cut over yet.
	//
	// During a blue-green rollout it stays with the generation that is still
	// serving and steps to the new one at cutover, so a roll does not show up
	// here as capacity briefly dropping away. Pods of a generation that is
	// coming up or draining are not counted.
	// Deliberately serialized even at zero, unlike most optional status
	// fields: zero is a real observation here (stopped, or nothing serving
	// yet) and must stay distinguishable from the field being absent, which
	// means an operator too old to report it at all. With omitempty a client
	// reading the field cannot tell those apart. currentGeneration and
	// activeGeneration serialize zero for the same reason.
	// +optional
	ReadyReplicas int `json:"readyReplicas"`

	// AppliedPresetName is the FireboltEnginePreset object last
	// applied to the serving generation (status.activeGeneration).
	// Empty when that generation was rendered without a Preset, or
	// when no generation is serving yet.
	// +optional
	AppliedPresetName string `json:"appliedPresetName,omitempty"`

	// AppliedPresetHash is the content hash of the Preset spec
	// stamped on the serving StatefulSet
	// (firebolt.io/engine-preset-hash). It trails a live Preset
	// edit until the generation that carries the new hash is
	// promoted. Empty when AppliedPresetName is empty.
	// +optional
	AppliedPresetHash string `json:"appliedPresetHash,omitempty"`

	// Conditions represent the latest available observations of the engine's state.
	// +optional
	Conditions []metav1.Condition `json:"conditions,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:resource:shortName=fireng
// +kubebuilder:printcolumn:name="Replicas",type=integer,JSONPath=`.spec.replicas`
// +kubebuilder:printcolumn:name="Phase",type=string,JSONPath=`.status.phase`
// +kubebuilder:printcolumn:name="Ready",type=string,JSONPath=`.status.conditions[?(@.type=="Ready")].status`
// +kubebuilder:printcolumn:name="Generation",type=integer,JSONPath=`.status.activeGeneration`
// +kubebuilder:printcolumn:name="Age",type=date,JSONPath=`.metadata.creationTimestamp`

// FireboltEngine is the Schema for the fireboltengines API.
type FireboltEngine struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   FireboltEngineSpec   `json:"spec,omitempty"`
	Status FireboltEngineStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true

// FireboltEngineList contains a list of FireboltEngine.
type FireboltEngineList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []FireboltEngine `json:"items"`
}
