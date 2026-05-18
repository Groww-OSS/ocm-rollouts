package mwutil

import (
	"os"
	"testing"
)

func TestKindToResource(t *testing.T) {
	// Save original map and restore after test
	originalMap := kindToResourceMap
	defer func() { kindToResourceMap = originalMap }()

	// Reset to empty map for testing defaults
	kindToResourceMap = make(map[string]string)

	tests := []struct {
		name     string
		kind     string
		expected string
	}{
		// Regular plurals (fallback)
		{name: "Deployment", kind: "Deployment", expected: "deployments"},
		{name: "Service", kind: "Service", expected: "services"},
		{name: "ConfigMap", kind: "ConfigMap", expected: "configmaps"},
		{name: "Secret", kind: "Secret", expected: "secrets"},
		{name: "Pod", kind: "Pod", expected: "pods"},
		{name: "ReplicaSet", kind: "ReplicaSet", expected: "replicasets"},
		{name: "StatefulSet", kind: "StatefulSet", expected: "statefulsets"},
		{name: "DaemonSet", kind: "DaemonSet", expected: "daemonsets"},
		{name: "Job", kind: "Job", expected: "jobs"},
		{name: "CronJob", kind: "CronJob", expected: "cronjobs"},

		// Irregular plurals (from defaultIrregularPlurals)
		{name: "Ingress", kind: "Ingress", expected: "ingresses"},
		{name: "IngressClass", kind: "IngressClass", expected: "ingressclasses"},
		{name: "NetworkPolicy", kind: "NetworkPolicy", expected: "networkpolicies"},
		{name: "PodSecurityPolicy", kind: "PodSecurityPolicy", expected: "podsecuritypolicies"},
		{name: "StorageClass", kind: "StorageClass", expected: "storageclasses"},
		{name: "RuntimeClass", kind: "RuntimeClass", expected: "runtimeclasses"},
		{name: "PriorityClass", kind: "PriorityClass", expected: "priorityclasses"},
		{name: "Endpoints", kind: "Endpoints", expected: "endpoints"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := kindToResource(tt.kind)
			if result != tt.expected {
				t.Errorf("kindToResource(%q) = %q, want %q", tt.kind, result, tt.expected)
			}
		})
	}
}

func TestKindToResource_EnvVarOverride(t *testing.T) {
	// Save original map and restore after test
	originalMap := kindToResourceMap
	defer func() { kindToResourceMap = originalMap }()

	// Set custom mapping that overrides default
	kindToResourceMap = map[string]string{
		"Ingress":    "custom-ingresses",
		"MyCustomCR": "mycustomcrs",
	}

	tests := []struct {
		name     string
		kind     string
		expected string
	}{
		{name: "EnvVar override for Ingress", kind: "Ingress", expected: "custom-ingresses"},
		{name: "EnvVar custom CR", kind: "MyCustomCR", expected: "mycustomcrs"},
		{name: "Default irregular still works", kind: "NetworkPolicy", expected: "networkpolicies"},
		{name: "Fallback still works", kind: "Deployment", expected: "deployments"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := kindToResource(tt.kind)
			if result != tt.expected {
				t.Errorf("kindToResource(%q) = %q, want %q", tt.kind, result, tt.expected)
			}
		})
	}
}

func TestParseKindToResourceMap(t *testing.T) {
	tests := []struct {
		name     string
		envValue string
		expected map[string]string
	}{
		{
			name:     "empty string",
			envValue: "",
			expected: map[string]string{},
		},
		{
			name:     "single mapping",
			envValue: "Deployment=deployments",
			expected: map[string]string{"Deployment": "deployments"},
		},
		{
			name:     "multiple mappings",
			envValue: "Deployment=deployments,Service=services,Ingress=ingresses",
			expected: map[string]string{
				"Deployment": "deployments",
				"Service":    "services",
				"Ingress":    "ingresses",
			},
		},
		{
			name:     "with spaces",
			envValue: " Deployment = deployments , Service = services ",
			expected: map[string]string{
				"Deployment": "deployments",
				"Service":    "services",
			},
		},
		{
			name:     "invalid entry ignored",
			envValue: "Deployment=deployments,invalid,Service=services",
			expected: map[string]string{
				"Deployment": "deployments",
				"Service":    "services",
			},
		},
		{
			name:     "empty key ignored",
			envValue: "=deployments,Service=services",
			expected: map[string]string{
				"Service": "services",
			},
		},
		{
			name:     "empty value ignored",
			envValue: "Deployment=,Service=services",
			expected: map[string]string{
				"Service": "services",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := parseKindToResourceMap(tt.envValue)
			if len(result) != len(tt.expected) {
				t.Errorf("parseKindToResourceMap(%q) returned %d entries, want %d", tt.envValue, len(result), len(tt.expected))
				return
			}
			for k, v := range tt.expected {
				if result[k] != v {
					t.Errorf("parseKindToResourceMap(%q)[%q] = %q, want %q", tt.envValue, k, result[k], v)
				}
			}
		})
	}
}

func TestKindToResourceMapEnvVar(t *testing.T) {
	// Save original state
	originalMap := kindToResourceMap
	originalEnv := os.Getenv(KindToResourceMapEnvVar)
	defer func() {
		kindToResourceMap = originalMap
		os.Setenv(KindToResourceMapEnvVar, originalEnv)
	}()

	// Set env var and reinitialize
	os.Setenv(KindToResourceMapEnvVar, "CustomKind=customkinds")
	kindToResourceMap = parseKindToResourceMap(os.Getenv(KindToResourceMapEnvVar))

	result := kindToResource("CustomKind")
	if result != "customkinds" {
		t.Errorf("kindToResource(\"CustomKind\") = %q, want \"customkinds\"", result)
	}
}
