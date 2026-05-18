/*
Package synclabels provides utilities for syncing labels from Rollout to RevisionSet
to ManifestWork manifests.

Label syncing allows specified labels from the Rollout resource to be propagated through
the chain: Rollout -> RevisionSet -> ManifestWork (actual Kubernetes manifests).

Configuration (override hierarchy - highest priority wins):
 1. Per-app ConfigMap: "syncLabels" key in the multi-cluster-config ConfigMap
    If present, completely overrides the ENV value
 2. SYNC_LABELS env variable: comma-separated list of label keys (operator-wide default)
    Used only if ConfigMap doesn't specify syncLabels

If neither is configured, no labels are synced.
*/
package synclabels

import (
	"encoding/json"
	"maps"
	"os"
	"strings"
)

const (
	// EnvSyncLabels is the environment variable for default sync labels
	EnvSyncLabels = "SYNC_LABELS"

	// ConfigMapKeySyncLabels is the key for syncLabels in the multi-cluster-config ConfigMap
	ConfigMapKeySyncLabels = "syncLabels"
)

// Config holds the label syncing configuration
type Config struct {
	// Labels is the list of label keys to sync
	Labels []string
}

// GetDefaultConfig returns the sync labels configuration from the environment variable.
// If ENV is not set, returns nil (no labels to sync).
func GetDefaultConfig() *Config {
	labelsStr := os.Getenv(EnvSyncLabels)
	if labelsStr == "" {
		return &Config{
			Labels: nil,
		}
	}

	labels := parseLabelsString(labelsStr)
	return &Config{
		Labels: labels,
	}
}

// parseLabelsString parses a comma-separated string of label keys
func parseLabelsString(s string) []string {
	if s == "" {
		return nil
	}

	parts := strings.Split(s, ",")
	labels := make([]string, 0, len(parts))
	for _, part := range parts {
		trimmed := strings.TrimSpace(part)
		if trimmed != "" {
			labels = append(labels, trimmed)
		}
	}
	return labels
}

// ParseSyncLabelsFromConfigMap parses the syncLabels field from ConfigMap data
// The field can be either:
// - A JSON array of strings: ["label1", "label2"]
// - A comma-separated string: "label1,label2"
func ParseSyncLabelsFromConfigMap(data string) ([]string, error) {
	if data == "" {
		return nil, nil
	}

	// Try to parse as JSON array first
	data = strings.TrimSpace(data)
	if strings.HasPrefix(data, "[") {
		var labels []string
		if err := json.Unmarshal([]byte(data), &labels); err != nil {
			return nil, err
		}
		return labels, nil
	}

	// Fall back to comma-separated string
	return parseLabelsString(data), nil
}

// MergeLabels merges two label lists, returning a unique set
// Deprecated: Use override hierarchy instead (ConfigMap overrides ENV)
func MergeLabels(list1, list2 []string) []string {
	seen := make(map[string]bool)
	result := make([]string, 0, len(list1)+len(list2))

	for _, label := range list1 {
		if !seen[label] {
			seen[label] = true
			result = append(result, label)
		}
	}

	for _, label := range list2 {
		if !seen[label] {
			seen[label] = true
			result = append(result, label)
		}
	}

	return result
}

// SystemLabelPrefixes are label prefixes that should not be copied between resources
// These are Kubernetes internal labels or controller-specific labels
var SystemLabelPrefixes = []string{
	"kubernetes.io/",
	"k8s.io/",
	"helm.sh/",
	"app.kubernetes.io/",
	"rollouts.open-cluster-management.io/", // Our internal labels (helm-configs-hash, revision, etc.)
}

// IsSystemLabel checks if a label key is a system/internal label that should not be synced
func IsSystemLabel(key string) bool {
	for _, prefix := range SystemLabelPrefixes {
		if strings.HasPrefix(key, prefix) {
			return true
		}
	}
	return false
}

// ExtractLabels extracts the specified label keys from a source labels map
// Returns a new map containing only the specified keys that exist in the source
func ExtractLabels(sourceLabels map[string]string, labelKeys []string) map[string]string {
	if sourceLabels == nil || len(labelKeys) == 0 {
		return nil
	}

	result := make(map[string]string)
	for _, key := range labelKeys {
		if value, exists := sourceLabels[key]; exists {
			result[key] = value
		}
	}

	if len(result) == 0 {
		return nil
	}
	return result
}

// ApplyLabels applies a set of labels to a target labels map
// If target is nil, a new map is created
// Returns the modified target map
func ApplyLabels(target map[string]string, labels map[string]string) map[string]string {
	if labels == nil {
		return target
	}

	if target == nil {
		target = make(map[string]string)
	}

	// Copy labels to target using maps.Copy
	maps.Copy(target, labels)

	return target
}
