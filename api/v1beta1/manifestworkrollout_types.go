/*
Copyright 2025.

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

package v1beta1

import (
	"strconv"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	runtime "k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/util/intstr"
)

// EDIT THIS FILE!  THIS IS SCAFFOLDING FOR YOU TO OWN!
// NOTE: json tags are required.  Any new fields you add must have json tags for the fields to be serialized.

// ManifestWorkRolloutSpec defines the desired state of ManifestWorkRollout
type ManifestWorkRolloutSpec struct {
	// Paused to store manual pause intent
	// +optional
	Paused bool `json:"paused,omitempty"`

	// List of clusters participating in rollout
	// +required
	Clusters []GwCluster `json:"clusters"`

	// RevisionHistoryLimit defines how many revisions to keep
	// +optional
	RevisionHistoryLimit *int32 `json:"revisionHistoryLimit,omitempty"`

	// RollbackWindow defines the number of revisions that can be rolled back to
	// +optional
	RollbackWindow *RollbackWindow `json:"rollbackWindow,omitempty"`

	// Strategy defines the rollout strategy including clusters and pause steps
	// +required
	Strategy RolloutStrategy `json:"strategy"`

	// chartYaml stores the complete Chart.yaml content as raw YAML/JSON
	// +required
	// +kubebuilder:pruning:PreserveUnknownFields
	ChartYaml runtime.RawExtension `json:"chartYaml"`

	// HelmValues defines Helm values and cluster-specific overrides
	// +required
	HelmValues HelmValues `json:"helmValues"`

	// ReleaseConfig defines Helm release name and namespace configuration
	// Used when rendering manifests from ChartYaml
	// +optional
	ReleaseConfig *ReleaseConfig `json:"releaseConfig,omitempty"`

	// ConfigMapChecksum is a hash of the multi-cluster-config ConfigMap data.
	// This field is computed by the ArgoCD CMP plugin and included in the Rollout spec
	// to trigger reconciliation when the ConfigMap content changes (e.g., ignoreField updates).
	// Changes to this value will cause a new RevisionSet to be created.
	// +optional
	ConfigMapChecksum string `json:"configMapChecksum,omitempty"`
}

// RollbackWindow defines rollback configuration
type RollbackWindow struct {
	// Revisions defines how many revisions can be rolled back to
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:default=3
	Revisions int32 `json:"revisions,omitempty"`
}

// RolloutStrategy defines the rollout strategy
type RolloutStrategy struct {
	// MaxSurge defines the maximum number of clusters that can be updated simultaneously
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:default=1
	MaxSurge int32 `json:"maxSurge,omitempty"`

	// Steps defines the rollout steps including clusters and pauses
	// +required
	Steps []RolloutStep `json:"steps"`
}

// RolloutStep defines a single step in the rollout process
type RolloutStep struct {
	// setClusterCount defines the target cluster for this step
	// +optional
	SetClusterCount *int32 `json:"setClusterCount,omitempty"`

	// Pause defines a pause step with duration
	// +optional
	Pause *PauseStep `json:"pause,omitempty"`
}

type GwCluster struct {
	Name string        `json:"name"`
	Type GwClusterType `json:"type"`
}

// PauseStep defines a pause in the rollout
type PauseStep struct {
	// Duration defines how long to pause (e.g., "2d", "1h", "30m")
	// +optional
	Duration *intstr.IntOrString `json:"duration,omitempty"`
}

// DurationSeconds converts the pause duration to seconds.
// Returns 0 if Duration is nil.
// Returns -1 if Duration is a string that cannot be parsed as either an integer or a valid time.Duration.
// Callers MUST check for -1 and treat it as an error condition.
// Valid formats: integer seconds ("30"), Go duration strings ("30s", "5m", "1h").
func (p PauseStep) DurationSeconds() int32 {
	if p.Duration != nil {
		if p.Duration.Type == intstr.String {
			s, err := strconv.ParseInt(p.Duration.StrVal, 10, 32)
			if err != nil {
				d, err := time.ParseDuration(p.Duration.StrVal)
				if err != nil {
					return -1
				}
				return int32(d.Seconds())
			}
			// special case where no unit was specified
			return int32(s)
		}
		return p.Duration.IntVal
	}
	return 0
}

// HelmValues defines Helm values and cluster overrides
// Values are organized by chart name (matching the name from Chart.yaml)
type HelmValues struct {
	// CommonValues defines base Helm values for each chart
	// Key: chart name (matching the name from Chart.yaml)
	// Value: YAML values for that chart
	// +required
	// +kubebuilder:validation:Type=object
	// +kubebuilder:pruning:PreserveUnknownFields
	CommonValues map[string]runtime.RawExtension `json:"commonValues"`

	// ClusterOverrides defines cluster-specific value overrides per chart
	// First level key: cluster name
	// Second level key: chart name (matching the name from Chart.yaml)
	// Value: YAML values override for that chart in that cluster
	// +optional
	// +kubebuilder:validation:Type=object
	// +kubebuilder:pruning:PreserveUnknownFields
	ClusterOverrides map[string]map[string]runtime.RawExtension `json:"clusterOverrides,omitempty"`
}

// ReleaseConfig defines Helm release configuration
type ReleaseConfig struct {
	// ReleaseName defines the Helm release name
	// If not specified, defaults to the chart name from Chart.yaml
	// +optional
	ReleaseName string `json:"releaseName,omitempty"`

	// ReleaseNamespace defines the namespace for the Helm release
	// If not specified, defaults to "default"
	// +optional
	ReleaseNamespace string `json:"releaseNamespace,omitempty"`
}

// ChartConfig defines Helm chart configuration
type ChartConfig struct {
	// URL defines the URL of the Helm chart repository
	// +required
	URL string `json:"url"`

	// Name defines the name of the Helm chart
	// +required
	Name string `json:"name"`

	// Version defines the version of the Helm chart
	// +required
	Version string `json:"version"`

	// ReleaseName defines the Helm release name
	// +optional
	ReleaseName string `json:"releaseName,omitempty"`

	// ReleaseNamespace defines the namespace for the Helm release
	// +optional
	ReleaseNamespace string `json:"releaseNamespace,omitempty"`
}

// RolloutCondition describes the state of a rollout at a certain point.
type RolloutCondition struct {
	// Type of deployment condition.
	Type RolloutConditionType `json:"type"`
	// Phase of the condition, one of True, False, Unknown.
	Status metav1.ConditionStatus `json:"status"`
	// The last time this condition was updated.
	LastUpdateTime metav1.Time `json:"lastUpdateTime"`
	// Last time the condition transitioned from one status to another.
	LastTransitionTime metav1.Time `json:"lastTransitionTime"`
	// The reason for the condition's last transition.
	Reason string `json:"reason"`
	// A human readable message indicating details about the transition.
	Message string `json:"message"`
}

// ManifestWorkRolloutStatus defines the observed state of ManifestWorkRollout.
type ManifestWorkRolloutStatus struct {

	// conditions represent the current state of the ManifestWorkRollout resource.
	// Each condition has a unique type and reflects the status of a specific aspect of the resource.
	//
	// Standard condition types include:
	// - "Available": the resource is fully functional
	// - "Progressing": the resource is being created or updated
	// - "Degraded": the resource failed to reach or maintain its desired state
	//
	// The status of each condition is one of True, False, or Unknown.
	// +listType=map
	// +listMapKey=type
	// +optional
	Conditions []RolloutCondition `json:"conditions,omitempty"`

	// PauseConditions is a list of reasons why rollout became automatically paused (e.g.
	// PauseStep, InconclusiveAnalysis). The items in this list are populated
	// by the controller but are cleared by the user (e.g. resume action) when they
	// wish to unpause. If pause conditions is empty, but controllerPause is true, it indicates
	// the user manually unpaused the Rollout
	PauseConditions []PauseCondition `json:"pauseConditions,omitempty"`

	// CurrentHelmValuesHash represents the hash of the current manifest configuration
	// Used to detect manifest updates
	// +optional
	CurrentHelmValuesHash string `json:"currentHelmValuesHash,omitempty"`

	// CurrentStepHash represents the hash of the current step configuration
	// Used to detect step configuration updates
	// +optional
	CurrentStepHash string `json:"currentStepHash,omitempty"`

	// CurrentStepIndex represents the current step index in the rollout process
	// +optional
	CurrentStepIndex *int32 `json:"currentStepIndex,omitempty"`

	// Count of hash collisions for the Rollout. The Rollout controller uses this
	// field as a collision avoidance mechanism when it needs to create the name for the
	// newest ReplicaSet.
	// +optional
	CollisionCount *int32 `json:"collisionCount,omitempty" protobuf:"varint,12,opt,name=collisionCount"`

	// Phase represents the current phase of the rollout
	// +kubebuilder:validation:Enum=Healthy;Progressing;Paused;Failed;Completed
	// +optional
	Phase RolloutPhase `json:"phase,omitempty"`

	// StableRevisionSet represents the stable revision set hash
	// +optional
	StableRevisionSet string `json:"stableRevisionSet,omitempty"`

	// Message provides additional information about the current status
	// +optional
	Message string `json:"message,omitempty"`

	// LastUpdateTime represents when the status was last updated
	// +optional
	LastUpdateTime *metav1.Time `json:"lastUpdateTime,omitempty"`

	// PromoteFull indicates if the rollout should perform a full promotion, skipping pauses.
	PromoteFull bool `json:"promoteFull,omitempty"`

	// ControllerPause indicates if the rollout is paused by the controller
	ControllerPause bool `json:"controllerPause,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:resource:scope=Cluster

// ManifestWorkRollout is the Schema for the manifestworkrollouts API
type ManifestWorkRollout struct {
	metav1.TypeMeta `json:",inline"`

	// metadata is a standard object metadata
	// +optional
	metav1.ObjectMeta `json:"metadata,omitempty,omitzero"`

	// spec defines the desired state of ManifestWorkRollout
	// +required
	Spec ManifestWorkRolloutSpec `json:"spec"`

	// status defines the observed state of ManifestWorkRollout
	// +optional
	Status ManifestWorkRolloutStatus `json:"status,omitempty,omitzero"`
}

// PauseCondition the reason for a pause and when it started
type PauseCondition struct {
	Reason    PauseReason `json:"reason"`
	StartTime metav1.Time `json:"startTime"`
}

// +kubebuilder:object:root=true

// ManifestWorkRolloutList contains a list of ManifestWorkRollout
type ManifestWorkRolloutList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []ManifestWorkRollout `json:"items"`
}

func init() {
	SchemeBuilder.Register(&ManifestWorkRollout{}, &ManifestWorkRolloutList{})
}
