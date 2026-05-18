# Multi-Cluster Rollout Operator Helm Chart

This Helm chart deploys the Multi-Cluster Rollout Operator, which manages progressive rollouts across multiple Kubernetes clusters using Open Cluster Management.

## Prerequisites

- Kubernetes 1.19+
- Helm 3.2.0+
- Open Cluster Management hub cluster setup

**Note**: CRDs are automatically installed by Helm when you install this chart.

## Installing the Chart

To install the chart with the release name `rollout-operator`:

```bash
helm install rollout-operator ./charts/ocm-rollouts \
  --namespace rollout-system \
  --create-namespace \
  --set container.image.repository=your-registry.io/ocm-rollouts \
  --set container.image.tag=latest
```

The CRDs (`ManifestWorkRollout` and `ManifestWorkRevisionSet`) will be automatically installed as part of the chart.

## Uninstalling the Chart

To uninstall/delete the `rollout-operator` deployment:

```bash
helm uninstall rollout-operator --namespace rollout-system
```

## Configuration

The following table lists the configurable parameters of the Multi-Cluster Rollout Operator chart and their default values.

| Parameter | Description | Default |
|-----------|-------------|---------|
| `replicaCount` | Number of controller replicas | `1` |
| `container.image.repository` | Image repository | `ocm-rollouts` |
| `container.image.pullPolicy` | Image pull policy | `IfNotPresent` |
| `container.image.tag` | Image tag | `""` (uses appVersion) |
| `serviceAccount.create` | Create service account | `true` |
| `serviceAccount.name` | Service account name | `""` (generated) |
| `rbac.create` | Create RBAC resources | `true` |
| `resources.limits.cpu` | CPU limit | `500m` |
| `resources.limits.memory` | Memory limit | `128Mi` |
| `resources.requests.cpu` | CPU request | `10m` |
| `resources.requests.memory` | Memory request | `64Mi` |
| `controller.leaderElection` | Enable leader election | `true` |
| `controller.mode` | Controller mode (all, rollout, revisionset) | `all` |
| `service.enabled` | Enable metrics service | `true` |
| `metrics.serviceMonitor.enabled` | Enable ServiceMonitor for Prometheus | `false` |

See `values.yaml` for the full list of configurable parameters.

## Examples

### Basic Installation

```bash
helm install rollout-operator ./charts/ocm-rollouts \
  --namespace rollout-system \
  --create-namespace
```

### Custom Image Registry

```bash
helm install rollout-operator ./charts/ocm-rollouts \
  --namespace rollout-system \
  --set container.image.repository=ghcr.io/groww/ocm-rollouts \
  --set container.image.tag=v1.0.0
```

### Enable Prometheus Monitoring

```bash
helm install rollout-operator ./charts/ocm-rollouts \
  --namespace rollout-system \
  --set metrics.serviceMonitor.enabled=true \
  --set metrics.serviceMonitor.additionalLabels.release=prometheus
```

### High Availability Setup

```bash
helm install rollout-operator ./charts/ocm-rollouts \
  --namespace rollout-system \
  --set replicaCount=3 \
  --set controller.leaderElection=true \
  --set resources.limits.cpu=1000m \
  --set resources.limits.memory=256Mi
```

## CRD Management

The CRDs are automatically installed by Helm in the `crds/` directory of this chart. Helm will:
- Install CRDs on first `helm install`
- **Not** upgrade CRDs on `helm upgrade` (by design)
- **Not** delete CRDs on `helm uninstall` (prevents accidental data loss)

### Manual CRD Installation

If you prefer to manage CRDs separately:

```bash
kubectl apply -f charts/ocm-rollouts/crds/
```

### Upgrading CRDs

To upgrade CRDs after chart upgrades:

```bash
kubectl apply -f charts/ocm-rollouts/crds/
```

## Upgrading

To upgrade the chart:

```bash
helm upgrade rollout-operator ./charts/ocm-rollouts \
  --namespace rollout-system \
  --reuse-values \
  --set container.image.tag=v1.1.0
```

**Note**: CRDs are not automatically upgraded by Helm. If the new version includes CRD changes, apply them manually:

```bash
kubectl apply -f charts/ocm-rollouts/crds/
```

## Troubleshooting

### Check operator status

```bash
kubectl get deployment -n rollout-system
kubectl get pods -n rollout-system
```

### View operator logs

```bash
kubectl logs -f deployment/rollout-operator-ocm-rollouts -n rollout-system
```

### Verify RBAC permissions

```bash
kubectl get clusterrole | grep rollout-operator
kubectl get clusterrolebinding | grep rollout-operator
```

## Support

For issues and questions:
- GitHub Issues: https://github.com/Groww-OSS/ocm-rollouts/issues
- Documentation: https://github.com/Groww-OSS/ocm-rollouts
