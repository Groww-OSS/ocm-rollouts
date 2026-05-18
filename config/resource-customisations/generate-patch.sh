#!/bin/bash
# Script to generate ArgoCD ConfigMap patch from separate Lua files
# This allows maintaining health checks and actions as individual files

set -e

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
OUTPUT_FILE="${SCRIPT_DIR}/argocd-cm-patch.yaml"

# Configuration
RESOURCE_GROUP="rollouts.open-cluster-management.io"
RESOURCE_KIND="ManifestWorkRollout"
NAMESPACE="argocd"

# Files
HEALTH_LUA="${SCRIPT_DIR}/health/rollout-health.lua"
ACTIONS_DIR="${SCRIPT_DIR}/actions"
UI_DIR="${SCRIPT_DIR}/ui"

# Custom labels for UI (default for rollout)
DEFAULT_ROLLOUT_LABELS="rollouts.open-cluster-management.io/revision,rollouts.open-cluster-management.io/stable"

echo "Generating ArgoCD ConfigMap patch..."

# Start the YAML file
cat > "${OUTPUT_FILE}" << 'EOF'
# Unified ArgoCD ConfigMap patch for ManifestWorkRollout and RevisionSet resources
# Includes: health checks, custom actions, and UI customLabels
# Apply with: kubectl patch configmap argocd-cm -n argocd --patch-file argocd-cm-patch.yaml
#
# This file is AUTO-GENERATED. Do not edit directly.
# Run ./generate-patch.sh to regenerate from source files.

apiVersion: v1
kind: ConfigMap
metadata:
    name: argocd-cm
    namespace: argocd
data:
EOF

# Add health check if file exists
if [ -f "${HEALTH_LUA}" ]; then
    echo "  Adding health check from ${HEALTH_LUA}..."
    echo "    # Custom resource health check for ${RESOURCE_KIND}" >> "${OUTPUT_FILE}"
    echo "    resource.customizations.health.${RESOURCE_GROUP}_${RESOURCE_KIND}: |" >> "${OUTPUT_FILE}"
    
    # Indent each line by 6 spaces
    sed 's/^/      /' "${HEALTH_LUA}" >> "${OUTPUT_FILE}"
    echo "" >> "${OUTPUT_FILE}"
fi

# Add actions if directory exists
if [ -d "${ACTIONS_DIR}" ]; then
    echo "  Adding custom actions..."
    
    # Check for discovery.lua
    DISCOVERY_LUA="${ACTIONS_DIR}/discovery.lua"
    
    if [ -f "${DISCOVERY_LUA}" ]; then
        echo "    # Custom resource actions for ${RESOURCE_KIND}" >> "${OUTPUT_FILE}"
        echo "    resource.customizations.actions.${RESOURCE_GROUP}_${RESOURCE_KIND}: |" >> "${OUTPUT_FILE}"
        echo "        # Discovery - determines which actions are available" >> "${OUTPUT_FILE}"
        echo "        discovery.lua: |" >> "${OUTPUT_FILE}"
        
        # Indent discovery.lua by 10 spaces
        sed 's/^/          /' "${DISCOVERY_LUA}" >> "${OUTPUT_FILE}"
        echo "" >> "${OUTPUT_FILE}"
        
        # Add action definitions
        echo "        # Define individual actions" >> "${OUTPUT_FILE}"
        echo "        definitions:" >> "${OUTPUT_FILE}"
        
        # Find all action files (excluding discovery.lua)
        for action_file in "${ACTIONS_DIR}"/*.lua; do
            if [ "$(basename "${action_file}")" != "discovery.lua" ]; then
                action_name=$(basename "${action_file}" .lua)
                echo "    Adding action: ${action_name}"
                
                echo "        - name: ${action_name}" >> "${OUTPUT_FILE}"
                echo "          action.lua: |" >> "${OUTPUT_FILE}"
                
                # Indent action file by 12 spaces
                sed 's/^/            /' "${action_file}" >> "${OUTPUT_FILE}"
                echo "" >> "${OUTPUT_FILE}"
            fi
        done
    fi
fi

# Add custom labels for UI
echo "  Adding custom labels for UI..."

# Collect all custom labels from UI directory
ALL_LABELS="${DEFAULT_ROLLOUT_LABELS}"

if [ -d "${UI_DIR}" ]; then
    echo "    Reading custom labels from ${UI_DIR}..."
    
    # Process each YAML file in ui directory
    for ui_file in "${UI_DIR}"/*.yaml; do
        if [ -f "${ui_file}" ]; then
            ui_name=$(basename "${ui_file}" .yaml)
            echo "      Processing ${ui_name}.yaml"
            
            # Extract labels from the YAML file
            # Look for resource.customLabels line and extract the value
            labels=$(grep -E '^[[:space:]]*resource\.customLabels:' "${ui_file}" | sed -E 's/^[[:space:]]*resource\.customLabels:[[:space:]]*"?([^"]+)"?/\1/' | tr -d '"')
            
            if [ -n "${labels}" ]; then
                # Remove spaces after commas and add to collection
                labels=$(echo "${labels}" | sed 's/, */,/g')
                ALL_LABELS="${ALL_LABELS},${labels}"
            fi
        fi
    done
fi

# Remove duplicate labels and format
ALL_LABELS=$(echo "${ALL_LABELS}" | tr ',' '\n' | sort -u | tr '\n' ',' | sed 's/,$//')

cat >> "${OUTPUT_FILE}" << EOF
    # Custom labels to display in ArgoCD UI
    # Includes labels for Rollout and RevisionSet resources
    resource.customLabels: "${ALL_LABELS}"
EOF

echo ""
echo "✓ Generated: ${OUTPUT_FILE}"
echo ""
echo "To apply the patch, run:"
echo "  kubectl patch configmap argocd-cm -n argocd --patch-file ${OUTPUT_FILE}"
