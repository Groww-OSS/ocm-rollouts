package utils

import (
	"context"
	"fmt"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	workv1 "open-cluster-management.io/api/work/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// ManifestWorkBuilder helps build ManifestWork resources for OCM
type ManifestWorkBuilder struct {
	name        string
	namespace   string
	clusterName string
	manifests   []workv1.Manifest
	labels      map[string]string
}

// NewManifestWorkBuilder creates a new ManifestWork builder
func NewManifestWorkBuilder(name, namespace, clusterName string) *ManifestWorkBuilder {
	return &ManifestWorkBuilder{
		name:        name,
		namespace:   namespace,
		clusterName: clusterName,
		manifests:   []workv1.Manifest{},
		labels:      make(map[string]string),
	}
}

// WithLabel adds a label to the ManifestWork
func (b *ManifestWorkBuilder) WithLabel(key, value string) *ManifestWorkBuilder {
	b.labels[key] = value
	return b
}

// WithManifest adds a manifest to the ManifestWork
func (b *ManifestWorkBuilder) WithManifest(obj runtime.Object) *ManifestWorkBuilder {
	manifest := workv1.Manifest{}
	manifest.Object = obj
	b.manifests = append(b.manifests, manifest)
	return b
}

// WithRawManifest adds a raw manifest from unstructured data
func (b *ManifestWorkBuilder) WithRawManifest(raw runtime.RawExtension) *ManifestWorkBuilder {
	manifest := workv1.Manifest{
		RawExtension: raw,
	}
	b.manifests = append(b.manifests, manifest)
	return b
}

// Build creates the ManifestWork resource
func (b *ManifestWorkBuilder) Build() *workv1.ManifestWork {
	// ManifestWork should be created in the cluster namespace (usually cluster name)
	manifestWork := &workv1.ManifestWork{
		ObjectMeta: metav1.ObjectMeta{
			Name:      b.name,
			Namespace: b.clusterName, // OCM convention: ManifestWork goes in cluster namespace
			Labels:    b.labels,
		},
		Spec: workv1.ManifestWorkSpec{
			Workload: workv1.ManifestsTemplate{
				Manifests: b.manifests,
			},
		},
	}

	// Add default labels
	if manifestWork.Labels == nil {
		manifestWork.Labels = make(map[string]string)
	}
	manifestWork.Labels["app.kubernetes.io/managed-by"] = "ocm-rollouts"
	manifestWork.Labels["rollouts.open-cluster-management.io/cluster"] = b.clusterName

	return manifestWork
}

// ManifestWorkManager provides utilities for managing ManifestWork resources
type ManifestWorkManager struct {
	client client.Client
}

// NewManifestWorkManager creates a new ManifestWork manager
func NewManifestWorkManager(kubeClient client.Client) *ManifestWorkManager {
	return &ManifestWorkManager{
		client: kubeClient,
	}
}

// CreateManifestWork creates a ManifestWork resource
func (m *ManifestWorkManager) CreateManifestWork(ctx context.Context, manifestWork *workv1.ManifestWork) error {
	return m.client.Create(ctx, manifestWork)
}

// UpdateManifestWork updates a ManifestWork resource
func (m *ManifestWorkManager) UpdateManifestWork(ctx context.Context, manifestWork *workv1.ManifestWork) error {
	return m.client.Update(ctx, manifestWork)
}

// GetManifestWork retrieves a ManifestWork resource
func (m *ManifestWorkManager) GetManifestWork(ctx context.Context, name, namespace string) (*workv1.ManifestWork, error) {
	manifestWork := &workv1.ManifestWork{}
	err := m.client.Get(ctx, client.ObjectKey{
		Name:      name,
		Namespace: namespace,
	}, manifestWork)
	return manifestWork, err
}

// ListManifestWorksForCluster lists all ManifestWork resources for a specific cluster
func (m *ManifestWorkManager) ListManifestWorksForCluster(ctx context.Context, clusterName string) (*workv1.ManifestWorkList, error) {
	manifestWorkList := &workv1.ManifestWorkList{}
	err := m.client.List(ctx, manifestWorkList, &client.ListOptions{
		Namespace: clusterName,
	})
	return manifestWorkList, err
}

// GetManifestWorkStatus returns the status of a ManifestWork
func (m *ManifestWorkManager) GetManifestWorkStatus(ctx context.Context, name, namespace string) (*workv1.ManifestWorkStatus, error) {
	manifestWork, err := m.GetManifestWork(ctx, name, namespace)
	if err != nil {
		return nil, err
	}
	return &manifestWork.Status, nil
}

// IsManifestWorkApplied checks if a ManifestWork has been successfully applied
func (m *ManifestWorkManager) IsManifestWorkApplied(ctx context.Context, name, namespace string) (bool, error) {
	status, err := m.GetManifestWorkStatus(ctx, name, namespace)
	if err != nil {
		return false, err
	}

	// Check if all manifests are applied successfully
	for _, condition := range status.Conditions {
		if condition.Type == workv1.WorkApplied && condition.Status == metav1.ConditionTrue {
			return true, nil
		}
	}
	return false, nil
}

// WaitForManifestWorkApplied waits for a ManifestWork to be applied (this is a simple example)
func (m *ManifestWorkManager) WaitForManifestWorkApplied(ctx context.Context, name, namespace string) error {
	// In a real implementation, you would use a controller-runtime client with watches
	// or implement proper polling with backoff
	applied, err := m.IsManifestWorkApplied(ctx, name, namespace)
	if err != nil {
		return err
	}
	if !applied {
		return fmt.Errorf("ManifestWork %s/%s is not yet applied", namespace, name)
	}
	return nil
}
