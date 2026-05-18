# Claude Code Instructions for Multi-Cluster Rollout Operator

## CRD Type Changes

When modifying any of the following API type files:
- `api/v1beta1/manifestworkrollout_types.go`
- `api/v1beta1/manifestworkrevisionset_types.go`
- Any other `*_types.go` files in `api/`

You MUST run the following commands after making changes:

```bash
make generate   # Regenerates DeepCopy functions
make manifests  # Regenerates CRD manifests in config/crd/bases/
```

## Helm Chart Version Bump

After running `make manifests`, if CRDs are updated, you MUST also bump the Helm chart version:

1. Update `charts/ocm-rollouts/Chart.yaml`:
   - Increment the `version` field (e.g., `0.3.2` → `0.3.3`)
   - This ensures the chart is republished with updated CRDs

## Quick Reference

After editing `*_types.go`:
```bash
make generate && make manifests
```

Then update the chart version in `charts/ocm-rollouts/Chart.yaml`.

## Build and Test

```bash
# Build the project
make build

# Run tests
make test

# Run specific test package
go test ./internal/utils/revisionset/... -v
```
