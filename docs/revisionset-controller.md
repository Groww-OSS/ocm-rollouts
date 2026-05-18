# RevisionSet Controller Implementation

## 🎯 Overview

The `ManifestWorkRevisionSet` controller is responsible for:
1. **Generating Helm manifests** for each target cluster
2. **Creating/updating ManifestWorks** with ServerSideApply strategy
3. **Tracking applied clusters** in status
4. **Managing lifecycle** through owner references

## 📋 Architecture

### **Flow:**
```text
RevisionSet Created
    ↓
For Each Target Cluster:
    ↓
Generate Helm Manifests (using multi-chart generator)
    ↓
Create ManifestWork in cluster namespace
    ↓
Set Owner Reference (RevisionSet owns ManifestWork)
    ↓
Add ManifestConfigs (ServerSideApply per resource)
    ↓
Update RevisionSet Status
```

## 🔧 API Structure

### **RevisionSet Spec** (Separated chartConfigs)

```yaml
apiVersion: rollouts.open-cluster-management.io/v1beta1
kind: ManifestWorkRevisionSet
metadata:
  name: user-service
  # Note: Cluster-scoped resource - no namespace required
  labels:
    rollouts.open-cluster-management.io/stable: "true"
  annotations:
    rollouts.open-cluster-management.io/beta-revision: "1"
    rollouts.open-cluster-management.io/prod-revision: "1"
spec:
  state: Prod  # Beta or Prod
  
  targetClusters:
    - name: ld-beta-cell
      type: Beta
    - name: ld-cell-01
      type: Prod
  
  # Chart configs at spec level (NOT in helmValues)
  chartConfigs:
    - url: "https://helm.github.io/examples"
      name: "hello-world"
      version: "4.5.3"
      releaseName: "user-placement-service"
      releaseNamespace: "default"
  
  # Helm values (organized by chart name)
  helmValues:
    commonValues:
      hello-world: |
        name: user-placement-service
        replicas: 4
    
    clusterOverrides:
      ld-beta-cell:
        hello-world: |
          replicas: 6
```

## 🚀 Controller Implementation

### **1. Reconcile Loop**

```go
func (r *ManifestWorkRevisionSetReconciler) Reconcile(ctx context.Context, req ctrl.Request) {
    // 1. Fetch RevisionSet
    revisionSet := &cellv1beta1.ManifestWorkRevisionSet{}
    
    // 2. For each target cluster
    for _, cluster := range revisionSet.Spec.TargetClusters {
        // Generate manifests + Create ManifestWork
        r.reconcileManifestWork(ctx, revisionSet, cluster)
    }
    
    // 3. Update status
    r.updateStatus(ctx, revisionSet)
}
```

### **2. Generate Manifests**

Uses the multi-chart generator:

```go
manifests, err := helmutils.GenerateManifestsFromRollout(
    ctx,
    revisionSet.Spec.ChartConfigs,  // Now at spec level!
    revisionSet.Spec.HelmValues,
    cluster.Name,
)
```

**Behavior:**
-  Validates and normalizes YAML (auto-fixes tabs)
-  Merges commonValues + clusterOverrides
-  Returns `[]*unstructured.Unstructured`

### **3. Create ManifestWork**

```go
manifestWork := &workv1.ManifestWork{
    ObjectMeta: metav1.ObjectMeta{
        Name:      fmt.Sprintf("%s-%s", revisionSet.Name, cluster.Name),
        Namespace: cluster.Name,  // Lives in cluster namespace!
        Labels: {
            "rollouts.open-cluster-management.io/revisionset": revisionSet.Name,
            "rollouts.open-cluster-management.io/cluster": cluster.Name,
            "rollouts.open-cluster-management.io/state": "Prod",
        },
    },
    Spec: workv1.ManifestWorkSpec{
        Workload: workv1.ManifestsTemplate{
            Manifests: workManifests,
        },
        ManifestConfigs: manifestConfigs,
    },
}

// Set owner reference (RevisionSet owns ManifestWork)
controllerutil.SetControllerReference(revisionSet, manifestWork, r.Scheme)
```

### **4. ManifestConfigs** (ServerSideApply)

For **each resource** in the generated manifests:

```go
manifestConfigs = append(manifestConfigs, workv1.ManifestConfigOption{
    ResourceIdentifier: workv1.ResourceIdentifier{
        Group:     "apps",
        Resource:  "Deployment",
        Namespace: "default",
        Name:      "user-placement-service",
    },
    UpdateStrategy: &workv1.UpdateStrategy{
        Type: workv1.UpdateStrategyTypeServerSideApply,
        ServerSideApply: &workv1.ServerSideApplyConfig{
            Force:        true,
            FieldManager: "ocm-rollouts",
        },
    },
})
```

**Benefits:**
- Conflict-free updates (multiple controllers can manage same resource)
- Field-level ownership (only touch fields you manage)
- Force on conflicts (override other field managers if needed)

## 📊 ManifestWork Structure

### **Example ManifestWork Created:**

```yaml
apiVersion: work.open-cluster-management.io/v1
kind: ManifestWork
metadata:
  name: user-service
  namespace: prod-us-west-1  # Cluster namespace
  labels:
    rollouts.open-cluster-management.io/revisionset: user-service-rev-1
    rollouts.open-cluster-management.io/cluster: prod-us-west-1
    rollouts.open-cluster-management.io/state: Prod
  ownerReferences:
    - apiVersion: rollouts.open-cluster-management.io/v1beta1
      kind: ManifestWorkRevisionSet
      name: user-service-rev-1
      controller: true
spec:
  workload:
    manifests:
      - apiVersion: apps/v1
        kind: Deployment
        metadata:
          name: user-placement-service
          namespace: default
        spec:
          replicas: 6  # Overridden for this cluster
          # ... rest of deployment spec
      
      - apiVersion: v1
        kind: Service
        metadata:
          name: user-placement-service
          namespace: default
        spec:
          # ... service spec
  
  manifestConfigs:
    - resourceIdentifier:
        group: apps
        resource: Deployment
        namespace: default
        name: user-placement-service
      updateStrategy:
        type: ServerSideApply
        serverSideApply:
          force: true
          fieldManager: ocm-rollouts
    
    - resourceIdentifier:
        group: ""
        resource: Service
        namespace: default
        name: user-placement-service
      updateStrategy:
        type: ServerSideApply
        serverSideApply:
          force: true
          fieldManager: ocm-rollouts
```

## 🔄 Lifecycle Management

### **Owner Reference Pattern:**

```text
ManifestWorkRevisionSet (owner)
    ↓ (owns)
ManifestWork (owned)
```

**Behavior:**
- ✅ When RevisionSet is deleted → ManifestWorks are automatically deleted
- ✅ Garbage collection handled by Kubernetes
- ✅ No orphaned ManifestWorks

### **Update Strategy:**

```go
_, err = controllerutil.CreateOrUpdate(ctx, r.Client, manifestWork, func() error {
    // Update manifests
    manifestWork.Spec.Workload.Manifests = workManifests
    manifestWork.Spec.ManifestConfigs = manifestConfigs
    return nil
})
```

**Behavior:**
- ✅ **Create** if ManifestWork doesn't exist
- ✅ **Update** if ManifestWork exists
- ✅ Idempotent (safe to call multiple times)

## 📝 Status Tracking

```go
type ManifestWorkRevisionSetStatus struct {
    AppliedClusters    []string
    ObservedGeneration int64
    Conditions         []metav1.Condition
}
```

**Updated on each reconcile:**

```yaml
status:
  appliedClusters:
    - ld-beta-cell
    - ld-cell-01
  observedGeneration: 3
  conditions:
    - type: Available
      status: "True"
      lastTransitionTime: "2025-10-15T10:00:00Z"
```

## 🎯 Key Features

| Feature | Implementation |
|---------|---------------|
| **Multi-chart support** | ✅ ChartConfigs separated at spec level |
| **Helm generation** | ✅ Uses `GenerateManifestsFromRollout` |
| **YAML validation** | ✅ Auto-fixes tabs, validates syntax |
| **ServerSideApply** | ✅ Per-resource ManifestConfig |
| **Owner references** | ✅ Automatic cleanup on delete |
| **Status tracking** | ✅ AppliedClusters + ObservedGeneration |
| **Cluster namespace** | ✅ ManifestWork in `cluster.Name` namespace |

## 🧪 Testing

### **Query ManifestWorks:**

```bash
# Get all ManifestWorks for a RevisionSet
kubectl get manifestwork -A \
  -l rollouts.open-cluster-management.io/revisionset=user-service-rev-1

# Get ManifestWork for specific cluster
kubectl get manifestwork -n ld-beta-cell \
  user-service-rev-1-prod-us-west-1 -o yaml

# Check status
kubectl get manifestworkrevisionset user-service-rev-1 \
  -o jsonpath='{.status.appliedClusters}'
```

### **Verify ServerSideApply:**

```bash
# Check field managers on target resource
kubectl get deployment user-placement-service -n default \
  --show-managed-fields

# Should see:
# - manager: ocm-rollouts
# - operation: Apply
```

## 🔍 Debug

### **Check controller logs:**

```bash
kubectl logs -n ocm-rollouts-system \
  deployment/ocm-rollouts-controller-manager \
  -f | grep "revisionset"
```

### **Common issues:**

1. **Manifests not generated:**
   - Check ChartConfigs URL is accessible
   - Verify commonValues YAML syntax
   - Check controller logs for Helm errors

2. **ManifestWork not created:**
   - Ensure cluster namespace exists
   - Check RBAC permissions
   - Verify owner reference is set

3. **Resources not applied:**
   - Check ManifestWork status in cluster namespace
   - Verify OCM work-agent is running on target cluster

## 📖 Related Docs

- [Multi-Chart Support](./multi-chart-support.md)
- [YAML Validation](./yaml-validation.md)
- [Helm Integration](./helm-integration.md)

---

**Summary**: RevisionSet controller generates Helm manifests and creates ManifestWorks with ServerSideApply for each target cluster, with automatic cleanup through owner references. 🚀
