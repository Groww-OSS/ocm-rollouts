package revisionset

import (
	"testing"

	"github.com/Groww-OSS/ocm-rollouts/api/v1beta1"
	"k8s.io/apimachinery/pkg/runtime"
)

func TestRawExtensionEqual(t *testing.T) {
	tests := []struct {
		name     string
		a        *runtime.RawExtension
		b        *runtime.RawExtension
		expected bool
	}{
		{
			name:     "both nil",
			a:        nil,
			b:        nil,
			expected: true,
		},
		{
			name:     "first nil, second not nil",
			a:        nil,
			b:        &runtime.RawExtension{Raw: []byte(`{"key":"value"}`)},
			expected: false,
		},
		{
			name:     "first not nil, second nil",
			a:        &runtime.RawExtension{Raw: []byte(`{"key":"value"}`)},
			b:        nil,
			expected: false,
		},
		{
			name:     "identical JSON",
			a:        &runtime.RawExtension{Raw: []byte(`{"key":"value"}`)},
			b:        &runtime.RawExtension{Raw: []byte(`{"key":"value"}`)},
			expected: true,
		},
		{
			name:     "different JSON",
			a:        &runtime.RawExtension{Raw: []byte(`{"key":"value1"}`)},
			b:        &runtime.RawExtension{Raw: []byte(`{"key":"value2"}`)},
			expected: false,
		},
		{
			name:     "empty raw bytes",
			a:        &runtime.RawExtension{Raw: []byte{}},
			b:        &runtime.RawExtension{Raw: []byte{}},
			expected: true,
		},
		{
			name:     "one empty, one with data",
			a:        &runtime.RawExtension{Raw: []byte{}},
			b:        &runtime.RawExtension{Raw: []byte(`{"key":"value"}`)},
			expected: false,
		},
		{
			name: "complex nested JSON identical",
			a: &runtime.RawExtension{Raw: []byte(`{
				"image": {
					"repository": "myapp",
					"tag": "v1.0.0"
				},
				"replicaCount": 3
			}`)},
			b: &runtime.RawExtension{Raw: []byte(`{
				"image": {
					"repository": "myapp",
					"tag": "v1.0.0"
				},
				"replicaCount": 3
			}`)},
			expected: true,
		},
		{
			name: "complex nested JSON with re ordered keys",
			a: &runtime.RawExtension{Raw: []byte(`{
			"replicaCount": 3,
			"image": {
				"repository": "myapp",
				"tag": "v1.0.0"
			}
		}`)},
			b: &runtime.RawExtension{Raw: []byte(`{
				"image": {
					"repository": "myapp",
					"tag": "v1.0.0"
				},
				"replicaCount": 3
			}`)},
			expected: true,
		},
		{
			name: "complex nested JSON different",
			a: &runtime.RawExtension{Raw: []byte(`{
				"image": {
					"repository": "myapp",
					"tag": "v1.0.0"
				},
				"replicaCount": 3
			}`)},
			b: &runtime.RawExtension{Raw: []byte(`{
				"image": {
					"repository": "myapp",
					"tag": "v2.0.0"
				},
				"replicaCount": 3
			}`)},
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := rawExtensionEqual(tt.a, tt.b)
			if result != tt.expected {
				t.Errorf("rawExtensionEqual() = %v, expected %v", result, tt.expected)
				if tt.a != nil && tt.b != nil {
					t.Errorf("  a.Raw: %s", string(tt.a.Raw))
					t.Errorf("  b.Raw: %s", string(tt.b.Raw))
				}
			}
		})
	}
}

func TestClusterOverridesEqual(t *testing.T) {
	tests := []struct {
		name     string
		a        map[string]runtime.RawExtension
		b        map[string]runtime.RawExtension
		expected bool
	}{
		{
			name:     "both nil",
			a:        nil,
			b:        nil,
			expected: true,
		},
		{
			name:     "both empty",
			a:        map[string]runtime.RawExtension{},
			b:        map[string]runtime.RawExtension{},
			expected: true,
		},
		{
			name: "identical single override",
			a: map[string]runtime.RawExtension{
				"cluster-1": {Raw: []byte(`{"replicaCount":3}`)},
			},
			b: map[string]runtime.RawExtension{
				"cluster-1": {Raw: []byte(`{"replicaCount":3}`)},
			},
			expected: true,
		},
		{
			name: "identical multiple overrides",
			a: map[string]runtime.RawExtension{
				"cluster-1": {Raw: []byte(`{"replicaCount":3}`)},
				"cluster-2": {Raw: []byte(`{"replicaCount":5}`)},
			},
			b: map[string]runtime.RawExtension{
				"cluster-1": {Raw: []byte(`{"replicaCount":3}`)},
				"cluster-2": {Raw: []byte(`{"replicaCount":5}`)},
			},
			expected: true,
		},
		{
			name: "different lengths",
			a: map[string]runtime.RawExtension{
				"cluster-1": {Raw: []byte(`{"replicaCount":3}`)},
			},
			b: map[string]runtime.RawExtension{
				"cluster-1": {Raw: []byte(`{"replicaCount":3}`)},
				"cluster-2": {Raw: []byte(`{"replicaCount":5}`)},
			},
			expected: false,
		},
		{
			name: "different cluster names",
			a: map[string]runtime.RawExtension{
				"cluster-1": {Raw: []byte(`{"replicaCount":3}`)},
			},
			b: map[string]runtime.RawExtension{
				"cluster-2": {Raw: []byte(`{"replicaCount":3}`)},
			},
			expected: false,
		},
		{
			name: "same clusters, different values",
			a: map[string]runtime.RawExtension{
				"cluster-1": {Raw: []byte(`{"replicaCount":3}`)},
			},
			b: map[string]runtime.RawExtension{
				"cluster-1": {Raw: []byte(`{"replicaCount":5}`)},
			},
			expected: false,
		},
		{
			name: "complex overrides identical",
			a: map[string]runtime.RawExtension{
				"beta-cluster": {Raw: []byte(`{
					"replicaCount": 1,
					"resources": {
						"limits": {"cpu": "100m"}
					}
				}`)},
				"prod-cluster": {Raw: []byte(`{
					"replicaCount": 10,
					"resources": {
						"limits": {"cpu": "1000m"}
					}
				}`)},
			},
			b: map[string]runtime.RawExtension{
				"beta-cluster": {Raw: []byte(`{
					"replicaCount": 1,
					"resources": {
						"limits": {"cpu": "100m"}
					}
				}`)},
				"prod-cluster": {Raw: []byte(`{
					"replicaCount": 10,
					"resources": {
						"limits": {"cpu": "1000m"}
					}
				}`)},
			},
			expected: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := commonValuesMapEqual(tt.a, tt.b)
			if result != tt.expected {
				t.Errorf("commonValuesMapEqual() = %v, expected %v", result, tt.expected)
			}
		})
	}
}

func TestHelmConfigsEqualIgnoreHash(t *testing.T) {
	tests := []struct {
		name                     string
		liveRS                   *v1beta1.ManifestWorkRevisionSet
		desiredChartYaml         runtime.RawExtension
		desiredHelmValues        v1beta1.HelmValues
		desiredReleaseConfig     *v1beta1.ReleaseConfig
		desiredConfigMapChecksum string
		expected                 bool
	}{
		{
			name:     "liveRS nil",
			liveRS:   nil,
			expected: false,
		},
		{
			name: "identical chartYaml and values",
			liveRS: &v1beta1.ManifestWorkRevisionSet{
				Spec: v1beta1.ManifestWorkRevisionSetSpec{
					ChartYaml: runtime.RawExtension{Raw: []byte(`{"apiVersion":"v2","name":"myapp","version":"1.0.0"}`)},
					HelmValues: v1beta1.HelmValues{
						CommonValues: map[string]runtime.RawExtension{
							"myapp": {Raw: []byte(`{"replicaCount":3}`)},
						},
						ClusterOverrides: map[string]map[string]runtime.RawExtension{
							"cluster-1": {
								"myapp": {Raw: []byte(`{"replicaCount":5}`)},
							},
						},
					},
				},
			},
			desiredChartYaml: runtime.RawExtension{Raw: []byte(`{"apiVersion":"v2","name":"myapp","version":"1.0.0"}`)},
			desiredHelmValues: v1beta1.HelmValues{
				CommonValues: map[string]runtime.RawExtension{
					"myapp": {Raw: []byte(`{"replicaCount":3}`)},
				},
				ClusterOverrides: map[string]map[string]runtime.RawExtension{
					"cluster-1": {
						"myapp": {Raw: []byte(`{"replicaCount":5}`)},
					},
				},
			},
			desiredReleaseConfig: nil,
			expected:             true,
		},
		{
			name: "different chart version in chartYaml",
			liveRS: &v1beta1.ManifestWorkRevisionSet{
				Spec: v1beta1.ManifestWorkRevisionSetSpec{
					ChartYaml: runtime.RawExtension{Raw: []byte(`{"apiVersion":"v2","name":"myapp","version":"1.0.0"}`)},
					HelmValues: v1beta1.HelmValues{
						CommonValues: map[string]runtime.RawExtension{
							"myapp": {Raw: []byte(`{"replicaCount":3}`)},
						},
					},
				},
			},
			desiredChartYaml: runtime.RawExtension{Raw: []byte(`{"apiVersion":"v2","name":"myapp","version":"2.0.0"}`)},
			desiredHelmValues: v1beta1.HelmValues{
				CommonValues: map[string]runtime.RawExtension{
					"myapp": {Raw: []byte(`{"replicaCount":3}`)},
				},
			},
			desiredReleaseConfig: nil,
			expected:             false,
		},
		{
			name: "different common values",
			liveRS: &v1beta1.ManifestWorkRevisionSet{
				Spec: v1beta1.ManifestWorkRevisionSetSpec{
					ChartYaml: runtime.RawExtension{Raw: []byte(`{"apiVersion":"v2","name":"myapp","version":"1.0.0"}`)},
					HelmValues: v1beta1.HelmValues{
						CommonValues: map[string]runtime.RawExtension{
							"myapp": {Raw: []byte(`{"replicaCount":3}`)},
						},
					},
				},
			},
			desiredChartYaml: runtime.RawExtension{Raw: []byte(`{"apiVersion":"v2","name":"myapp","version":"1.0.0"}`)},
			desiredHelmValues: v1beta1.HelmValues{
				CommonValues: map[string]runtime.RawExtension{
					"myapp": {Raw: []byte(`{"replicaCount":5}`)},
				},
			},
			desiredReleaseConfig: nil,
			expected:             false,
		},
		{
			name: "identical with releaseConfig",
			liveRS: &v1beta1.ManifestWorkRevisionSet{
				Spec: v1beta1.ManifestWorkRevisionSetSpec{
					ChartYaml: runtime.RawExtension{Raw: []byte(`{"apiVersion":"v2","name":"myapp","version":"1.0.0"}`)},
					HelmValues: v1beta1.HelmValues{
						CommonValues: map[string]runtime.RawExtension{
							"myapp": {Raw: []byte(`{"replicaCount":3}`)},
						},
					},
					ReleaseConfig: &v1beta1.ReleaseConfig{
						ReleaseName:      "my-release",
						ReleaseNamespace: "my-namespace",
					},
				},
			},
			desiredChartYaml: runtime.RawExtension{Raw: []byte(`{"apiVersion":"v2","name":"myapp","version":"1.0.0"}`)},
			desiredHelmValues: v1beta1.HelmValues{
				CommonValues: map[string]runtime.RawExtension{
					"myapp": {Raw: []byte(`{"replicaCount":3}`)},
				},
			},
			desiredReleaseConfig: &v1beta1.ReleaseConfig{
				ReleaseName:      "my-release",
				ReleaseNamespace: "my-namespace",
			},
			expected: true,
		},
		{
			name: "different releaseName",
			liveRS: &v1beta1.ManifestWorkRevisionSet{
				Spec: v1beta1.ManifestWorkRevisionSetSpec{
					ChartYaml: runtime.RawExtension{Raw: []byte(`{"apiVersion":"v2","name":"myapp","version":"1.0.0"}`)},
					HelmValues: v1beta1.HelmValues{
						CommonValues: map[string]runtime.RawExtension{
							"myapp": {Raw: []byte(`{"replicaCount":3}`)},
						},
					},
					ReleaseConfig: &v1beta1.ReleaseConfig{
						ReleaseName:      "my-release",
						ReleaseNamespace: "my-namespace",
					},
				},
			},
			desiredChartYaml: runtime.RawExtension{Raw: []byte(`{"apiVersion":"v2","name":"myapp","version":"1.0.0"}`)},
			desiredHelmValues: v1beta1.HelmValues{
				CommonValues: map[string]runtime.RawExtension{
					"myapp": {Raw: []byte(`{"replicaCount":3}`)},
				},
			},
			desiredReleaseConfig: &v1beta1.ReleaseConfig{
				ReleaseName:      "different-release",
				ReleaseNamespace: "my-namespace",
			},
			expected: false,
		},
		{
			name: "different releaseNamespace",
			liveRS: &v1beta1.ManifestWorkRevisionSet{
				Spec: v1beta1.ManifestWorkRevisionSetSpec{
					ChartYaml: runtime.RawExtension{Raw: []byte(`{"apiVersion":"v2","name":"myapp","version":"1.0.0"}`)},
					HelmValues: v1beta1.HelmValues{
						CommonValues: map[string]runtime.RawExtension{
							"myapp": {Raw: []byte(`{"replicaCount":3}`)},
						},
					},
					ReleaseConfig: &v1beta1.ReleaseConfig{
						ReleaseName:      "my-release",
						ReleaseNamespace: "my-namespace",
					},
				},
			},
			desiredChartYaml: runtime.RawExtension{Raw: []byte(`{"apiVersion":"v2","name":"myapp","version":"1.0.0"}`)},
			desiredHelmValues: v1beta1.HelmValues{
				CommonValues: map[string]runtime.RawExtension{
					"myapp": {Raw: []byte(`{"replicaCount":3}`)},
				},
			},
			desiredReleaseConfig: &v1beta1.ReleaseConfig{
				ReleaseName:      "my-release",
				ReleaseNamespace: "different-namespace",
			},
			expected: false,
		},
		{
			name: "liveRS has releaseConfig but desired is nil",
			liveRS: &v1beta1.ManifestWorkRevisionSet{
				Spec: v1beta1.ManifestWorkRevisionSetSpec{
					ChartYaml: runtime.RawExtension{Raw: []byte(`{"apiVersion":"v2","name":"myapp","version":"1.0.0"}`)},
					HelmValues: v1beta1.HelmValues{
						CommonValues: map[string]runtime.RawExtension{
							"myapp": {Raw: []byte(`{"replicaCount":3}`)},
						},
					},
					ReleaseConfig: &v1beta1.ReleaseConfig{
						ReleaseName:      "my-release",
						ReleaseNamespace: "my-namespace",
					},
				},
			},
			desiredChartYaml: runtime.RawExtension{Raw: []byte(`{"apiVersion":"v2","name":"myapp","version":"1.0.0"}`)},
			desiredHelmValues: v1beta1.HelmValues{
				CommonValues: map[string]runtime.RawExtension{
					"myapp": {Raw: []byte(`{"replicaCount":3}`)},
				},
			},
			desiredReleaseConfig: nil,
			expected:             false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := HelmConfigsEqualIgnoreHash(tt.liveRS, tt.desiredChartYaml, tt.desiredHelmValues, tt.desiredReleaseConfig, tt.desiredConfigMapChecksum)
			if result != tt.expected {
				t.Errorf("HelmConfigsEqualIgnoreHash() = %v, expected %v", result, tt.expected)
			}
		})
	}
}
