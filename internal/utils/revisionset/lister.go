package revisionset

import (
	"context"
	"fmt"

	cellv1beta1 "github.com/Groww-OSS/ocm-rollouts/api/v1beta1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// RevisionSetLister helps list RevisionSets
type RevisionSetLister struct {
	client client.Client
}

// NewRevisionSetLister creates a new RevisionSetLister
func NewRevisionSetLister(client client.Client) *RevisionSetLister {
	return &RevisionSetLister{
		client: client,
	}
}

// List returns all RevisionSets in the given namespace
func (l *RevisionSetLister) List(ctx context.Context, namespace string) ([]*cellv1beta1.ManifestWorkRevisionSet, error) {
	revisionSetList := &cellv1beta1.ManifestWorkRevisionSetList{}
	err := l.client.List(ctx, revisionSetList, &client.ListOptions{
		Namespace: namespace,
	})
	if err != nil {
		return nil, err
	}

	result := make([]*cellv1beta1.ManifestWorkRevisionSet, len(revisionSetList.Items))
	for i := range revisionSetList.Items {
		result[i] = &revisionSetList.Items[i]
	}
	return result, nil
}

// ListByLabels returns RevisionSets matching the given label selector
func (l *RevisionSetLister) ListByLabels(ctx context.Context, namespace string, selector labels.Selector) ([]*cellv1beta1.ManifestWorkRevisionSet, error) {
	revisionSetList := &cellv1beta1.ManifestWorkRevisionSetList{}
	err := l.client.List(ctx, revisionSetList, &client.ListOptions{
		Namespace:     namespace,
		LabelSelector: selector,
	})
	if err != nil {
		return nil, err
	}

	result := make([]*cellv1beta1.ManifestWorkRevisionSet, len(revisionSetList.Items))
	for i := range revisionSetList.Items {
		result[i] = &revisionSetList.Items[i]
	}
	return result, nil
}

// Get returns a specific RevisionSet by name
func (l *RevisionSetLister) Get(ctx context.Context, namespace, name string) (*cellv1beta1.ManifestWorkRevisionSet, error) {
	revisionSet := &cellv1beta1.ManifestWorkRevisionSet{}
	err := l.client.Get(ctx, client.ObjectKey{
		Namespace: namespace,
		Name:      name,
	}, revisionSet)
	if err != nil {
		return nil, err
	}
	return revisionSet, nil
}

// GetRevisionSetsForRollout returns all RevisionSets owned by the given Rollout
func (l *RevisionSetLister) GetRevisionSetsForRollout(ctx context.Context, rollout *cellv1beta1.ManifestWorkRollout) ([]*cellv1beta1.ManifestWorkRevisionSet, error) {
	// List all RevisionSets in the same namespace
	allRS, err := l.List(ctx, rollout.Namespace)
	if err != nil {
		return nil, err
	}

	// Filter RevisionSets owned by this Rollout
	var ownedRS []*cellv1beta1.ManifestWorkRevisionSet
	for _, rs := range allRS {
		if metav1.IsControlledBy(rs, rollout) {
			ownedRS = append(ownedRS, rs)
		}
	}

	return ownedRS, nil
}

// GetRevisionSetByHash returns a RevisionSet with the given helm values hash
func (l *RevisionSetLister) GetRevisionSetByHash(ctx context.Context, namespace string, hash string) (*cellv1beta1.ManifestWorkRevisionSet, error) {
	selector := labels.SelectorFromSet(labels.Set{
		cellv1beta1.DefaultRolloutUniqueLabelKey: hash,
	})

	revisionSets, err := l.ListByLabels(ctx, namespace, selector)
	if err != nil {
		return nil, err
	}

	if len(revisionSets) == 0 {
		return nil, apierrors.NewNotFound(
			schema.GroupResource{
				Group:    cellv1beta1.GroupVersion.Group,
				Resource: "manifestworkrevisionsets",
			},
			hash,
		)
	}

	if len(revisionSets) > 1 {
		return nil, apierrors.NewConflict(
			schema.GroupResource{
				Group:    cellv1beta1.GroupVersion.Group,
				Resource: "manifestworkrevisionsets",
			},
			hash,
			fmt.Errorf("multiple RevisionSets found with hash %s", hash),
		)
	}

	return revisionSets[0], nil
}

// FilterActiveRevisionSets returns RevisionSets that are not marked for deletion
func FilterActiveRevisionSets(revisionSets []*cellv1beta1.ManifestWorkRevisionSet) []*cellv1beta1.ManifestWorkRevisionSet {
	var active []*cellv1beta1.ManifestWorkRevisionSet
	for _, rs := range revisionSets {
		if rs.DeletionTimestamp == nil {
			active = append(active, rs)
		}
	}
	return active
}
