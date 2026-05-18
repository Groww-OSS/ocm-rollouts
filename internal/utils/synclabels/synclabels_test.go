package synclabels

import (
	"os"
	"testing"
)

func TestGetDefaultConfig(t *testing.T) {
	// Save original env and restore after test
	originalEnv := os.Getenv(EnvSyncLabels)
	defer os.Setenv(EnvSyncLabels, originalEnv)

	tests := []struct {
		name     string
		envValue string
		want     []string
	}{
		{
			name:     "no env set - returns nil",
			envValue: "",
			want:     nil,
		},
		{
			name:     "custom env set",
			envValue: "app,team,custom",
			want:     []string{"app", "team", "custom"},
		},
		{
			name:     "env with spaces",
			envValue: "app , team , env",
			want:     []string{"app", "team", "env"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			os.Setenv(EnvSyncLabels, tt.envValue)
			config := GetDefaultConfig()

			if len(config.Labels) != len(tt.want) {
				t.Errorf("GetDefaultConfig() returned %d labels, want %d", len(config.Labels), len(tt.want))
				return
			}

			for i, label := range config.Labels {
				if label != tt.want[i] {
					t.Errorf("GetDefaultConfig().Labels[%d] = %q, want %q", i, label, tt.want[i])
				}
			}
		})
	}
}

func TestParseSyncLabelsFromConfigMap(t *testing.T) {
	tests := []struct {
		name    string
		data    string
		want    []string
		wantErr bool
	}{
		{
			name:    "empty string",
			data:    "",
			want:    nil,
			wantErr: false,
		},
		{
			name:    "JSON array",
			data:    `["app", "team", "env"]`,
			want:    []string{"app", "team", "env"},
			wantErr: false,
		},
		{
			name:    "comma-separated string",
			data:    "app,team,env",
			want:    []string{"app", "team", "env"},
			wantErr: false,
		},
		{
			name:    "comma-separated with spaces",
			data:    "  app , team , env  ",
			want:    []string{"app", "team", "env"},
			wantErr: false,
		},
		{
			name:    "invalid JSON",
			data:    `["app", "team"`,
			want:    nil,
			wantErr: true,
		},
		{
			name:    "labels with slashes (argocd style) - JSON",
			data:    `["app", "argocd.argoproj.io/instance", "team"]`,
			want:    []string{"app", "argocd.argoproj.io/instance", "team"},
			wantErr: false,
		},
		{
			name:    "labels with slashes (argocd style) - comma-separated",
			data:    "app,argocd.argoproj.io/instance,team",
			want:    []string{"app", "argocd.argoproj.io/instance", "team"},
			wantErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseSyncLabelsFromConfigMap(tt.data)
			if (err != nil) != tt.wantErr {
				t.Errorf("ParseSyncLabelsFromConfigMap() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if tt.wantErr {
				return
			}

			if len(got) != len(tt.want) {
				t.Errorf("ParseSyncLabelsFromConfigMap() returned %d labels, want %d", len(got), len(tt.want))
				return
			}

			for i, label := range got {
				if label != tt.want[i] {
					t.Errorf("ParseSyncLabelsFromConfigMap()[%d] = %q, want %q", i, label, tt.want[i])
				}
			}
		})
	}
}

func TestMergeLabels(t *testing.T) {
	tests := []struct {
		name  string
		list1 []string
		list2 []string
		want  []string
	}{
		{
			name:  "no overlap",
			list1: []string{"app", "team"},
			list2: []string{"env", "tier"},
			want:  []string{"app", "team", "env", "tier"},
		},
		{
			name:  "with overlap",
			list1: []string{"app", "team", "env"},
			list2: []string{"env", "tier"},
			want:  []string{"app", "team", "env", "tier"},
		},
		{
			name:  "empty first list",
			list1: []string{},
			list2: []string{"env", "tier"},
			want:  []string{"env", "tier"},
		},
		{
			name:  "empty second list",
			list1: []string{"app", "team"},
			list2: []string{},
			want:  []string{"app", "team"},
		},
		{
			name:  "both empty",
			list1: []string{},
			list2: []string{},
			want:  []string{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := MergeLabels(tt.list1, tt.list2)

			if len(got) != len(tt.want) {
				t.Errorf("MergeLabels() returned %d labels, want %d", len(got), len(tt.want))
				return
			}

			for i, label := range got {
				if label != tt.want[i] {
					t.Errorf("MergeLabels()[%d] = %q, want %q", i, label, tt.want[i])
				}
			}
		})
	}
}

func TestExtractLabels(t *testing.T) {
	tests := []struct {
		name         string
		sourceLabels map[string]string
		labelKeys    []string
		want         map[string]string
	}{
		{
			name: "extract existing labels",
			sourceLabels: map[string]string{
				"app":  "myapp",
				"team": "platform",
				"env":  "prod",
				"tier": "backend",
			},
			labelKeys: []string{"app", "team"},
			want: map[string]string{
				"app":  "myapp",
				"team": "platform",
			},
		},
		{
			name: "extract some missing labels",
			sourceLabels: map[string]string{
				"app": "myapp",
				"env": "prod",
			},
			labelKeys: []string{"app", "team", "env"},
			want: map[string]string{
				"app": "myapp",
				"env": "prod",
			},
		},
		{
			name: "all labels missing",
			sourceLabels: map[string]string{
				"other": "value",
			},
			labelKeys: []string{"app", "team"},
			want:      nil,
		},
		{
			name:         "nil source labels",
			sourceLabels: nil,
			labelKeys:    []string{"app", "team"},
			want:         nil,
		},
		{
			name: "empty label keys",
			sourceLabels: map[string]string{
				"app": "myapp",
			},
			labelKeys: []string{},
			want:      nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ExtractLabels(tt.sourceLabels, tt.labelKeys)

			if tt.want == nil {
				if got != nil {
					t.Errorf("ExtractLabels() = %v, want nil", got)
				}
				return
			}

			if len(got) != len(tt.want) {
				t.Errorf("ExtractLabels() returned %d labels, want %d", len(got), len(tt.want))
				return
			}

			for k, v := range tt.want {
				if got[k] != v {
					t.Errorf("ExtractLabels()[%q] = %q, want %q", k, got[k], v)
				}
			}
		})
	}
}

func TestIsSystemLabel(t *testing.T) {
	tests := []struct {
		name     string
		labelKey string
		want     bool
	}{
		{
			name:     "kubernetes.io prefix",
			labelKey: "kubernetes.io/name",
			want:     true,
		},
		{
			name:     "k8s.io prefix",
			labelKey: "k8s.io/component",
			want:     true,
		},
		{
			name:     "helm.sh prefix",
			labelKey: "helm.sh/chart",
			want:     true,
		},
		{
			name:     "app.kubernetes.io prefix",
			labelKey: "app.kubernetes.io/name",
			want:     true,
		},
		{
			name:     "rollouts.open-cluster-management.io prefix",
			labelKey: "rollouts.open-cluster-management.io/revision",
			want:     true,
		},
		{
			name:     "argocd label - not system",
			labelKey: "argocd.argoproj.io/instance",
			want:     false,
		},
		{
			name:     "app label - not system",
			labelKey: "app",
			want:     false,
		},
		{
			name:     "team label - not system",
			labelKey: "team",
			want:     false,
		},
		{
			name:     "custom label - not system",
			labelKey: "my-custom-label",
			want:     false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := IsSystemLabel(tt.labelKey)
			if got != tt.want {
				t.Errorf("IsSystemLabel(%q) = %v, want %v", tt.labelKey, got, tt.want)
			}
		})
	}
}

func TestApplyLabels(t *testing.T) {
	tests := []struct {
		name   string
		target map[string]string
		labels map[string]string
		want   map[string]string
	}{
		{
			name:   "apply to nil target",
			target: nil,
			labels: map[string]string{"app": "myapp"},
			want:   map[string]string{"app": "myapp"},
		},
		{
			name:   "apply to existing target",
			target: map[string]string{"existing": "value"},
			labels: map[string]string{"app": "myapp"},
			want:   map[string]string{"existing": "value", "app": "myapp"},
		},
		{
			name:   "override existing",
			target: map[string]string{"app": "oldapp"},
			labels: map[string]string{"app": "newapp"},
			want:   map[string]string{"app": "newapp"},
		},
		{
			name:   "nil labels",
			target: map[string]string{"existing": "value"},
			labels: nil,
			want:   map[string]string{"existing": "value"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ApplyLabels(tt.target, tt.labels)

			if len(got) != len(tt.want) {
				t.Errorf("ApplyLabels() returned %d labels, want %d", len(got), len(tt.want))
				return
			}

			for k, v := range tt.want {
				if got[k] != v {
					t.Errorf("ApplyLabels()[%q] = %q, want %q", k, got[k], v)
				}
			}
		})
	}
}
