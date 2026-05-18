package helmutils

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	// Argo CD Helm utilities
	"github.com/argoproj/argo-cd/v3/util/helm"
	utilio "github.com/argoproj/argo-cd/v3/util/io"
	pathutil "github.com/argoproj/argo-cd/v3/util/io/path"

	v1beta1 "github.com/Groww-OSS/ocm-rollouts/api/v1beta1"
	yamlutils "github.com/Groww-OSS/ocm-rollouts/internal/utils/yaml"
	log "github.com/sirupsen/logrus"

	// Kubernetes types
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

type ManifestGenerator struct {
	workDir string // Temporary working directory
}

func NewManifestGenerator() (*ManifestGenerator, error) {
	// Create temporary working directory
	workDir, err := os.MkdirTemp("", "helm-manifest-gen-")
	if err != nil {
		return nil, fmt.Errorf("failed to create temp dir: %w", err)
	}

	return &ManifestGenerator{
		workDir: workDir,
	}, nil
}

func (g *ManifestGenerator) Cleanup() {
	_ = os.RemoveAll(g.workDir)
}

// GenerateManifests generates Kubernetes manifests from Helm chart
// Takes ChartConfig from API and YAML values as bytes
func (g *ManifestGenerator) GenerateManifests(
	ctx context.Context,
	chartConfig v1beta1.ChartConfig,
	valuesYAML []byte, // YAML values
) ([]*unstructured.Unstructured, error) {

	// Step 1: Download and extract the Helm chart
	chartPath, closer, err := g.downloadChart(chartConfig)
	if err != nil {
		return nil, fmt.Errorf("failed to download chart: %w", err)
	}
	defer func() {
		if err := closer.Close(); err != nil {
			log.WithError(err).Error("failed to close chart closer")
		}
	}()

	// Step 2: Prepare values file from YAML bytes
	valuesFile, err := g.createValuesFileFromYAML(valuesYAML)
	if err != nil {
		return nil, fmt.Errorf("failed to create values file: %w", err)
	}
	defer func() {
		if err := os.Remove(valuesFile); err != nil {
			log.WithError(err).WithField("file", valuesFile).Error("failed to remove temp values file")
		}
	}()

	// Step 3: Run helm template
	manifestYAML, err := g.helmTemplate(chartPath, chartConfig, valuesFile)
	if err != nil {
		return nil, fmt.Errorf("failed to template chart: %w", err)
	}

	// Step 4: Parse YAML into Kubernetes objects
	objects, err := yamlutils.SplitYAML([]byte(manifestYAML))
	if err != nil {
		return nil, fmt.Errorf("failed to parse manifests: %w", err)
	}

	return objects, nil
}

// downloadChart downloads and extracts the Helm chart
func (g *ManifestGenerator) downloadChart(config v1beta1.ChartConfig) (string, utilio.Closer, error) {
	// Create Helm client for the repository
	helmClient := helm.NewClient(
		config.URL,
		helm.HelmCreds{}, // No credentials (adjust if needed)
		false,            // enableOCI = false for HTTP repos
		"",               // proxy
		"",               // noProxy
	)

	// Extract chart (downloads if not cached)
	chartPath, closer, err := helmClient.ExtractChart(
		config.Name,
		config.Version,
		"default",
		false,         // passCredentials
		100*1024*1024, // 100MB max size
		false,         // disableManifestMaxExtractedSize
	)
	if err != nil {
		return "", nil, fmt.Errorf("failed to extract chart: %w", err)
	}

	return chartPath, closer, nil
}

// createValuesFileFromYAML writes YAML bytes to a temporary values file
func (g *ManifestGenerator) createValuesFileFromYAML(valuesYAML []byte) (string, error) {
	// Validate and normalize YAML before writing
	normalizedYAML, err := ValidateAndNormalizeYAML(valuesYAML)
	if err != nil {
		return "", fmt.Errorf("invalid Helm values YAML: %w", err)
	}

	// Write normalized values to temporary file
	valuesFile := filepath.Join(g.workDir, "values.yaml")
	if err := os.WriteFile(valuesFile, normalizedYAML, 0644); err != nil {
		return "", fmt.Errorf("failed to write values file: %w", err)
	}

	return valuesFile, nil
}

// helmTemplate runs helm template command
func (g *ManifestGenerator) helmTemplate(
	chartPath string,
	config v1beta1.ChartConfig,
	valuesFile string,
) (string, error) {

	// Initialize Helm command wrapper
	helmApp, err := helm.NewHelmApp(
		chartPath,
		nil,   // repos - dependencies already in chart
		false, // isLocal
		"",    // version (use default v3)
		"",    // proxy
		"",    // noProxy
		false, // passCredentials
	)
	if err != nil {
		return "", fmt.Errorf("failed to create helm app: %w", err)
	}
	defer helmApp.Dispose()

	// Build dependencies if needed
	err = helmApp.DependencyBuild()
	if err != nil && !helm.IsMissingDependencyErr(err) {
		return "", fmt.Errorf("failed to build dependencies: %w", err)
	}

	// Prepare template options
	templateOpts := &helm.TemplateOpts{
		Name:      config.ReleaseName,
		Namespace: config.ReleaseNamespace,
		Values:    []pathutil.ResolvedFilePath{pathutil.ResolvedFilePath(valuesFile)},
		Set:       map[string]string{},
		SetString: map[string]string{},
	}

	// Run helm template
	output, _, err := helmApp.Template(templateOpts)
	if err != nil {
		return "", fmt.Errorf("helm template failed: %w", err)
	}

	return output, nil
}
