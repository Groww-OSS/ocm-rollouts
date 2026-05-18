package helmutils

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"sigs.k8s.io/yaml"
)

func TestValidateAndNormalizeYAML(t *testing.T) {
	tests := []struct {
		name        string
		input       string
		shouldError bool
		expectKey   string
		expectValue interface{}
	}{
		{
			name: "valid YAML with spaces",
			input: `name: user-service
replicas: 3
labels:
  app: myapp
  env: prod`,
			shouldError: false,
			expectKey:   "name",
			expectValue: "user-service",
		},
		{
			name:        "YAML with tabs (auto-fixed)",
			input:       "name: user-service\nlabels:\n\tapp: myapp\n\tenv: prod",
			shouldError: false,
			expectKey:   "name",
			expectValue: "user-service",
		},
		{
			name: "mixed tabs and spaces (auto-fixed)",
			input: `name: user-service
labels:
	app: myapp
  env: prod
replicas: 3`,
			shouldError: false,
			expectKey:   "replicas",
			expectValue: float64(3), // YAML unmarshals numbers as float64
		},
		{
			name:        "empty YAML",
			input:       "",
			shouldError: true,
		},
		{
			name: "invalid YAML syntax",
			input: `name: user-service
labels:
  app: myapp
  : invalid`,
			shouldError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := ValidateAndNormalizeYAML([]byte(tt.input))

			if tt.shouldError {
				assert.Error(t, err)
				t.Logf("Expected error: %v", err)
				return
			}

			require.NoError(t, err)
			assert.NotEmpty(t, result)

			// Verify the result is valid YAML
			var data map[string]interface{}
			err = yaml.Unmarshal(result, &data)
			require.NoError(t, err, "Normalized YAML should be valid")

			// Verify expected key/value if provided
			if tt.expectKey != "" {
				assert.Equal(t, tt.expectValue, data[tt.expectKey])
			}

			// Verify no tabs in output
			assert.NotContains(t, string(result), "\t", "Normalized YAML should not contain tabs")

			t.Logf("Normalized YAML:\n%s", string(result))
		})
	}
}

func TestReplaceTabs(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "single tab",
			input:    "name:\tvalue",
			expected: "name:  value",
		},
		{
			name:     "multiple tabs",
			input:    "name:\t\tvalue",
			expected: "name:    value",
		},
		{
			name:     "tabs in indentation",
			input:    "\tname: value\n\t\tkey: val",
			expected: "  name: value\n    key: val",
		},
		{
			name:     "no tabs",
			input:    "name: value\n  key: val",
			expected: "name: value\n  key: val",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := replaceTabs([]byte(tt.input))
			assert.Equal(t, tt.expected, string(result))
		})
	}
}

func TestValidateYAMLSyntax(t *testing.T) {
	tests := []struct {
		name        string
		input       string
		shouldError bool
	}{
		{
			name: "valid YAML",
			input: `name: service
replicas: 3`,
			shouldError: false,
		},
		{
			name:        "invalid YAML - bad key",
			input:       "@invalid: value",
			shouldError: true,
		},
		{
			name:        "invalid YAML - bad indentation",
			input:       "name: service\n labels:\napp: myapp",
			shouldError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateYAMLSyntax([]byte(tt.input))

			if tt.shouldError {
				assert.Error(t, err)
				// Check that error message is helpful
				if err != nil {
					assert.True(t, strings.Contains(err.Error(), "YAML syntax error"))
					t.Logf("Error message: %v", err)
				}
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

func TestNormalizeYAMLIndentation(t *testing.T) {
	input := `name: user-service
labels:
  app: myapp
  env: prod
replicas: 3`

	result, err := NormalizeYAMLIndentation([]byte(input))
	require.NoError(t, err)

	// Verify it's valid YAML
	var data map[string]interface{}
	err = yaml.Unmarshal(result, &data)
	require.NoError(t, err)

	// Verify data is preserved
	assert.Equal(t, "user-service", data["name"])
	assert.Equal(t, float64(3), data["replicas"])

	t.Logf("Normalized:\n%s", string(result))
}

// TestRealWorldYAMLWithTabs tests a real-world scenario with tabs
func TestRealWorldYAMLWithTabs(t *testing.T) {
	// Simulate YAML that might come from a user with tabs
	input := []byte(`name: user-placement-service
labels:
	app: "user-placement-service"
	org: platform
	tier: t1
rollout:
	enabled: true
	replicas: 4
service:
	name: user-placement-service
	enabled: true`)

	normalized, err := ValidateAndNormalizeYAML(input)
	require.NoError(t, err, "Should auto-fix tabs")

	// Verify it's valid YAML
	var data map[string]interface{}
	err = yaml.Unmarshal(normalized, &data)
	require.NoError(t, err)

	// Verify data structure is preserved
	assert.Equal(t, "user-placement-service", data["name"])
	assert.NotNil(t, data["labels"])
	assert.NotNil(t, data["rollout"])
	assert.NotNil(t, data["service"])

	// Verify no tabs in output
	assert.NotContains(t, string(normalized), "\t")

	t.Logf("Successfully normalized YAML with tabs:\n%s", string(normalized))
}
