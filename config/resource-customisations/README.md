# ArgoCD Resource Customizations

This directory contains ArgoCD customizations for the multi-cluster rollout operator's custom resources.

## 📋 Overview

Provides ArgoCD integration for:
- **Health Checks**: Custom health status for `ManifestWorkRollout`
- **Resource Actions**: Pause, Resume, and Promote Full actions
- **UI Customizations**: Custom labels for better visibility in ArgoCD UI

## 📁 Structure

```
resource-customisations/
├── README.md                   # This file - complete documentation
├── generate-patch.sh           # Script to generate the unified patch
├── argocd-cm-patch.yaml        # AUTO-GENERATED unified patch file
├── health/                     # Health check Lua scripts
│   └── rollout-health.lua
├── actions/                    # Action Lua scripts
│   ├── discovery.lua           # Determines available actions
│   ├── pause.lua               # Pause action implementation
│   ├── resume.lua              # Resume action implementation
│   └── promote-full.lua        # Promote full action implementation
└── ui/                         # UI customizations
    └── revisionset.yaml        # Custom labels for RevisionSet
```

## Workflow

### 1. Edit Source Files

Maintain your customizations in separate files for better organization:

- **Health checks**: `health/rollout-health.lua`
- **Actions**: `actions/*.lua`
- **UI labels**: `ui/*.yaml` files (automatically merged by generate-patch.sh)

### 2. Generate Patch

Run the generation script to create the unified ArgoCD ConfigMap patch:

```bash
cd config/resource-customisations
./generate-patch.sh
```

This will:
- Read the health check from `health/rollout-health.lua`
- Read action discovery from `actions/discovery.lua`
- Read individual actions from `actions/*.lua` (excluding discovery.lua)
- Read and merge custom labels from `ui/*.yaml` files
- Combine everything into `argocd-cm-patch.yaml` with proper formatting and deduplication

### 3. Apply to ArgoCD

Apply the generated patch to your ArgoCD installation:

```bash
kubectl patch configmap argocd-cm -n argocd --patch-file argocd-cm-patch.yaml
```

Or if using a different namespace:

```bash
kubectl patch configmap argocd-cm -n <your-argocd-namespace> --patch-file argocd-cm-patch.yaml
```

## What's Included

### Health Checks

Health check for `ManifestWorkRollout` that reports:
- **Progressing**: When rollout is in progress or waiting for spec update
- **Suspended**: When rollout is paused
- **Degraded**: When rollout has failed or is in error state
- **Healthy**: When rollout completed successfully

### Custom Actions

Three actions for `ManifestWorkRollout`:

#### 1. **Pause**
Halts the rollout progression by setting `spec.paused: true`.

**When Available:** When rollout is actively progressing (not already paused)

**Use Cases:**
- Stop deployment to investigate issues
- Prevent further cluster updates during incidents
- Hold rollout at current step

**Usage:**
```bash
# Via kubectl
kubectl patch manifestworkrollout <rollout-name> \
  --type='merge' \
  -p '{"spec":{"paused":true}}'

# Via ArgoCD UI: Click "Pause" action button
```

#### 2. **Resume**
Resumes a paused rollout by setting `spec.paused: false` and clearing pause conditions.

**When Available:** When rollout is paused or has pause conditions

**Use Cases:**
- Continue deployment after investigation
- Resume after manual validation
- Clear pause conditions and proceed

**Usage:**
```bash
# Via kubectl
kubectl patch manifestworkrollout <rollout-name> \
  --type='json' \
  -p '[{"op":"replace","path":"/spec/paused","value":false},{"op":"remove","path":"/status/pauseConditions"}]'

# Via ArgoCD UI: Click "Resume" action button
```

#### 3. **Promote Full**
Skips all remaining canary steps and deploys to all clusters immediately.

**When Available:** When rollout is progressing with remaining steps

**Use Cases:**
- Fast-track deployment after successful testing
- Emergency production deployment
- Skip remaining validation steps

**Usage:**
```bash
# Via kubectl
kubectl patch manifestworkrollout <rollout-name> \
  --type='merge' \
  -p '{"status":{"promoteFull":true},"spec":{"paused":false}}'

# Via ArgoCD UI: Click "Promote Full" action button
```

### UI Labels

Custom labels displayed in ArgoCD UI:

**For Rollout resources:**
- `rollouts.open-cluster-management.io/revision`
- `rollouts.open-cluster-management.io/prod-revision`
- `rollouts.open-cluster-management.io/stable`

**For RevisionSet resources:**
- `rollouts.open-cluster-management.io/prod-revision`
- `rollouts.open-cluster-management.io/applied-clusters`

Labels are automatically merged from `ui/*.yaml` files during patch generation.

## Benefits of This Approach

1. **Maintainability**: Edit Lua scripts separately with proper syntax highlighting
2. **Version Control**: Track changes to individual components
3. **Testing**: Test Lua logic independently before generating patch
4. **Reusability**: Share and reuse health/action scripts across resources
5. **Documentation**: Keep implementation details in source files

## Configuration

To customize the generation, edit variables in `generate-patch.sh`:

- `RESOURCE_GROUP`: API group (default: `rollouts.open-cluster-management.io`)
- `RESOURCE_KIND`: Resource kind (default: `ManifestWorkRollout`)
- `NAMESPACE`: ArgoCD namespace (default: `argocd`)
- `DEFAULT_ROLLOUT_LABELS`: Default labels for Rollout resources
- `UI_DIR`: Directory containing UI customization YAML files (default: `ui/`)

To add custom labels for a resource, create a YAML file in `ui/` directory with:
```yaml
apiVersion: v1
kind: ConfigMap
metadata:
  name: argocd-cm
  namespace: argocd
data:
  resource.customLabels: "label1, label2, label3"
```

## Quick Reference

### Generate and Apply Patch
```bash
# 1. Generate patch from source files
cd config/resource-customisations
./generate-patch.sh

# 2. Apply to ArgoCD
kubectl patch configmap argocd-cm -n argocd --patch-file argocd-cm-patch.yaml

# 3. Restart ArgoCD to pick up changes (if needed)
kubectl rollout restart deployment argocd-server -n argocd
```

### Verify Actions in ArgoCD
```bash
# Check if actions are registered
kubectl get configmap argocd-cm -n argocd -o yaml | grep -A 5 "resource.customizations.actions"

# Or check in ArgoCD UI:
# Navigate to a ManifestWorkRollout resource → Actions dropdown should show Pause/Resume/Promote Full
```

## Notes

- The `argocd-cm-patch.yaml` file is **AUTO-GENERATED**. Do not edit it directly.
- Always regenerate the patch after modifying source files.
- The script preserves all comments and formatting from source Lua files.
- Custom labels from multiple `ui/*.yaml` files are automatically merged and deduplicated.
