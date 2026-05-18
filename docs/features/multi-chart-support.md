# Multi-Chart Helm Support

## 🎯 Overview

The operator supports deploying **multiple Helm charts** with **per-chart, per-cluster value overrides**. This allows you to:

- Deploy multiple charts as part of a single rollout (app + monitoring + ingress)
- Organize Helm values by chart name
- Override values per cluster and per chart
- Progressive rollout across multiple charts and clusters

## 📋 Structure

```yaml
spec:
  helmValues:
    chartConfigs:      # Array of charts to deploy
    commonValues:      # Map[chartName -> values]
    clusterOverrides:  # Map[clusterName -> Map[chartName -> values]]
```

## 🔧 API Structure

### ChartConfigs (Array)

List of Helm charts to deploy:

```yaml
chartConfigs:
  - url: "http://nexus.example.com/helm"
    name: "app-chart"
    version: "1.0.0"
    releaseName: "my-app"
    releaseNamespace: "default"
  
  - url: "https://prometheus-community.github.io/helm-charts"
    name: "kube-prometheus-stack"
    version: "45.0.0"
    releaseName: "monitoring"
    releaseNamespace: "monitoring"
```

### CommonValues (Map)

Base Helm values applied to all clusters:

```yaml
commonValues:
  app-chart: |
    replicas: 3
    image:
      tag: v1.0.0
    resources:
      limits:
        cpu: 2
        memory: 4Gi
  
  kube-prometheus-stack: |
    prometheus:
      enabled: true
      retention: 30d
```

### ClusterOverrides (Nested Map)

Cluster-specific overrides per chart:

```yaml
clusterOverrides:
  us-west-1:                    # Cluster name
    app-chart: |                # Chart name
      replicas: 5               # Override replicas
      image:
        tag: v1.1.0-canary      # Different tag for US
    
    kube-prometheus-stack: |
      prometheus:
        retention: 60d          # Longer retention in US
  
  asia-south1:                  # Another cluster
    app-chart: |
      replicas: 4
      resources:
        limits:
          cpu: 4                # More resources in Asia
```

## 🔄 Value Merging Logic

Values are merged in the following order (later overrides earlier):

1. **Common values** for the chart
2. **Cluster overrides** for that chart (if present)

### Example Merge:

**Common Values:**
```yaml
replicas: 3
labels:
  app: myapp
  env: prod
resources:
  cpu: 2
```

**Cluster Override (us-west-1):**
```yaml
replicas: 5
labels:
  region: us-west-1
```

**Result:**
```yaml
replicas: 5              # From override
labels:
  app: myapp             # From common
  env: prod              # From common
  region: us-west-1      # From override
resources:
  cpu: 2                 # From common (not overridden)
```

## 🚀 Usage

### Option 1: Direct API Usage

```go
import (
    "context"
    helmutils "github.com/Groww-OSS/ocm-rollouts/internal/utils/helm"
)

// Generate manifests for a specific cluster
manifests, err := helmutils.GenerateManifestsFromRollout(
    context.Background(),
    rollout.Spec.HelmValues,
    "us-west-1",  // cluster name
)
```

### Option 2: From Controller

```go
// In your rollout controller
func (r *Reconciler) generateManifestsForCluster(
    ctx context.Context,
    rollout *v1beta1.ManifestWorkRollout,
    clusterName string,
) ([]*unstructured.Unstructured, error) {
    
    manifests, err := helmutils.GenerateManifestsFromRollout(
        ctx,
        rollout.Spec.HelmValues,
        clusterName,
    )
    if err != nil {
        return nil, fmt.Errorf("failed to generate manifests: %w", err)
    }
    
    // Convert to ManifestWork objects
    return r.createManifestWorks(manifests, clusterName)
}
```

## 📊 Use Cases

### Use Case 1: Single Chart, Multiple Clusters

```yaml
chartConfigs:
  - name: "my-app"
    version: "1.0.0"

commonValues:
  my-app: |
    replicas: 3

clusterOverrides:
  us-west-1:
    my-app: |
      replicas: 5
  
  asia-south1:
    my-app: |
      replicas: 4
```

### Use Case 2: Multiple Charts (App + Monitoring)

```yaml
chartConfigs:
  - name: "my-app"
    version: "1.0.0"
  - name: "monitoring"
    version: "2.0.0"

commonValues:
  my-app: |
    replicas: 3
  monitoring: |
    prometheus:
      enabled: true

# Both charts deployed together
```

### Use Case 3: Progressive Rollout with Multiple Charts

```yaml
chartConfigs:
  - name: "app"
  - name: "monitoring"

rolloutStrategy:
  progressive:
    mandatorySteps:
      - targetClusters:
          matchNames: ["beta-cluster"]
        pause: {}  # Deploy both charts to beta
      
      - targetClusters:
          matchNames: ["prod-*"]
        pause: {}  # Then to all prod clusters
```

## ✅ Benefits

1. **Composition**: Deploy multiple related charts together
2. **Flexibility**: Different values per cluster, per chart
3. **Reusability**: Common values shared across clusters
4. **Progressive**: Gradual rollout across clusters
5. **Type-Safe**: Strongly typed API with validation

## 🧪 Testing

```bash
# Run multi-chart tests
go test -v ./internal/utils/helm/... -run TestGenerateManifestsFromRollout

# Test YAML merging
go test -v ./internal/utils/helm/... -run TestMergeYAMLValues
```

## 📝 Example Files

- Full example: [`examples/multi-chart-rollout-sample.yaml`](../examples/multi-chart-rollout-sample.yaml)
- Tests: [`internal/utils/helm/multi_chart_generator_test.go`](../internal/utils/helm/multi_chart_generator_test.go)

## 🔍 Validation

The API enforces:

- ✅ At least one chart in `chartConfigs`
- ✅ All chart names in `commonValues` must match a chart in `chartConfigs`
- ✅ All chart names in `clusterOverrides` must match a chart in `chartConfigs`
- ✅ YAML values must be valid

## 🛠️ Migration from Old Structure

### Old (Single Chart):
```yaml
helmValues:
  chartDetails:
    name: "my-chart"
  commonValues: |
    replicas: 3
  clusterOverrides:
    us-west-1: |
      replicas: 5
```

### New (Multi-Chart):
```yaml
helmValues:
  chartConfigs:
    - name: "my-chart"
  commonValues:
    my-chart: |
      replicas: 3
  clusterOverrides:
    us-west-1:
      my-chart: |
        replicas: 5
```

## 🎯 Summary

The multi-chart design provides:
- **Scalability**: Support unlimited charts per rollout
- **Organization**: Values grouped by chart name
- **Flexibility**: Per-cluster, per-chart overrides
- **Consistency**: Uses `runtime.RawExtension` for YAML storage

Ready to deploy complex multi-chart applications across multiple clusters! 🚀
