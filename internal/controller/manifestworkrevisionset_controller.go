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

package controller

import (
	"context"
	"fmt"
	"strings"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/apiutil"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	logf "sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/yaml"

	cellv1beta1 "github.com/Groww-OSS/ocm-rollouts/api/v1beta1"
	helmutils "github.com/Groww-OSS/ocm-rollouts/internal/utils/helm"
	mwutil "github.com/Groww-OSS/ocm-rollouts/internal/utils/ocm/manifestwork"
	synclabels "github.com/Groww-OSS/ocm-rollouts/internal/utils/synclabels"
	workv1 "open-cluster-management.io/api/work/v1"
)

// ManifestWorkRevisionSetReconciler reconciles a ManifestWorkRevisionSet object
type ManifestWorkRevisionSetReconciler struct {
	client.Client
	Scheme *runtime.Scheme
}

// +kubebuilder:rbac:groups=rollouts.open-cluster-management.io,resources=manifestworkrevisionsets,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=rollouts.open-cluster-management.io,resources=manifestworkrevisionsets/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=rollouts.open-cluster-management.io,resources=manifestworkrevisionsets/finalizers,verbs=update
// +kubebuilder:rbac:groups=work.open-cluster-management.io,resources=manifestworks,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups="",resources=configmaps,verbs=get;list;watch

// Reconcile is part of the main kubernetes reconciliation loop.
// The RevisionSet controller's main job is to:
// 1. Update status.observedGeneration to track reconciliation
// 2. Potentially create/update ManifestWork objects in the future
func (r *ManifestWorkRevisionSetReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	log := logf.FromContext(ctx)

	// Fetch the RevisionSet
	revisionSet := &cellv1beta1.ManifestWorkRevisionSet{}
	if err := r.Get(ctx, req.NamespacedName, revisionSet); err != nil {
		if client.IgnoreNotFound(err) == nil {
			// RevisionSet was deleted, nothing to do
			log.Info("RevisionSet not found, likely deleted", "revisionSet", req.NamespacedName)
			return ctrl.Result{}, nil
		}
		log.Error(err, "Failed to get RevisionSet", "revisionSet", req.NamespacedName)
		return ctrl.Result{}, err
	}

	log.Info("Processing RevisionSet",
		"generation", revisionSet.Generation,
		"observedGeneration", revisionSet.Status.ObservedGeneration,
		"targetClusters", len(revisionSet.Spec.TargetClusters),
		"state", revisionSet.Spec.State)

	// Process each target cluster
	for _, cluster := range revisionSet.Spec.TargetClusters {
		if err := r.reconcileManifestWork(ctx, revisionSet, cluster); err != nil {
			log.Error(err, "Failed to reconcile ManifestWork", "cluster", cluster.Name)
			return ctrl.Result{}, err
		}
	}

	// Update status and labels with applied clusters
	if err := r.updateStatusAndLabels(ctx, revisionSet); err != nil {
		log.Error(err, "Failed to update RevisionSet status and labels")
		return ctrl.Result{}, err
	}

	log.Info("Reconciliation completed", "appliedClusters", len(revisionSet.Status.AppliedClusters))
	return ctrl.Result{}, nil
}

// reconcileManifestWork creates or updates a ManifestWork for a specific cluster
func (r *ManifestWorkRevisionSetReconciler) reconcileManifestWork(
	ctx context.Context,
	revisionSet *cellv1beta1.ManifestWorkRevisionSet,
	cluster cellv1beta1.GwCluster,
) error {
	log := logf.FromContext(ctx)

	// Generate manifests using Helm
	log.Info("Generating manifests for cluster",
		"revisionSet", revisionSet.Name,
		"cluster", cluster.Name)

	renderer, err := helmutils.NewHelmRenderer()
	if err != nil {
		return fmt.Errorf("failed to create helm renderer: %w", err)
	}
	defer renderer.Cleanup()

	result, err := renderer.RenderManifests(ctx, revisionSet, cluster.Name)
	if err != nil {
		return fmt.Errorf("failed to generate manifests for cluster %s: %w", cluster.Name, err)
	}
	manifests := result.Manifests

	log.Info("Generated manifests",
		"cluster", cluster.Name,
		"manifestCount", len(manifests))

	// Get the Rollout name from RevisionSet's owner reference (needed for ConfigMap lookup)
	rolloutName := ""
	for _, ownerRef := range revisionSet.GetOwnerReferences() {
		if ownerRef.Controller != nil && *ownerRef.Controller {
			rolloutName = ownerRef.Name
			break
		}
	}
	if rolloutName == "" {
		return fmt.Errorf("RevisionSet %s does not have a controller owner reference", revisionSet.Name)
	}

	// Resolve ignoreField configuration from ConfigMap and/or ArgoCD App
	ignoreInputs, err := r.resolveIgnoreField(ctx, rolloutName)
	if err != nil {
		log.Error(err, "Failed to resolve ignoreField, continuing without ignore config")
		// Don't fail the reconciliation, just continue without ignore config
		ignoreInputs = nil
	}

	// Resolve syncLabels and apply to manifests BEFORE converting to ManifestWork manifests
	// This is critical because ConvertUnstructuredToManifestWorks serializes the objects
	syncLabelKeys, err := r.resolveSyncLabels(ctx, rolloutName)
	if err != nil {
		log.Error(err, "Failed to resolve syncLabels, continuing with default sync labels")
		// Fall back to default sync labels
		syncLabelKeys = synclabels.GetDefaultConfig().Labels
	}
	// Extract the labels from RevisionSet to apply to manifests
	syncedLabels := synclabels.ExtractLabels(revisionSet.Labels, syncLabelKeys)
	if len(syncedLabels) > 0 {
		log.Info("Applying sync labels to manifests",
			"labelCount", len(syncedLabels),
			"labels", syncedLabels)
		mwutil.ApplySyncLabelsToManifests(manifests, syncedLabels)
	}

	// Convert unstructured objects to ManifestWork manifests using utility
	// IMPORTANT: This must happen AFTER applying sync labels because this serializes the objects
	workManifests, err := mwutil.ConvertUnstructuredToManifestWorks(manifests)
	if err != nil {
		return fmt.Errorf("failed to convert manifests: %w", err)
	}

	fieldManager := "work-agent-" + cluster.Name
	// Create ManifestConfigs with ServerSideApply strategy and IgnoreFields
	var manifestConfigs []workv1.ManifestConfigOption
	if len(ignoreInputs) > 0 {
		manifestConfigs = mwutil.CreateManifestConfigsWithSSAAndIgnore(manifests, fieldManager, ignoreInputs)
		log.Info("Applied ignoreField to ManifestConfigs",
			"ignoreCount", len(ignoreInputs),
			"manifestCount", len(manifests))
	} else {
		manifestConfigs = mwutil.CreateManifestConfigsWithSSA(manifests, fieldManager)
	}

	// Create or update ManifestWork with rollout name + -mw suffix
	manifestWorkName := fmt.Sprintf("%s-mw", rolloutName)
	manifestWork := &workv1.ManifestWork{
		ObjectMeta: metav1.ObjectMeta{
			Name:      manifestWorkName,
			Namespace: cluster.Name, // ManifestWork lives in cluster namespace
		},
	}

	log.Info("Creating or updating ManifestWork",
		"name", manifestWorkName,
		"namespace", cluster.Name,
		"rollout", rolloutName)

	_, err = controllerutil.CreateOrUpdate(ctx, r.Client, manifestWork, func() error {
		// Set owner references: RevisionSet as controller, Rollout as additional owner
		if err := SetManifestWorkOwnership(revisionSet, manifestWork, r.Scheme); err != nil {
			return fmt.Errorf("failed to set owner references: %w", err)
		}

		// Set manifests and configs
		manifestWork.Spec.Workload.Manifests = workManifests
		manifestWork.Spec.ManifestConfigs = manifestConfigs

		// Set delete option to orphan resources on spoke clusters when ManifestWork is deleted
		orphanPolicy := workv1.DeletePropagationPolicyTypeOrphan
		manifestWork.Spec.DeleteOption = &workv1.DeleteOption{
			PropagationPolicy: orphanPolicy,
		}

		// Add labels
		if manifestWork.Labels == nil {
			manifestWork.Labels = make(map[string]string)
		}
		manifestWork.Labels["rollouts.open-cluster-management.io/revisionset"] = revisionSet.Name
		manifestWork.Labels["rollouts.open-cluster-management.io/cluster"] = cluster.Name
		manifestWork.Labels["rollouts.open-cluster-management.io/state"] = string(revisionSet.Spec.State)

		return nil
	})

	if err != nil {
		return fmt.Errorf("failed to create/update ManifestWork: %w", err)
	}

	log.Info("Successfully reconciled ManifestWork",
		"name", manifestWorkName,
		"cluster", cluster.Name)

	return nil
}

// SetManifestWorkOwnership sets owner references on ManifestWork:
// - RevisionSet as the controller owner (replaces old RevisionSet if updating)
// - Rollout as an additional non-controller owner (for lifecycle protection)
func SetManifestWorkOwnership(revisionSet metav1.Object, manifestWork metav1.Object, scheme *runtime.Scheme) error {
	// Get RevisionSet GVK
	rsRO, ok := revisionSet.(runtime.Object)
	if !ok {
		return fmt.Errorf("%T is not a runtime.Object", revisionSet)
	}
	rsGVK, err := apiutil.GVKForObject(rsRO, scheme)
	if err != nil {
		return fmt.Errorf("failed to get GVK for RevisionSet: %w", err)
	}

	// Get RevisionSet UID
	rsUID := revisionSet.GetUID()
	if rsUID == "" {
		return fmt.Errorf("RevisionSet %s does not have a UID", revisionSet.GetName())
	}

	// Build new RevisionSet owner reference (controller)
	controller := true
	blockOwnerDeletion := true
	newRevisionSetOwnerRef := metav1.OwnerReference{
		APIVersion:         rsGVK.GroupVersion().String(),
		Kind:               rsGVK.Kind,
		Name:               revisionSet.GetName(),
		UID:                rsUID,
		Controller:         &controller,
		BlockOwnerDeletion: &blockOwnerDeletion,
	}

	// Find the Rollout owner reference from RevisionSet
	var rolloutOwnerRef *metav1.OwnerReference
	for _, ownerRef := range revisionSet.GetOwnerReferences() {
		if ownerRef.Controller != nil && *ownerRef.Controller {
			// Found the Rollout (controller owner of RevisionSet)
			// Create a non-controller owner reference for ManifestWork
			rolloutOwnerRef = &metav1.OwnerReference{
				APIVersion:         ownerRef.APIVersion,
				Kind:               ownerRef.Kind,
				Name:               ownerRef.Name,
				UID:                ownerRef.UID,
				BlockOwnerDeletion: &blockOwnerDeletion,
				// Controller is nil/false for non-controller owner
			}
			break
		}
	}

	if rolloutOwnerRef == nil {
		return fmt.Errorf("RevisionSet %s does not have a controller owner reference (Rollout)", revisionSet.GetName())
	}

	// Check if ManifestWork already has owner references
	existingOwnerRefs := manifestWork.GetOwnerReferences()
	var finalOwnerRefs []metav1.OwnerReference

	if len(existingOwnerRefs) > 0 {
		// ManifestWork exists - update owner references
		// Keep existing Rollout owner ref if it matches, replace RevisionSet owner ref
		for _, existingRef := range existingOwnerRefs {
			// Keep Rollout owner reference (non-controller)
			if existingRef.Kind == rolloutOwnerRef.Kind && existingRef.Name == rolloutOwnerRef.Name {
				finalOwnerRefs = append(finalOwnerRefs, existingRef)
			}
			// Skip old RevisionSet owner reference (will be replaced)
		}
		// Add new RevisionSet owner reference
		finalOwnerRefs = append([]metav1.OwnerReference{newRevisionSetOwnerRef}, finalOwnerRefs...)
	} else {
		// New ManifestWork - set both owner references
		finalOwnerRefs = []metav1.OwnerReference{newRevisionSetOwnerRef, *rolloutOwnerRef}
	}

	// Set the updated owner references
	manifestWork.SetOwnerReferences(finalOwnerRefs)
	return nil
}

// updateStatusAndLabels updates the RevisionSet status and labels with applied clusters
func (r *ManifestWorkRevisionSetReconciler) updateStatusAndLabels(
	ctx context.Context,
	revisionSet *cellv1beta1.ManifestWorkRevisionSet,
) error {
	// Extract cluster names
	appliedClusters := make([]string, 0, len(revisionSet.Spec.TargetClusters))
	for _, cluster := range revisionSet.Spec.TargetClusters {
		appliedClusters = append(appliedClusters, cluster.Name)
	}

	// Update labels with applied clusters
	// Sanitize cluster names for label value: replace hyphens and commas with underscores
	if revisionSet.Labels == nil {
		revisionSet.Labels = make(map[string]string)
	}

	if len(appliedClusters) > 0 {
		// Sanitize cluster names for Kubernetes label validation
		sanitizedClusters := make([]string, len(appliedClusters))
		for i, cluster := range appliedClusters {
			// Replace hyphens with underscores to make valid label values
			sanitizedClusters[i] = strings.ReplaceAll(cluster, "-", "_")
		}
		// Join with dot separator (dots are valid in label values and more readable)
		revisionSet.Labels[cellv1beta1.AppliedClustersLabel] = strings.Join(sanitizedClusters, ".")
	} else {
		// Remove label if no clusters are applied
		delete(revisionSet.Labels, cellv1beta1.AppliedClustersLabel)
	}

	// Update the RevisionSet to persist label changes
	if err := r.Update(ctx, revisionSet); err != nil {
		return fmt.Errorf("failed to update labels: %w", err)
	}

	// Update status
	revisionSet.Status.AppliedClusters = appliedClusters
	revisionSet.Status.ObservedGeneration = revisionSet.Generation

	if err := r.Status().Update(ctx, revisionSet); err != nil {
		return fmt.Errorf("failed to update status: %w", err)
	}

	return nil
}

// ConfigMap keys for ignoreField configuration
const (
	// ConfigMapKeyIgnoreField is the key for ignoreField JSON in the ConfigMap
	ConfigMapKeyIgnoreField = "ignoreField"
	// ConfigMapSuffix is the suffix for the multi-cluster-config ConfigMap name
	ConfigMapSuffix = "-multi-cluster-config"
	// DefaultConfigMapNamespace is the default namespace for the multi-cluster-config ConfigMap
	DefaultConfigMapNamespace = "argocd"
)

// resolveIgnoreField resolves the ignoreField configuration from the multi-cluster-config ConfigMap.
// The ConfigMap is generated by the ArgoCD CMP plugin with ignoreField data parsed from
// the IGNORE_DIFFERENCES parameter in the ArgoCD Application spec.
func (r *ManifestWorkRevisionSetReconciler) resolveIgnoreField(
	ctx context.Context,
	rolloutName string,
) ([]mwutil.IgnoreFieldsInput, error) {
	log := logf.FromContext(ctx)

	// Try to find the multi-cluster-config ConfigMap
	configMapName := rolloutName + ConfigMapSuffix
	configMap := &corev1.ConfigMap{}
	err := r.Get(ctx, types.NamespacedName{
		Name:      configMapName,
		Namespace: DefaultConfigMapNamespace,
	}, configMap)

	if err != nil {
		if client.IgnoreNotFound(err) == nil {
			// ConfigMap not found - no ignore configuration, this is OK
			log.V(1).Info("No multi-cluster-config ConfigMap found, skipping ignoreField",
				"configMap", configMapName)
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get ConfigMap %s: %w", configMapName, err)
	}

	// Read ignoreField directly from ConfigMap (supports both YAML and JSON formats)
	ignoreFieldData := configMap.Data[ConfigMapKeyIgnoreField]
	if ignoreFieldData == "" {
		log.V(1).Info("No ignoreField found in ConfigMap",
			"configMap", configMapName)
		return nil, nil
	}

	// Parse ignoreField YAML (sigs.k8s.io/yaml also handles JSON)
	ignoreInputs, err := parseIgnoreFieldYAML(ignoreFieldData)
	if err != nil {
		return nil, fmt.Errorf("failed to parse ignoreField from ConfigMap %s: %w", configMapName, err)
	}

	log.Info("Resolved ignoreField from ConfigMap",
		"configMap", configMapName,
		"count", len(ignoreInputs))

	return ignoreInputs, nil
}

// resolveSyncLabels resolves the syncLabels configuration using override hierarchy:
// 1. ConfigMap syncLabels (highest priority) - if present, completely overrides ENV
// 2. ENV SYNC_LABELS (fallback) - used if ConfigMap doesn't specify syncLabels
// 3. Default labels (lowest priority) - used if neither ConfigMap nor ENV is set
func (r *ManifestWorkRevisionSetReconciler) resolveSyncLabels(
	ctx context.Context,
	rolloutName string,
) ([]string, error) {
	log := logf.FromContext(ctx)

	// Try to find the multi-cluster-config ConfigMap first (highest priority)
	configMapName := rolloutName + ConfigMapSuffix
	configMap := &corev1.ConfigMap{}
	err := r.Get(ctx, types.NamespacedName{
		Name:      configMapName,
		Namespace: DefaultConfigMapNamespace,
	}, configMap)

	if err != nil && client.IgnoreNotFound(err) != nil {
		return nil, fmt.Errorf("failed to get ConfigMap %s: %w", configMapName, err)
	}

	// Check if ConfigMap has syncLabels (highest priority - overrides ENV)
	if err == nil && configMap.Data != nil {
		syncLabelsData := configMap.Data[synclabels.ConfigMapKeySyncLabels]
		if syncLabelsData != "" {
			// ConfigMap has syncLabels - use it, ignore ENV
			appLabels, parseErr := synclabels.ParseSyncLabelsFromConfigMap(syncLabelsData)
			if parseErr != nil {
				return nil, fmt.Errorf("failed to parse syncLabels from ConfigMap %s: %w", configMapName, parseErr)
			}
			log.Info("Using syncLabels from ConfigMap (overrides ENV)",
				"configMap", configMapName,
				"labels", appLabels)
			return appLabels, nil
		}
	}

	// Fall back to ENV/default labels
	defaultLabels := synclabels.GetDefaultConfig().Labels
	log.V(1).Info("Using syncLabels from ENV/defaults (no ConfigMap override)",
		"labels", defaultLabels)
	return defaultLabels, nil
}

// parseIgnoreFieldYAML parses ignoreField YAML from ConfigMap data
// The CMP plugin outputs ignoreField in YAML format for better readability
// Note: sigs.k8s.io/yaml also supports JSON, so this works with both formats
func parseIgnoreFieldYAML(data string) ([]mwutil.IgnoreFieldsInput, error) {
	if data == "" {
		return nil, nil
	}

	// Parse YAML array of ignoreField entries
	// Using yaml tags (which also work with JSON via sigs.k8s.io/yaml)
	var ignoreFields []struct {
		Group             string   `yaml:"group,omitempty" json:"group,omitempty"`
		Kind              string   `yaml:"kind" json:"kind"`
		Name              string   `yaml:"name,omitempty" json:"name,omitempty"`
		Namespace         string   `yaml:"namespace,omitempty" json:"namespace,omitempty"`
		JSONPointers      []string `yaml:"jsonPointers,omitempty" json:"jsonPointers,omitempty"`
		JQPathExpressions []string `yaml:"jqPathExpressions,omitempty" json:"jqPathExpressions,omitempty"`
	}

	if err := yaml.Unmarshal([]byte(data), &ignoreFields); err != nil {
		return nil, fmt.Errorf("failed to parse ignoreField YAML: %w", err)
	}

	var inputs []mwutil.IgnoreFieldsInput
	for _, field := range ignoreFields {
		inputs = append(inputs, mwutil.IgnoreFieldsInput{
			Group:             field.Group,
			Kind:              field.Kind,
			Name:              field.Name,
			Namespace:         field.Namespace,
			JSONPointers:      field.JSONPointers,
			JQPathExpressions: field.JQPathExpressions,
		})
	}

	return inputs, nil
}

// SetupWithManager sets up the controller with the Manager.
func (r *ManifestWorkRevisionSetReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&cellv1beta1.ManifestWorkRevisionSet{}).
		Owns(&workv1.ManifestWork{}). // Watch owned ManifestWorks
		Named("manifestworkrevisionset").
		Complete(r)
}
