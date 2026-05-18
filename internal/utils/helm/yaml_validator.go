package helmutils

import (
	"bytes"
	"fmt"
	"strings"

	"sigs.k8s.io/yaml"
)

// ValidateAndNormalizeYAML validates and normalizes YAML before passing to Helm
// It handles common issues like:
// - Tabs instead of spaces
// - Invalid YAML syntax
// - Empty values
func ValidateAndNormalizeYAML(yamlBytes []byte) ([]byte, error) {
	if len(yamlBytes) == 0 {
		return nil, fmt.Errorf("empty YAML values")
	}

	// Step 1: Replace tabs with spaces (YAML doesn't allow tabs)
	normalized := replaceTabs(yamlBytes)

	// Step 2: Validate by unmarshaling
	var data map[string]interface{}
	if err := yaml.Unmarshal(normalized, &data); err != nil {
		return nil, fmt.Errorf("invalid YAML: %w\n\nYAML content:\n%s", err, string(normalized))
	}

	// Step 3: Re-marshal to ensure clean YAML
	cleanYAML, err := yaml.Marshal(data)
	if err != nil {
		return nil, fmt.Errorf("failed to re-marshal YAML: %w", err)
	}

	return cleanYAML, nil
}

// replaceTabs replaces all tab characters with 2 spaces
func replaceTabs(yamlBytes []byte) []byte {
	// Replace tabs with 2 spaces
	normalized := bytes.ReplaceAll(yamlBytes, []byte("\t"), []byte("  "))
	return normalized
}

// ValidateYAMLSyntax validates YAML syntax without normalization
func ValidateYAMLSyntax(yamlBytes []byte) error {
	var data interface{}
	if err := yaml.Unmarshal(yamlBytes, &data); err != nil {
		// Provide more helpful error message
		lines := strings.Split(string(yamlBytes), "\n")
		errMsg := fmt.Sprintf("YAML syntax error: %v\n\n", err)

		// Try to extract line number from error
		if strings.Contains(err.Error(), "line") {
			errMsg += "YAML content (first 20 lines):\n"
			for i := 0; i < len(lines) && i < 20; i++ {
				// Show tabs visually
				line := strings.ReplaceAll(lines[i], "\t", "→")
				errMsg += fmt.Sprintf("%3d: %s\n", i+1, line)
			}
		}

		return fmt.Errorf("%s", errMsg)
	}
	return nil
}

// NormalizeYAMLIndentation fixes indentation issues in YAML
func NormalizeYAMLIndentation(yamlBytes []byte) ([]byte, error) {
	// Parse YAML
	var data interface{}
	if err := yaml.Unmarshal(yamlBytes, &data); err != nil {
		return nil, err
	}

	// Re-marshal with consistent indentation
	normalized, err := yaml.Marshal(data)
	if err != nil {
		return nil, err
	}

	return normalized, nil
}
