package mwutil

import (
	"context"
	"os"
	"strings"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"

	workclientset "open-cluster-management.io/api/client/work/clientset/versioned"
	workv1 "open-cluster-management.io/api/work/v1"
	workapplier "open-cluster-management.io/sdk-go/pkg/apis/work/v1/applier"
)

// ManifestWorkOptions contains the configuration for creating or updating a ManifestWork
type ManifestWorkOptions struct {
	// Name is the name of the ManifestWork
	Name string

	// Namespace is the namespace (cluster name) where the ManifestWork will be created
	Namespace string

	// Manifests is the list of manifests to be applied
	Manifests []workv1.Manifest

	// OwnerReferences contains the owner references for the ManifestWork
	OwnerReferences []metav1.OwnerReference

	// Labels contains additional labels to be added to the ManifestWork
	Labels map[string]string

	// Annotations contains additional annotations to be added to the ManifestWork
	Annotations map[string]string

	// DeleteOption specifies the deletion behavior
	DeleteOption *workv1.DeleteOption

	// ManifestConfigs contains optional configurations for each manifest
	ManifestConfigs []workv1.ManifestConfigOption

	// Executor defines how to execute and monitor the health of a ManifestWork
	Executor *workv1.ManifestWorkExecutor
}

// ApplyManifestWork creates or updates a ManifestWork using the provided options
// It uses the WorkApplier which intelligently handles create/update logic
func ApplyManifestWork(ctx context.Context, workApplier *workapplier.WorkApplier, options ManifestWorkOptions) (*workv1.ManifestWork, error) {
	if options.Name == "" {
		return nil, errMissingName
	}
	if options.Namespace == "" {
		return nil, errMissingNamespace
	}

	manifestWork := &workv1.ManifestWork{
		ObjectMeta: metav1.ObjectMeta{
			Name:            options.Name,
			Namespace:       options.Namespace,
			OwnerReferences: options.OwnerReferences,
			Labels:          options.Labels,
			Annotations:     options.Annotations,
		},
		Spec: workv1.ManifestWorkSpec{
			Workload: workv1.ManifestsTemplate{
				Manifests: options.Manifests,
			},
		},
	}

	// Set optional fields if provided
	if options.DeleteOption != nil {
		manifestWork.Spec.DeleteOption = options.DeleteOption
	}

	if len(options.ManifestConfigs) > 0 {
		manifestWork.Spec.ManifestConfigs = options.ManifestConfigs
	}

	if options.Executor != nil {
		manifestWork.Spec.Executor = options.Executor
	}

	return workApplier.Apply(ctx, manifestWork)
}

// CreateManifestWorkWithRawObjects is a convenience function that takes raw runtime.Objects
// and converts them to ManifestWork manifests
func CreateManifestWorkWithRawObjects(
	ctx context.Context,
	workApplier *workapplier.WorkApplier,
	name, namespace string,
	objects []runtime.Object,
	ownerReferences []metav1.OwnerReference,
	labels map[string]string,
) (*workv1.ManifestWork, error) {
	manifests, err := ConvertToManifests(objects)
	if err != nil {
		return nil, err
	}

	return ApplyManifestWork(ctx, workApplier, ManifestWorkOptions{
		Name:            name,
		Namespace:       namespace,
		Manifests:       manifests,
		OwnerReferences: ownerReferences,
		Labels:          labels,
	})
}

// GetManifestWork retrieves a ManifestWork using the raw client
func GetManifestWork(ctx context.Context, workClient workclientset.Interface, namespace, name string) (*workv1.ManifestWork, error) {
	return workClient.WorkV1().ManifestWorks(namespace).Get(ctx, name, metav1.GetOptions{})
}

// ListManifestWorks lists ManifestWorks in a namespace with optional label selector
func ListManifestWorks(ctx context.Context, workClient workclientset.Interface, namespace string, labelSelector string) (*workv1.ManifestWorkList, error) {
	return workClient.WorkV1().ManifestWorks(namespace).List(ctx, metav1.ListOptions{
		LabelSelector: labelSelector,
	})
}

// ConvertToManifests converts a slice of runtime.Objects to ManifestWork manifests
func ConvertToManifests(objects []runtime.Object) ([]workv1.Manifest, error) {
	manifests := make([]workv1.Manifest, 0, len(objects))

	for _, obj := range objects {
		raw, err := runtime.Encode(unstructured.UnstructuredJSONScheme, obj)
		if err != nil {
			return nil, err
		}

		manifests = append(manifests, workv1.Manifest{
			RawExtension: runtime.RawExtension{
				Raw: raw,
			},
		})
	}

	return manifests, nil
}

// ConvertUnstructuredToManifestWorks converts unstructured objects to ManifestWork manifests
func ConvertUnstructuredToManifestWorks(objects []*unstructured.Unstructured) ([]workv1.Manifest, error) {
	manifests := make([]workv1.Manifest, 0, len(objects))

	for _, obj := range objects {
		raw, err := obj.MarshalJSON()
		if err != nil {
			return nil, err
		}

		manifests = append(manifests, workv1.Manifest{
			RawExtension: runtime.RawExtension{Raw: raw},
		})
	}

	return manifests, nil
}

// CreateManifestConfigsWithSSA creates ManifestConfigs with ServerSideApply strategy
// for each unstructured object
func CreateManifestConfigsWithSSA(objects []*unstructured.Unstructured, fieldManager string) []workv1.ManifestConfigOption {
	configs := make([]workv1.ManifestConfigOption, 0, len(objects))

	for _, obj := range objects {
		configs = append(configs, workv1.ManifestConfigOption{
			ResourceIdentifier: workv1.ResourceIdentifier{
				Group:     obj.GroupVersionKind().Group,
				Resource:  kindToResource(obj.GetKind()),
				Namespace: obj.GetNamespace(),
				Name:      obj.GetName(),
			},
			UpdateStrategy: &workv1.UpdateStrategy{
				Type: workv1.UpdateStrategyTypeServerSideApply,
				ServerSideApply: &workv1.ServerSideApplyConfig{
					Force:        true,
					FieldManager: fieldManager,
				},
			},
		})
	}

	return configs
}

// IgnoreFieldsInput represents ignore configuration for a specific resource
// This is used to pass ignore configuration from the controller to the utility functions
type IgnoreFieldsInput struct {
	// Group is the API group of the resource (e.g., "apps", "")
	Group string
	// Kind is the resource kind (e.g., "Deployment", "Service")
	Kind string
	// Name is the resource name (optional, applies to all if empty)
	Name string
	// Namespace is the resource namespace (optional)
	Namespace string
	// JSONPointers defines JSON Pointers (RFC 6901) to ignore
	JSONPointers []string
	// JQPathExpressions defines jq expressions to ignore
	JQPathExpressions []string
}

// CreateManifestConfigsWithSSAAndIgnore creates ManifestConfigs with ServerSideApply strategy
// and IgnoreFields configuration for each unstructured object
func CreateManifestConfigsWithSSAAndIgnore(
	objects []*unstructured.Unstructured,
	fieldManager string,
	ignoreInputs []IgnoreFieldsInput,
) []workv1.ManifestConfigOption {
	configs := make([]workv1.ManifestConfigOption, 0, len(objects))

	for _, obj := range objects {
		config := workv1.ManifestConfigOption{
			ResourceIdentifier: workv1.ResourceIdentifier{
				Group:     obj.GroupVersionKind().Group,
				Resource:  kindToResource(obj.GetKind()),
				Namespace: obj.GetNamespace(),
				Name:      obj.GetName(),
			},
			UpdateStrategy: &workv1.UpdateStrategy{
				Type: workv1.UpdateStrategyTypeServerSideApply,
				ServerSideApply: &workv1.ServerSideApplyConfig{
					Force:        true,
					FieldManager: fieldManager,
				},
			},
		}

		// Find matching ignore config and add IgnoreFields if present
		ignoreFields := findMatchingIgnoreFields(obj, ignoreInputs)
		if len(ignoreFields) > 0 {
			config.UpdateStrategy.ServerSideApply.IgnoreFields = ignoreFields
		}

		configs = append(configs, config)
	}

	return configs
}

// findMatchingIgnoreFields finds IgnoreField entries for a resource based on the ignore inputs
func findMatchingIgnoreFields(
	obj *unstructured.Unstructured,
	ignoreInputs []IgnoreFieldsInput,
) []workv1.IgnoreField {
	var result []workv1.IgnoreField

	for _, input := range ignoreInputs {
		// Match by Group, Kind, and optionally Name/Namespace
		if matchesResource(obj, input) {
			if len(input.JSONPointers) > 0 || len(input.JQPathExpressions) > 0 {
				result = append(result, workv1.IgnoreField{
					Condition:         workv1.IgnoreFieldsConditionOnSpokePresent, // Always ignore when resource exists
					JSONPointers:      input.JSONPointers,
					JQPathExpressions: input.JQPathExpressions,
				})
			}
		}
	}

	return result
}

// matchesResource checks if an unstructured object matches the ignore input criteria
func matchesResource(obj *unstructured.Unstructured, input IgnoreFieldsInput) bool {
	// Kind must match (required)
	if obj.GetKind() != input.Kind {
		return false
	}

	// Group must match (empty matches core group)
	objGroup := obj.GroupVersionKind().Group
	if input.Group != objGroup {
		return false
	}

	// If Name is specified, it must match
	if input.Name != "" && obj.GetName() != input.Name {
		return false
	}

	// If Namespace is specified, it must match
	if input.Namespace != "" && obj.GetNamespace() != input.Namespace {
		return false
	}

	return true
}

// KindToResourceMapEnvVar is the environment variable name for custom Kind to Resource mappings
// Format: "Kind1=resource1,Kind2=resource2" (e.g., "Deployment=deployments,Service=services")
const KindToResourceMapEnvVar = "KIND_TO_RESOURCE_MAP"

// defaultIrregularPlurals contains known Kubernetes kinds with irregular plural forms
var defaultIrregularPlurals = map[string]string{
	"Ingress":           "ingresses",
	"IngressClass":      "ingressclasses",
	"NetworkPolicy":     "networkpolicies",
	"PodSecurityPolicy": "podsecuritypolicies",
	"StorageClass":      "storageclasses",
	"RuntimeClass":      "runtimeclasses",
	"PriorityClass":     "priorityclasses",
	"Endpoints":         "endpoints",
}

var kindToResourceMap map[string]string

func init() {
	kindToResourceMap = parseKindToResourceMap(os.Getenv(KindToResourceMapEnvVar))
}

// parseKindToResourceMap parses the KIND_TO_RESOURCE_MAP env var into a map
func parseKindToResourceMap(envValue string) map[string]string {
	result := make(map[string]string)
	if envValue == "" {
		return result
	}

	pairs := strings.Split(envValue, ",")
	for _, pair := range pairs {
		kv := strings.SplitN(strings.TrimSpace(pair), "=", 2)
		if len(kv) == 2 {
			kind := strings.TrimSpace(kv[0])
			resource := strings.TrimSpace(kv[1])
			if kind != "" && resource != "" {
				result[kind] = resource
			}
		}
	}
	return result
}

// kindToResource converts a Kubernetes Kind to its API resource name using the configured map
func kindToResource(kind string) string {
	// First check user-provided env var map (highest priority)
	if resource, ok := kindToResourceMap[kind]; ok {
		return resource
	}
	// Then check default irregular plurals
	if resource, ok := defaultIrregularPlurals[kind]; ok {
		return resource
	}
	// Fallback: lowercase the kind and add 's'
	return strings.ToLower(kind) + "s"
}

var (
	errMissingName      = &ValidationError{message: "manifestwork name is required"}
	errMissingNamespace = &ValidationError{message: "manifestwork namespace is required"}
)

// ValidationError represents a validation error
type ValidationError struct {
	message string
}

func (e *ValidationError) Error() string {
	return e.message
}

// ApplySyncLabelsToManifests applies the given labels to all unstructured manifest objects
// Labels are added to metadata.labels of each manifest
func ApplySyncLabelsToManifests(objects []*unstructured.Unstructured, labels map[string]string) {
	if len(labels) == 0 {
		return
	}

	for _, obj := range objects {
		existingLabels := obj.GetLabels()
		if existingLabels == nil {
			existingLabels = make(map[string]string)
		}

		// Apply sync labels (don't override existing labels)
		for k, v := range labels {
			if _, exists := existingLabels[k]; !exists {
				existingLabels[k] = v
			}
		}

		obj.SetLabels(existingLabels)
	}
}
