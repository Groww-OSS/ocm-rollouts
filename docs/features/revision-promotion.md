# RevisionSet Promotion: Beta to Prod

## Overview

RevisionSets use a two-tier revision tracking system to distinguish between beta testing and production deployments.

## Revision Tracking

### Annotations

- `rollouts.open-cluster-management.io/revision`: Tracks revisions (e.g., "1", "2", "3")
- `rollouts.open-cluster-management.io/prod-revision`: Only set when promoted to Prod (absent for Beta RevisionSets)

### States

- **Beta**: Initial testing phase - only beta clusters
- **Prod**: Production phase - contains at least one Prod cluster

## Promotion Logic

### When Does Promotion Happen?

A RevisionSet is automatically promoted from **Beta** to **Prod** when:

1. Current state is `Beta`
2. At least one `Prod` type cluster is added to `TargetClusters`

### Promotion Process

```go
// 1. Check if promotion is needed
if needsPromotion(rs, newClusters) {
    // 2. Calculate next prod revision
    nextProdRev = maxProdRevision(allRSs) + 1
    
    // 3. Update state
    rs.Spec.State = Prod
    
    // 4. Add prod-revision annotation
    rs.Annotations["rollouts.open-cluster-management.io/prod-revision"] = fmt.Sprintf("%d", nextProdRev)
    
    // 5. Keep revision unchanged
}
```

## Example Flow

### Scenario: Progressive Rollout from Beta to Production

#### Initial State
```yaml
# No RevisionSets exist yet
allRSs: []
```

#### Step 1: Create RevisionSet (Beta)
```yaml
apiVersion: rollouts.open-cluster-management.io/v1beta1
kind: ManifestWorkRevisionSet
metadata:
  name: my-app-abc123
  annotations:
    rollouts.open-cluster-management.io/revision: "1"
    # NO prod-revision yet
spec:
  state: Beta
  targetClusters: []  # Empty initially
```

**Revisions:** revision=1, prod=N/A

#### Step 2: Add Beta Cluster
```yaml
spec:
  state: Beta  # Still Beta
  targetClusters:
    - name: beta-us-west
      type: Beta
```

**Annotations:**
```yaml
rollouts.open-cluster-management.io/revision: "1"
# NO prod-revision - still Beta
```

**Revisions:** revision=1, prod=N/A

#### Step 3: Add First Prod Cluster (PROMOTION TRIGGERED!)

When we update `TargetClusters` to include a Prod cluster:

```yaml
spec:
  state: Beta  # Before update
  targetClusters:
    - name: beta-us-west
      type: Beta
    - name: prod-us-west  # ← Prod cluster added!
      type: Prod
```

**Promotion Logic Executes:**

1. **Check:** `needsPromotion()` returns `true` (has Prod cluster)
2. **Calculate:** `maxProdRevision(allRSs)` = 0 (no Prod RevisionSets exist)
3. **Next Prod Rev:** 0 + 1 = **1**
4. **Update:**

```yaml
metadata:
  annotations:
    rollouts.open-cluster-management.io/revision: "1"  # Unchanged
    rollouts.open-cluster-management.io/prod-revision: "1"  # ← NEW!
spec:
  state: Prod  # ← Promoted!
  targetClusters:
    - name: beta-us-west
      type: Beta
    - name: prod-us-west
      type: Prod
```

**Revisions:** revision=1, prod=1

#### Step 4: Add More Prod Clusters (No Promotion)

```yaml
spec:
  state: Prod  # Already Prod, no promotion needed
  targetClusters:
    - name: beta-us-west
      type: Beta
    - name: prod-us-west
      type: Prod
    - name: prod-us-east  # Additional Prod cluster
      type: Prod
```

**Annotations:** (Unchanged)
```yaml
rollouts.open-cluster-management.io/revision: "1"
rollouts.open-cluster-management.io/prod-revision: "1"
```

**Revisions:** revision=1, prod=1

#### Step 5: New Deployment (New RevisionSet)

User updates Helm chart version → new RevisionSet created:

```yaml
apiVersion: rollouts.open-cluster-management.io/v1beta1
kind: ManifestWorkRevisionSet
metadata:
  name: my-app-def456
  annotations:
    rollouts.open-cluster-management.io/revision: "2"  # Incremented
    # NO prod-revision yet
spec:
  state: Beta  # Starts in Beta
  targetClusters: []
```

**Revisions:** revision=2, prod=N/A

#### Step 6: Rollout to Beta Then Prod

Beta deployment:
```yaml
spec:
  state: Beta
  targetClusters:
    - name: beta-us-west
      type: Beta
```

When Prod cluster added → **Promotion triggered again:**

```yaml
maxProdRevision(allRSs) = 1  # From previous RevisionSet
nextProdRev = 1 + 1 = 2       # Incremented!
```

Result:
```yaml
metadata:
  annotations:
    rollouts.open-cluster-management.io/revision: "2"
    rollouts.open-cluster-management.io/prod-revision: "2"  # ← NEW!
spec:
  state: Prod  # ← Promoted!
  targetClusters:
    - name: beta-us-west
      type: Beta
    - name: prod-us-west
      type: Prod
```

**Revisions:** revision=2, prod=2

## Summary Table

| Step | Action | State | Beta Rev | Prod Rev | Notes |
|------|--------|-------|----------|----------|-------|
| 1 | Create RS | Beta | 1 | - | Initial creation |
| 2 | Add Beta cluster | Beta | 1 | - | No promotion |
| 3 | Add Prod cluster | **Prod** | 1 | **1** | **Promoted!** |
| 4 | Add more Prod | Prod | 1 | 1 | No change |
| 5 | New RS created | Beta | 2 | - | New deployment |
| 6 | Add Prod cluster | **Prod** | 2 | **2** | **Promoted!** |

## Key Rules

### ✅ Promotion Rules

1. **State Check:** Only promote if current state is `Beta`
2. **Cluster Type Check:** Promotion triggered by **any** Prod cluster
3. **Revision Calculation:** `prod-revision = maxProdRevision(allRSs) + 1`
4. **Beta Revision:** Unchanged during promotion (set at creation)

### ⚠️ Important Notes

- **One-way transition:** Beta → Prod (cannot go back)
- **Idempotent:** Adding more Prod clusters doesn't re-promote
- **Atomic:** State change and annotation update happen together
- **Revision independence:** revision and prod-revision increment separately

## Code Implementation

### Location
`internal/controller/rollout.go`

### Key Functions

#### `needsPromotion()`
```go
// Checks if promotion is needed
func (c *rolloutContext) needsPromotion(
    rs *v1beta1.ManifestWorkRevisionSet, 
    clusters []v1beta1.GwCluster,
) bool {
    // Only promote Beta RevisionSets
    if rs.Spec.State != v1beta1.RevisionSetStateBeta {
        return false
    }
    
    // Check for any Prod clusters
    for _, cluster := range clusters {
        if cluster.Type == v1beta1.ProdCluster {
            return true
        }
    }
    
    return false
}
```

#### `promoteRevisionSetToProd()`
```go
// Promotes RevisionSet from Beta to Prod
func (c *rolloutContext) promoteRevisionSetToProd(
    ctx context.Context, 
    rs *v1beta1.ManifestWorkRevisionSet,
) error {
    // Calculate next prod revision
    maxProdRev := revisionsetutil.MaxProdRevision(c.allRSs)
    nextProdRev := maxProdRev + 1
    
    // Update state
    rs.Spec.State = v1beta1.RevisionSetStateProd
    
    // Add prod-revision annotation
    rs.Annotations[v1beta1.ProdRevisionAnnotation] = 
        fmt.Sprintf("%d", nextProdRev)
    
    // Persist changes
    return c.Client.Update(ctx, rs)
}
```

### Integration Point

In `reconcileRevisionSets()`:

```go
// Update newRs with desired clusters
newRsCopy := c.newRs.DeepCopy()
newRsCopy.Spec.TargetClusters = desiredNewRsClusters

// Check if promotion is needed
if c.needsPromotion(newRsCopy, desiredNewRsClusters) {
    // Promote to Prod with proper revision tracking
    if err := c.promoteRevisionSetToProd(ctx, newRsCopy); err != nil {
        return false, err
    }
} else {
    // Just update clusters
    if err := c.Client.Update(ctx, newRsCopy); err != nil {
        return false, err
    }
}
```

## Querying RevisionSets

### Get all Prod RevisionSets
```bash
kubectl get manifestworkrevisionset \
  -l 'rollouts.open-cluster-management.io/rollout=my-app' \
  -o jsonpath='{.items[?(@.spec.state=="Prod")].metadata.name}'
```

### Get max prod revision
```bash
kubectl get manifestworkrevisionset \
  -o jsonpath='{.items[*].metadata.annotations.rollout\.groww\.in/prod-revision}' \
  | tr ' ' '\n' | sort -n | tail -1
```

### Get Beta RevisionSets (not yet promoted)
```bash
kubectl get manifestworkrevisionset \
  -l 'rollouts.open-cluster-management.io/rollout=my-app' \
  -o jsonpath='{.items[?(@.spec.state=="Beta")].metadata.name}'
```

## Benefits

### 1. Clear State Tracking
- Easy to distinguish beta testing from production deployments
- Follows Kubernetes ReplicaSet annotation pattern

### 2. Independent Revision Histories
- Beta revisions track all deployments
- Prod revisions only track production promotions
- Separate history limits for each

### 3. Rollback Support
- Can rollback to previous Prod revision
- Beta revisions help understand deployment history
- Prod revisions ensure safe production rollbacks

### 4. Compliance & Auditing
- Clear record of when deployment reached production
- Separate versioning for beta vs prod
- Easy to query production deployment history

## Troubleshooting

### RevisionSet stuck in Beta with Prod clusters

**Symptom:** RevisionSet has Prod clusters but state is still Beta

**Cause:** Bug in promotion logic (fixed)

**Solution:** Manually promote:
```bash
kubectl patch manifestworkrevisionset <name> \
  --type='merge' -p '{"spec":{"state":"Prod"}}'

# Add prod-revision annotation
NEXT_REV=$(($(kubectl get manifestworkrevisionset \
  -o jsonpath='{.items[*].metadata.annotations.rollouts\.open-cluster-management\.io/prod-revision}' \
  | tr ' ' '\n' | sort -n | tail -1) + 1))

kubectl annotate manifestworkrevisionset <name> \
  rollouts.open-cluster-management.io/prod-revision="$NEXT_REV"
```

### Duplicate prod revisions

**Symptom:** Multiple RevisionSets with same prod-revision

**Cause:** Race condition during promotion

**Prevention:** Operator uses optimistic locking (resource version)

## References

- [RevisionSet Types](../api/v1beta1/manifestworkrevisionset_types.go)
- [Revision Utilities](../internal/utils/revisionset/revisionset.go)
- [Enum Types](../api/v1beta1/enum_types.go)
