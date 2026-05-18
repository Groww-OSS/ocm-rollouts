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
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	runtime "k8s.io/apimachinery/pkg/runtime"
)

// RevisionSetState represents the state of a RevisionSet in the rollout progression
// +kubebuilder:validation:Enum=Beta;Prod
type RevisionSetState string

const (
	// RevisionSetStateBeta indicates the RevisionSet is in beta testing phase
	RevisionSetStateBeta RevisionSetState = "Beta"
	// RevisionSetStateProd indicates the RevisionSet has been promoted to production
	RevisionSetStateProd RevisionSetState = "Prod"
)

// ManifestWorkRevisionSetSpec defines the desired state of ManifestWorkRevisionSet
type ManifestWorkRevisionSetSpec struct {
	// state represents the current state of this RevisionSet in the rollout progression
	// Can be Beta (initial testing) or Prod (promoted to production)
	// +kubebuilder:validation:Enum=Beta;Prod
	// +required
	State RevisionSetState `json:"state"`

	// targetClusters is the list of clusters where this RevisionSet should be deployed
	// This can be empty when all clusters have been migrated to another RevisionSet
	// +optional
	TargetClusters []GwCluster `json:"targetClusters"`

	// chartYaml stores the complete Chart.yaml content as raw YAML/JSON
	// +required
	// +kubebuilder:pruning:PreserveUnknownFields
	ChartYaml runtime.RawExtension `json:"chartYaml"`

	// helmValues contains Helm values and cluster-specific overrides for this RevisionSet
	// +required
	HelmValues HelmValues `json:"helmValues"`

	// ReleaseConfig defines Helm release name and namespace configuration
	// Used when rendering manifests from ChartYaml
	// +optional
	ReleaseConfig *ReleaseConfig `json:"releaseConfig,omitempty"`

	// ConfigMapChecksum is a hash of the multi-cluster-config ConfigMap data.
	// This is copied from the parent Rollout spec and used to detect changes
	// to the ConfigMap content (e.g., ignoreField updates).
	// +optional
	ConfigMapChecksum string `json:"configMapChecksum,omitempty"`
}

// ManifestWorkRevisionSetStatus defines the observed state of ManifestWorkRevisionSet.
type ManifestWorkRevisionSetStatus struct {
	// appliedClusters is the list of cluster names where this RevisionSet has been successfully applied
	// +optional
	AppliedClusters []string `json:"appliedClusters,omitempty"`

	// observedGeneration represents the .metadata.generation that the status was set based upon
	// +optional
	ObservedGeneration int64 `json:"observedGeneration,omitempty"`

	// conditions represent the current state of the ManifestWorkRevisionSet resource.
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
	Conditions []metav1.Condition `json:"conditions,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:resource:scope=Cluster

// ManifestWorkRevisionSet is the Schema for the manifestworkrevisionsets API
type ManifestWorkRevisionSet struct {
	metav1.TypeMeta `json:",inline"`

	// metadata is a standard object metadata
	// +optional
	metav1.ObjectMeta `json:"metadata,omitempty,omitzero"`

	// spec defines the desired state of ManifestWorkRevisionSet
	// +required
	Spec ManifestWorkRevisionSetSpec `json:"spec"`

	// status defines the observed state of ManifestWorkRevisionSet
	// +optional
	Status ManifestWorkRevisionSetStatus `json:"status,omitempty,omitzero"`
}

// +kubebuilder:object:root=true

// ManifestWorkRevisionSetList contains a list of ManifestWorkRevisionSet
type ManifestWorkRevisionSetList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []ManifestWorkRevisionSet `json:"items"`
}

func init() {
	SchemeBuilder.Register(&ManifestWorkRevisionSet{}, &ManifestWorkRevisionSetList{})
}
