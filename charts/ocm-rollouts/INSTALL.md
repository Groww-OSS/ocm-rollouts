# Installation Guide

This guide provides step-by-step instructions for installing the Multi-Cluster Rollout Operator using Helm.

## Prerequisites

1. **Kubernetes Cluster**: Version 1.19 or higher
2. **Helm**: Version 3.2.0 or higher
3. **kubectl**: Configured to access your cluster
4. **Open Cluster Management**: Hub cluster configured with OCM
5. **Cluster Admin Access**: Required for creating CRDs and RBAC resources

**Note**: CRDs are automatically installed by Helm from the `crds/` directory in this chart.

## Step 1: Create Namespace (Optional)

If you want to use a specific namespace:

```bash
kubectl create namespace rollout-system
```

Or let Helm create it:

```bash
helm install rollout-operator ./charts/ocm-rollouts \
  --create-namespace \
  --namespace rollout-system
```

## Step 2: Configure Values

Create a custom `values.yaml` file or use command-line overrides.

### Option A: Using values file

Create `my-values.yaml`:

```yaml
container:
  image:
    repository: your-registry.io/ocm-rollouts
    tag: "v1.0.0"

resources:
  limits:
    cpu: 500m
    memory: 256Mi
  requests:
    cpu: 50m
    memory: 64Mi

controller:
  mode: all
  leaderElection: true
```

### Option B: Using command-line flags

Pass values directly via `--set`:

```bash
--set container.image.repository=your-registry.io/ocm-rollouts \
--set container.image.tag=v1.0.0
```

## Step 3: Install the Chart

The CRDs will be automatically installed from the `crds/` directory during this step.

### Basic Installation

```bash
helm install rollout-operator ./charts/ocm-rollouts \
  --namespace rollout-system \
  --create-namespace
```

### Installation with Custom Values

```bash
helm install rollout-operator ./charts/ocm-rollouts \
  --namespace rollout-system \
  --create-namespace \
  --values my-values.yaml
```

### Production Installation

```bash
helm install rollout-operator ./charts/ocm-rollouts \
  --namespace rollout-system \
  --create-namespace \
  --values ./charts/ocm-rollouts/values-production.yaml
```

## Step 4: Verify Installation

### Check deployment status

```bash
kubectl get deployment -n rollout-system
kubectl get pods -n rollout-system
```

Expected output:
```
NAME                                              READY   STATUS    RESTARTS   AGE
rollout-operator-ocm-rollouts   1/1     Running   0          30s
```

### View operator logs

```bash
kubectl logs -f -n rollout-system deployment/rollout-operator-ocm-rollouts
```

### Check RBAC resources

```bash
kubectl get clusterrole | grep rollout-operator
kubectl get clusterrolebinding | grep rollout-operator
kubectl get role -n rollout-system
kubectl get rolebinding -n rollout-system
```

### Test health endpoint

```bash
kubectl port-forward -n rollout-system deployment/rollout-operator-ocm-rollouts 8081:8081
curl http://localhost:8081/healthz
```

Expected response: `ok`

### Verify CRDs are installed

```bash
kubectl get crd | grep rollouts.open-cluster-management.io
```

Expected output:
```
manifestworkrevisionsets.rollouts.open-cluster-management.io
manifestworkrollouts.rollouts.open-cluster-management.io
```

## Step 5: Configure Monitoring (Optional)

If you have Prometheus Operator installed:

```bash
helm upgrade rollout-operator ./charts/ocm-rollouts \
  --namespace rollout-system \
  --reuse-values \
  --set metrics.serviceMonitor.enabled=true \
  --set metrics.serviceMonitor.additionalLabels.release=prometheus-operator
```

Access metrics:

```bash
kubectl port-forward -n rollout-system svc/rollout-operator-ocm-rollouts-metrics 8080:8080
curl http://localhost:8080/metrics
```

## Step 6: Create Your First Rollout

Create a sample `ManifestWorkRollout` resource:

```yaml
apiVersion: rollouts.open-cluster-management.io/v1beta1
kind: ManifestWorkRollout
metadata:
  name: sample-rollout
  namespace: default
spec:
  clusters:
    - name: cluster-1
      type: prod
    - name: cluster-2
      type: prod
  strategy:
    maxSurge: 1
    steps:
      - setClusterCount: 1
      - pause:
          duration: 5m
      - setClusterCount: 2
  chartConfigs:
    - name: my-app
      url: https://charts.example.com
      version: 1.0.0
      releaseName: my-app
      releaseNamespace: default
  helmValues:
    commonValues:
      my-app:
        replicaCount: 2
```

Apply it:

```bash
kubectl apply -f sample-rollout.yaml
```

Check rollout status:

```bash
kubectl get manifestworkrollout
kubectl describe manifestworkrollout sample-rollout
```

## Upgrading the Operator

To upgrade to a new version:

```bash
helm upgrade rollout-operator ./charts/ocm-rollouts \
  --namespace rollout-system \
  --reuse-values \
  --set container.image.tag=v1.1.0
```

## Uninstalling

To uninstall the operator:

```bash
helm uninstall rollout-operator --namespace rollout-system
```

**Note**: This does not remove CRDs or custom resources. To remove CRDs:

```bash
kubectl delete crd manifestworkrollouts.rollouts.open-cluster-management.io
kubectl delete crd manifestworkrevisionsets.rollouts.open-cluster-management.io
```

## Troubleshooting

### Operator pod not starting

Check events:
```bash
kubectl describe pod -n rollout-system -l control-plane=controller-manager
```

Check RBAC:
```bash
kubectl auth can-i create manifestworks --as=system:serviceaccount:rollout-system:rollout-operator-ocm-rollouts
```

### CRD not found errors

Ensure CRDs are installed:
```bash
kubectl get crd manifestworkrollouts.rollouts.open-cluster-management.io
kubectl get crd manifestworkrevisionsets.rollouts.open-cluster-management.io
```

### Permission denied errors

Verify ClusterRoleBinding:
```bash
kubectl get clusterrolebinding rollout-operator-ocm-rollouts-manager-rolebinding -o yaml
```

## Next Steps

- Review the [examples](../../examples/) directory for more complex rollout configurations
- Read the [API documentation](../../docs/) for detailed CRD specifications
- Configure webhooks for validation (if available)
- Set up backup and disaster recovery for operator state

## Support

For issues and questions:
- GitHub Issues: https://github.com/Groww-OSS/ocm-rollouts/issues
- Documentation: https://github.com/Groww-OSS/ocm-rollouts
