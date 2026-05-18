package helmutils

import (
	"context"
	"os"
	"testing"

	v1beta1 "github.com/Groww-OSS/ocm-rollouts/api/v1beta1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/yaml"
)

// Uses the public helm/examples hello-world chart so the test runs anywhere with network access.
// Skipped in -short mode because it pulls from the internet.
func TestGenerateManifestsFromRollout_SingleChart(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping integration test in short mode")
	}

	ctx := context.Background()

	commonValues, err := os.ReadFile("testdata/single_chart_common_values.yaml")
	require.NoError(t, err)
	clusterOverride, err := os.ReadFile("testdata/single_chart_us_west_1_override.yaml")
	require.NoError(t, err)

	chartConfigs := []v1beta1.ChartConfig{
		{
			URL:              "https://helm.github.io/examples",
			Name:             "hello-world",
			Version:          "0.1.0",
			ReleaseName:      "ahoy",
			ReleaseNamespace: "default",
		},
	}

	helmValues := v1beta1.HelmValues{
		CommonValues: map[string]runtime.RawExtension{
			"hello-world": {Raw: commonValues},
		},
		ClusterOverrides: map[string]map[string]runtime.RawExtension{
			"us-west-1": {
				"hello-world": {Raw: clusterOverride},
			},
		},
	}

	t.Run("with cluster override", func(t *testing.T) {
		manifests, err := GenerateManifestsFromRollout(ctx, chartConfigs, helmValues, "us-west-1")
		require.NoError(t, err)
		assert.NotEmpty(t, manifests)

		kinds := make(map[string]int)
		for _, obj := range manifests {
			kinds[obj.GetKind()]++
		}
		assert.Contains(t, kinds, "Service")
		assert.Contains(t, kinds, "Deployment")
	})

	t.Run("without cluster override", func(t *testing.T) {
		manifests, err := GenerateManifestsFromRollout(ctx, chartConfigs, helmValues, "eu-central-1")
		require.NoError(t, err)
		assert.NotEmpty(t, manifests)
	})
}

func TestMergeYAMLValues(t *testing.T) {
	tests := []struct {
		name         string
		baseFile     string
		overrideFile string
		expected     map[string]any
	}{
		{
			name:         "simple override",
			baseFile:     "testdata/merge_simple_base.yaml",
			overrideFile: "testdata/merge_simple_override.yaml",
			expected: map[string]any{
				"replicas": float64(5),
				"env":      "dev",
			},
		},
		{
			name:         "nested override",
			baseFile:     "testdata/merge_nested_base.yaml",
			overrideFile: "testdata/merge_nested_override.yaml",
			expected: map[string]any{
				"rollout": map[string]any{
					"replicas": float64(6),
					"enabled":  true,
				},
				"labels": map[string]any{
					"app":    "myapp",
					"region": "us-west",
				},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			base, err := os.ReadFile(tt.baseFile)
			require.NoError(t, err)
			override, err := os.ReadFile(tt.overrideFile)
			require.NoError(t, err)

			merged, err := mergeYAMLValues(base, override)
			require.NoError(t, err)

			var result map[string]any
			err = yaml.Unmarshal(merged, &result)
			require.NoError(t, err)

			assert.Equal(t, tt.expected, result)
		})
	}
}
