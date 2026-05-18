package helmutils

import (
	"context"
	"fmt"

	v1beta1 "github.com/Groww-OSS/ocm-rollouts/api/v1beta1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/yaml"
)

// GenerateManifestsFromRollout generates manifests for all charts in a rollout
func GenerateManifestsFromRollout(
	ctx context.Context,
	chartConfigs []v1beta1.ChartConfig,
	helmValues v1beta1.HelmValues,
	clusterName string,
) ([]*unstructured.Unstructured, error) {
	generator, err := NewManifestGenerator()
	if err != nil {
		return nil, fmt.Errorf("failed to create manifest generator: %w", err)
	}
	defer generator.Cleanup()

	var allManifests []*unstructured.Unstructured

	// Iterate through each chart
	for _, chartConfig := range chartConfigs {
		// Get common values for this chart
		commonValuesRaw, ok := helmValues.CommonValues[chartConfig.Name]
		if !ok {
			return nil, fmt.Errorf("no commonValues found for chart %s", chartConfig.Name)
		}

		// Start with common values
		valuesYAML := commonValuesRaw.Raw

		// Validate common values
		valuesYAML, err = ValidateAndNormalizeYAML(valuesYAML)
		if err != nil {
			return nil, fmt.Errorf("invalid common values for chart %s: %w", chartConfig.Name, err)
		}

		// Merge cluster-specific overrides if present
		if clusterOverrides, hasCluster := helmValues.ClusterOverrides[clusterName]; hasCluster {
			if chartOverride, hasChart := clusterOverrides[chartConfig.Name]; hasChart {
				// Merge validated/normalized common values with cluster overrides
				mergedValues, err := mergeYAMLValues(valuesYAML, chartOverride.Raw)
				if err != nil {
					return nil, fmt.Errorf("failed to merge values for chart %s in cluster %s: %w",
						chartConfig.Name, clusterName, err)
				}
				valuesYAML = mergedValues
			}
		}

		// Generate manifests for this chart
		manifests, err := generator.GenerateManifests(ctx, chartConfig, valuesYAML)
		if err != nil {
			return nil, fmt.Errorf("failed to generate manifests for chart %s: %w", chartConfig.Name, err)
		}

		allManifests = append(allManifests, manifests...)
	}

	return allManifests, nil
}

// mergeYAMLValues merges two YAML byte arrays
// Override values take precedence over base values
func mergeYAMLValues(base, override []byte) ([]byte, error) {
	// Parse base values
	var baseMap map[string]interface{}
	if err := yaml.Unmarshal(base, &baseMap); err != nil {
		return nil, fmt.Errorf("failed to unmarshal base values: %w", err)
	}

	// Parse override values
	var overrideMap map[string]interface{}
	if err := yaml.Unmarshal(override, &overrideMap); err != nil {
		return nil, fmt.Errorf("failed to unmarshal override values: %w", err)
	}

	// Merge maps (override takes precedence)
	merged := mergeMaps(baseMap, overrideMap)

	// Marshal back to YAML
	mergedYAML, err := yaml.Marshal(merged)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal merged values: %w", err)
	}

	return mergedYAML, nil
}

// mergeMaps performs a deep merge of two maps
// Values from override take precedence
func mergeMaps(base, override map[string]interface{}) map[string]interface{} {
	result := make(map[string]interface{})

	// Copy base
	for k, v := range base {
		result[k] = v
	}

	// Merge override
	for k, v := range override {
		if baseValue, exists := result[k]; exists {
			// If both are maps, merge recursively
			if baseMap, ok := baseValue.(map[string]interface{}); ok {
				if overrideMap, ok := v.(map[string]interface{}); ok {
					result[k] = mergeMaps(baseMap, overrideMap)
					continue
				}
			}
		}
		// Override wins
		result[k] = v
	}

	return result
}
