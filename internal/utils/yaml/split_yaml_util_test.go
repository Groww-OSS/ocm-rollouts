package yamlutils

import (
	"fmt"
	"testing"
)

func TestSplitYAML(t *testing.T) {
	tests := []struct {
		name          string
		yamlData      string
		expectedCount int
		expectError   bool
	}{
		{
			name: "single document",
			yamlData: `
apiVersion: v1
kind: ConfigMap
metadata:
  name: test-config
  namespace: default
data:
  key: value
`,
			expectedCount: 1,
			expectError:   false,
		},
		{
			name: "multiple documents",
			yamlData: `
apiVersion: v1
kind: ConfigMap
metadata:
  name: test-config
---
apiVersion: v1
kind: Service
metadata:
  name: test-service
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: test-deployment
`,
			expectedCount: 3,
			expectError:   false,
		},
		{
			name: "empty document in between",
			yamlData: `
apiVersion: v1
kind: ConfigMap
metadata:
  name: test-config
---
---
apiVersion: v1
kind: Service
metadata:
  name: test-service
`,
			expectedCount: 2,
			expectError:   false,
		},
		{
			name: "null document",
			yamlData: `
apiVersion: v1
kind: ConfigMap
metadata:
  name: test-config
---
null
---
apiVersion: v1
kind: Service
metadata:
  name: test-service
`,
			expectedCount: 2,
			expectError:   false,
		},
		{
			name:          "empty yaml",
			yamlData:      "",
			expectedCount: 0,
			expectError:   false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			objs, err := SplitYAML([]byte(tt.yamlData))

			if tt.expectError && err == nil {
				t.Errorf("expected error but got none")
			}

			if !tt.expectError && err != nil {
				t.Errorf("unexpected error: %v", err)
			}

			if len(objs) != tt.expectedCount {
				t.Errorf("expected %d objects, got %d", tt.expectedCount, len(objs))
			}

			// Verify all returned objects are valid unstructured objects
			for i, obj := range objs {
				if obj.GetKind() == "" {
					t.Errorf("object %d has empty kind", i)
				}
			}
		})
	}
}

func TestSplitYAMLToString(t *testing.T) {
	tests := []struct {
		name          string
		yamlData      string
		expectedCount int
		expectError   bool
	}{
		{
			name: "single document",
			yamlData: `
apiVersion: v1
kind: ConfigMap
metadata:
  name: test-config
`,
			expectedCount: 1,
			expectError:   false,
		},
		{
			name: "multiple documents",
			yamlData: `
apiVersion: v1
kind: ConfigMap
---
apiVersion: v1
kind: Service
---
apiVersion: apps/v1
kind: Deployment
`,
			expectedCount: 3,
			expectError:   false,
		},
		{
			name: "with empty documents",
			yamlData: `
apiVersion: v1
kind: ConfigMap
---
---
apiVersion: v1
kind: Service
`,
			expectedCount: 2,
			expectError:   false,
		},
		{
			name:          "empty input",
			yamlData:      "",
			expectedCount: 0,
			expectError:   false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			yamls, err := SplitYAMLToString([]byte(tt.yamlData))

			if tt.expectError && err == nil {
				t.Errorf("expected error but got none")
			}

			if !tt.expectError && err != nil {
				t.Errorf("unexpected error: %v", err)
			}

			if len(yamls) != tt.expectedCount {
				t.Errorf("expected %d yamls, got %d", tt.expectedCount, len(yamls))
			}

			// Verify all returned strings are non-empty
			for i, yml := range yamls {
				if yml == "" {
					t.Errorf("yaml %d is empty", i)
				}
			}
		})
	}
}

func TestSplitYAMLWithRealKubernetesObjects(t *testing.T) {
	yamlData := `
apiVersion: v1
kind: Namespace
metadata:
  name: test-namespace
---
apiVersion: v1
kind: ConfigMap
metadata:
  name: app-config
  namespace: test-namespace
data:
  app.properties: |
    key1=value1
    key2=value2
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: nginx-deployment
  namespace: test-namespace
  labels:
    app: nginx
spec:
  replicas: 3
  selector:
    matchLabels:
      app: nginx
  template:
    metadata:
      labels:
        app: nginx
    spec:
      containers:
      - name: nginx
        image: nginx:1.14.2
        ports:
        - containerPort: 80
---
apiVersion: v1
kind: Service
metadata:
  name: nginx-service
  namespace: test-namespace
spec:
  selector:
    app: nginx
  ports:
  - protocol: TCP
    port: 80
    targetPort: 80
  type: LoadBalancer
`

	objs, err := SplitYAML([]byte(yamlData))
	if err != nil {
		t.Fatalf("failed to split YAML: %v", err)
	}

	if len(objs) != 4 {
		t.Fatalf("expected 4 objects, got %d", len(objs))
	}

	expectedObjects := []struct {
		kind      string
		name      string
		namespace string
	}{
		{"Namespace", "test-namespace", ""},
		{"ConfigMap", "app-config", "test-namespace"},
		{"Deployment", "nginx-deployment", "test-namespace"},
		{"Service", "nginx-service", "test-namespace"},
	}

	for i, expected := range expectedObjects {
		obj := objs[i]
		if obj.GetKind() != expected.kind {
			t.Errorf("object %d: expected kind %s, got %s", i, expected.kind, obj.GetKind())
		}
		if obj.GetName() != expected.name {
			t.Errorf("object %d: expected name %s, got %s", i, expected.name, obj.GetName())
		}
		if obj.GetNamespace() != expected.namespace {
			t.Errorf("object %d: expected namespace %s, got %s", i, expected.namespace, obj.GetNamespace())
		}
	}
}

func TestSplitYAMLWithJSON(t *testing.T) {
	// The decoder should also handle JSON format
	jsonData := `
{
  "apiVersion": "v1",
  "kind": "ConfigMap",
  "metadata": {
    "name": "json-config"
  }
}
`

	objs, err := SplitYAML([]byte(jsonData))
	if err != nil {
		t.Fatalf("failed to split JSON: %v", err)
	}

	if len(objs) != 1 {
		t.Fatalf("expected 1 object, got %d", len(objs))
	}

	if objs[0].GetKind() != "ConfigMap" {
		t.Errorf("expected kind ConfigMap, got %s", objs[0].GetKind())
	}

	if objs[0].GetName() != "json-config" {
		t.Errorf("expected name json-config, got %s", objs[0].GetName())
	}
}

// Benchmark for performance testing
func BenchmarkSplitYAML(b *testing.B) {
	yamlData := []byte(`
apiVersion: v1
kind: ConfigMap
metadata:
  name: test-config
---
apiVersion: v1
kind: Service
metadata:
  name: test-service
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: test-deployment
`)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = SplitYAML(yamlData)
	}
}

func BenchmarkSplitYAMLToString(b *testing.B) {
	yamlData := []byte(`
apiVersion: v1
kind: ConfigMap
metadata:
  name: test-config
---
apiVersion: v1
kind: Service
metadata:
  name: test-service
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: test-deployment
`)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = SplitYAMLToString(yamlData)
	}
}

// Example function to demonstrate usage
func ExampleSplitYAML() {
	yamlData := []byte(`
apiVersion: v1
kind: ConfigMap
metadata:
  name: example-config
---
apiVersion: v1
kind: Service
metadata:
  name: example-service
`)

	objs, err := SplitYAML(yamlData)
	if err != nil {
		panic(err)
	}

	for _, obj := range objs {
		fmt.Printf("%s %s\n", obj.GetKind(), obj.GetName())
	}
	// Output:
	// ConfigMap example-config
	// Service example-service
}
