package helmutils

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	v1beta1 "github.com/Groww-OSS/ocm-rollouts/api/v1beta1"
	yamlutils "github.com/Groww-OSS/ocm-rollouts/internal/utils/yaml"
	"github.com/argoproj/argo-cd/v3/util/helm"
	pathutil "github.com/argoproj/argo-cd/v3/util/io/path"
	log "github.com/sirupsen/logrus"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/yaml"
)

// HelmRenderer handles Helm chart templating for multi-cluster rollouts
// It extracts chart metadata from chartYaml, fetches charts from repositories,
// merges values, and renders manifests for each target cluster
type HelmRenderer struct {
	workDir string
}

// ClusterManifests represents rendered manifests for a specific cluster
type ClusterManifests struct {
	ClusterName string
	Manifests   []*unstructured.Unstructured
}

// RenderResult contains the rendering results for all clusters
type RenderResult struct {
	ClusterManifests map[string][]*unstructured.Unstructured
	Errors           map[string]error
}

// NewHelmRenderer creates a new HelmRenderer instance with a temporary working directory
func NewHelmRenderer() (*HelmRenderer, error) {
	workDir, err := os.MkdirTemp("", "helm-renderer-")
	if err != nil {
		return nil, fmt.Errorf("failed to create temp dir: %w", err)
	}

	return &HelmRenderer{
		workDir: workDir,
	}, nil
}

// Cleanup removes the temporary working directory
func (r *HelmRenderer) Cleanup() {
	if r.workDir != "" {
		_ = os.RemoveAll(r.workDir)
	}
}

// RenderManifests renders Helm manifests for a specific cluster in the RevisionSet.
// It writes Chart.yaml and values files to a temporary directory, runs helm dependency build
// to fetch all chart dependencies, and then runs helm template to generate manifests.
// This approach mirrors Argo CD's helm templating behavior.
func (r *HelmRenderer) RenderManifests(
	ctx context.Context,
	revisionSet *v1beta1.ManifestWorkRevisionSet,
	clusterName string,
) (*ClusterManifests, error) {
	// Create a unique chart directory for this render operation
	chartDir, err := os.MkdirTemp(r.workDir, "chart-")
	if err != nil {
		return nil, fmt.Errorf("failed to create chart directory: %w", err)
	}
	defer func() {
		if err := os.RemoveAll(chartDir); err != nil {
			log.WithError(err).WithField("dir", chartDir).Warn("failed to remove chart directory")
		}
	}()

	// Step 1: Write Chart.yaml to the chart directory
	if err := r.writeChartYaml(chartDir, revisionSet.Spec.ChartYaml); err != nil {
		return nil, fmt.Errorf("failed to write Chart.yaml: %w", err)
	}

	// Step 2: Prepare and write values files
	valuesFiles, err := r.prepareValuesFiles(chartDir, revisionSet.Spec.HelmValues, clusterName)
	if err != nil {
		return nil, fmt.Errorf("failed to prepare values files: %w", err)
	}

	// Step 3: Extract helm repositories from Chart.yaml dependencies for dependency build
	helmRepos, err := r.getHelmReposFromChartYaml(revisionSet.Spec.ChartYaml)
	if err != nil {
		return nil, fmt.Errorf("failed to extract helm repos from Chart.yaml: %w", err)
	}

	// Step 4: Create HelmApp and run dependency build + template (like Argo CD)
	manifestYAML, err := r.helmTemplateWithDependencies(chartDir, helmRepos, valuesFiles, revisionSet)
	if err != nil {
		return nil, fmt.Errorf("failed to template chart: %w", err)
	}

	// Step 5: Parse YAML into Kubernetes objects
	manifests, err := yamlutils.SplitYAML([]byte(manifestYAML))
	if err != nil {
		return nil, fmt.Errorf("failed to parse manifests: %w", err)
	}

	log.WithFields(log.Fields{
		"cluster":       clusterName,
		"manifestCount": len(manifests),
	}).Debug("successfully rendered manifests")

	return &ClusterManifests{
		ClusterName: clusterName,
		Manifests:   manifests,
	}, nil
}

// writeChartYaml writes the Chart.yaml content to the chart directory
func (r *HelmRenderer) writeChartYaml(chartDir string, chartYaml runtime.RawExtension) error {
	if len(chartYaml.Raw) == 0 {
		return fmt.Errorf("chartYaml is empty")
	}

	chartYamlPath := filepath.Join(chartDir, "Chart.yaml")
	if err := os.WriteFile(chartYamlPath, chartYaml.Raw, 0644); err != nil {
		return fmt.Errorf("failed to write Chart.yaml: %w", err)
	}

	log.WithField("path", chartYamlPath).Debug("wrote Chart.yaml")
	return nil
}

// prepareValuesFiles writes common-values.yaml and clusterOverride-values.yaml to the chart directory
// Returns the list of values file paths in order (common first, then override)
// Values are nested under their chart names for proper Helm subchart value passing
func (r *HelmRenderer) prepareValuesFiles(
	chartDir string,
	helmValues v1beta1.HelmValues,
	clusterName string,
) ([]pathutil.ResolvedFilePath, error) {
	var valuesFiles []pathutil.ResolvedFilePath

	// Write common-values.yaml with values nested under chart names
	// This is required for Helm subcharts to receive their values correctly
	mergedCommonValues := make(map[string]interface{})
	for chartName, rawValues := range helmValues.CommonValues {
		if len(rawValues.Raw) == 0 {
			continue
		}
		var chartValues map[string]interface{}
		if err := yaml.Unmarshal(rawValues.Raw, &chartValues); err != nil {
			return nil, fmt.Errorf("failed to unmarshal common values for chart %s: %w", chartName, err)
		}
		// Nest values under chart name for subchart value passing
		mergedCommonValues[chartName] = chartValues
	}

	if len(mergedCommonValues) > 0 {
		commonValuesPath := filepath.Join(chartDir, "common-values.yaml")
		commonValuesBytes, err := yaml.Marshal(mergedCommonValues)
		if err != nil {
			return nil, fmt.Errorf("failed to marshal common values: %w", err)
		}
		if err := os.WriteFile(commonValuesPath, commonValuesBytes, 0644); err != nil {
			return nil, fmt.Errorf("failed to write common-values.yaml: %w", err)
		}
		valuesFiles = append(valuesFiles, pathutil.ResolvedFilePath(commonValuesPath))
		log.WithField("path", commonValuesPath).Debug("wrote common-values.yaml")
	}

	// Write clusterOverride-values.yaml if cluster overrides exist
	// Values are nested under chart names for proper subchart value passing
	if clusterOverrides, hasCluster := helmValues.ClusterOverrides[clusterName]; hasCluster {
		mergedOverrideValues := make(map[string]interface{})
		for chartName, rawOverride := range clusterOverrides {
			if len(rawOverride.Raw) == 0 {
				continue
			}
			var overrideValues map[string]interface{}
			if err := yaml.Unmarshal(rawOverride.Raw, &overrideValues); err != nil {
				return nil, fmt.Errorf("failed to unmarshal cluster override for chart %s: %w", chartName, err)
			}
			// Nest values under chart name for subchart value passing
			mergedOverrideValues[chartName] = overrideValues
		}

		if len(mergedOverrideValues) > 0 {
			overrideValuesPath := filepath.Join(chartDir, "clusterOverride-values.yaml")
			overrideValuesBytes, err := yaml.Marshal(mergedOverrideValues)
			if err != nil {
				return nil, fmt.Errorf("failed to marshal cluster override values: %w", err)
			}
			if err := os.WriteFile(overrideValuesPath, overrideValuesBytes, 0644); err != nil {
				return nil, fmt.Errorf("failed to write clusterOverride-values.yaml: %w", err)
			}
			valuesFiles = append(valuesFiles, pathutil.ResolvedFilePath(overrideValuesPath))
			log.WithFields(log.Fields{
				"path":    overrideValuesPath,
				"cluster": clusterName,
			}).Debug("wrote clusterOverride-values.yaml")
		}
	}

	return valuesFiles, nil
}

// chartDependency represents a dependency in Chart.yaml
type chartDependency struct {
	Name       string `yaml:"name"`
	Version    string `yaml:"version"`
	Repository string `yaml:"repository"`
}

// chartYamlDependencies represents the dependencies section of Chart.yaml
type chartYamlDependencies struct {
	Dependencies []chartDependency `yaml:"dependencies"`
}

// getHelmReposFromChartYaml extracts helm repository information from Chart.yaml dependencies
func (r *HelmRenderer) getHelmReposFromChartYaml(chartYaml runtime.RawExtension) ([]helm.HelmRepository, error) {
	var repos []helm.HelmRepository

	if len(chartYaml.Raw) == 0 {
		return repos, nil
	}

	var deps chartYamlDependencies
	if err := yaml.Unmarshal(chartYaml.Raw, &deps); err != nil {
		return nil, fmt.Errorf("failed to unmarshal dependencies: %w", err)
	}

	// Build helm repositories from dependencies
	seenRepos := make(map[string]bool)
	for _, dep := range deps.Dependencies {
		if dep.Repository == "" {
			continue
		}

		// Skip file:// dependencies (local charts)
		if len(dep.Repository) > 7 && dep.Repository[:7] == "file://" {
			continue
		}

		// Skip alias references (@alias or alias:)
		if dep.Repository[0] == '@' || (len(dep.Repository) > 6 && dep.Repository[:6] == "alias:") {
			continue
		}

		// Deduplicate repositories
		if seenRepos[dep.Repository] {
			continue
		}
		seenRepos[dep.Repository] = true

		// Determine if OCI
		enableOCI := len(dep.Repository) > 6 && dep.Repository[:6] == "oci://"

		repos = append(repos, helm.HelmRepository{
			Creds:     helm.HelmCreds{},
			Name:      sanitizeRepoNameWithChartName(dep.Name, dep.Repository),
			Repo:      dep.Repository,
			EnableOci: enableOCI,
		})
	}

	return repos, nil
}

// sanitizeRepoNameWithChartName creates a unique repo name using chart name and repo path
func sanitizeRepoNameWithChartName(chartName, repoURL string) string {
	// Combine chart name with repo path base for uniqueness
	repoBase := filepath.Base(repoURL)
	if repoBase == "" || repoBase == "." || repoBase == "/" {
		repoBase = "repo"
	}
	return fmt.Sprintf("%s-%s", chartName, repoBase)
}

// helmTemplateWithDependencies runs helm dependency build and helm template
// This mirrors Argo CD's approach in repository.go
func (r *HelmRenderer) helmTemplateWithDependencies(
	chartDir string,
	helmRepos []helm.HelmRepository,
	valuesFiles []pathutil.ResolvedFilePath,
	revisionSet *v1beta1.ManifestWorkRevisionSet,
) (string, error) {
	// Create HelmApp with repositories for dependency resolution
	helmApp, err := helm.NewHelmApp(
		chartDir,
		helmRepos, // Pass repos for dependency build
		false,     // isLocal
		"",        // version (use default v3)
		"",        // proxy
		"",        // noProxy
		false,     // passCredentials
	)
	if err != nil {
		return "", fmt.Errorf("failed to create helm app: %w", err)
	}
	defer helmApp.Dispose()

	// Run dependency build to fetch all chart dependencies
	// This is critical for charts with dependencies in Chart.yaml
	err = helmApp.DependencyBuild()
	if err != nil {
		// Only fail if it's not a missing dependency error that we can handle
		if !helm.IsMissingDependencyErr(err) {
			return "", fmt.Errorf("failed to build helm dependencies: %w", err)
		}
		log.WithError(err).Debug("missing dependency error during initial build, continuing")
	}

	// Extract release configuration from Chart.yaml or use defaults
	releaseName := r.getReleaseName(revisionSet)
	releaseNamespace := r.getReleaseNamespace(revisionSet)

	// Prepare template options
	templateOpts := &helm.TemplateOpts{
		Name:      releaseName,
		Namespace: releaseNamespace,
		Values:    valuesFiles,
		Set:       map[string]string{},
		SetString: map[string]string{},
	}

	// Run helm template
	output, _, err := helmApp.Template(templateOpts)
	if err != nil {
		// If template fails due to missing dependencies, try building again and retry
		if helm.IsMissingDependencyErr(err) {
			log.Debug("retrying dependency build after template failure")
			if buildErr := helmApp.DependencyBuild(); buildErr != nil {
				return "", fmt.Errorf("failed to build dependencies on retry: %w", buildErr)
			}
			output, _, err = helmApp.Template(templateOpts)
			if err != nil {
				return "", fmt.Errorf("helm template failed after dependency rebuild: %w", err)
			}
		} else {
			return "", fmt.Errorf("helm template failed: %w", err)
		}
	}

	return output, nil
}

// getReleaseName extracts the release name from the RevisionSet
func (r *HelmRenderer) getReleaseName(revisionSet *v1beta1.ManifestWorkRevisionSet) string {
	// First priority: ReleaseConfig.ReleaseName
	if revisionSet.Spec.ReleaseConfig != nil && revisionSet.Spec.ReleaseConfig.ReleaseName != "" {
		return revisionSet.Spec.ReleaseConfig.ReleaseName
	}
	// Second priority: Chart.yaml name
	if len(revisionSet.Spec.ChartYaml.Raw) > 0 {
		var chartData map[string]interface{}
		if err := yaml.Unmarshal(revisionSet.Spec.ChartYaml.Raw, &chartData); err == nil {
			if name, ok := chartData["name"].(string); ok && name != "" {
				return name
			}
		}
	}
	// Default to empty string (helm will use chart name)
	return ""
}

// getReleaseNamespace extracts the release namespace from the RevisionSet
func (r *HelmRenderer) getReleaseNamespace(revisionSet *v1beta1.ManifestWorkRevisionSet) string {
	// First priority: ReleaseConfig.ReleaseNamespace
	if revisionSet.Spec.ReleaseConfig != nil && revisionSet.Spec.ReleaseConfig.ReleaseNamespace != "" {
		return revisionSet.Spec.ReleaseConfig.ReleaseNamespace
	}
	// Default to empty string (helm will use default namespace)
	return ""
}
