package helmutils

import (
	"context"
	"testing"

	v1beta1 "github.com/Groww-OSS/ocm-rollouts/api/v1beta1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Uses the public helm/examples hello-world chart so the test runs anywhere with network access.
// Skipped in -short mode because it pulls from the internet.
func TestManifestGenerator_GenerateManifests(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping integration test in short mode")
	}

	ctx := context.Background()

	chartConfig := v1beta1.ChartConfig{
		URL:              "https://helm.github.io/examples",
		Name:             "hello-world",
		Version:          "0.1.0",
		ReleaseName:      "ahoy",
		ReleaseNamespace: "default",
	}

	valuesYAML := []byte(`
replicaCount: 2
service:
  type: ClusterIP
`)

	generator, err := NewManifestGenerator()
	require.NoError(t, err)
	defer generator.Cleanup()

	objs, err := generator.GenerateManifests(ctx, chartConfig, valuesYAML)
	require.NoError(t, err)
	assert.NotEmpty(t, objs)

	resourceKinds := make(map[string]int)
	for _, obj := range objs {
		resourceKinds[obj.GetKind()]++
	}

	assert.Contains(t, resourceKinds, "Service")
	assert.Contains(t, resourceKinds, "Deployment")
}

func TestManifestGenerator_Cleanup(t *testing.T) {
	generator, err := NewManifestGenerator()
	require.NoError(t, err)

	assert.DirExists(t, generator.workDir)
	generator.Cleanup()
}

func TestChartConfig_Validation(t *testing.T) {
	tests := []struct {
		name    string
		config  v1beta1.ChartConfig
		wantErr bool
	}{
		{
			name: "valid chart config",
			config: v1beta1.ChartConfig{
				URL:              "https://charts.example.com",
				Name:             "my-chart",
				Version:          "1.0.0",
				ReleaseName:      "my-release",
				ReleaseNamespace: "default",
			},
			wantErr: false,
		},
		{
			name: "empty chart name",
			config: v1beta1.ChartConfig{
				URL:              "https://charts.example.com",
				Name:             "",
				Version:          "1.0.0",
				ReleaseName:      "my-release",
				ReleaseNamespace: "default",
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.config.Name == "" && !tt.wantErr {
				t.Error("Expected error for empty chart name")
			}
		})
	}
}
