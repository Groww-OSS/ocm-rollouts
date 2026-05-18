# YAML Validation & Auto-Normalization

## 🎯 Problem

Users often face YAML parsing errors when Helm processes values:
- **Tabs instead of spaces** (YAML doesn't allow tabs)
- **Mixed indentation** (tabs + spaces)
- **Invalid syntax** that's hard to debug

Error example:
```
Error: failed to parse values.yaml: error converting YAML to JSON: 
yaml: line 3: found character that cannot start any token
```

## ✅ Solution

**Automatic YAML validation and normalization** before passing to Helm:

1. **Auto-fix tabs** → Convert all tabs to 2 spaces
2. **Validate syntax** → Catch errors early with helpful messages  
3. **Normalize** → Re-marshal to ensure clean YAML
4. **Better errors** → Show problematic lines with visual indicators

## 🔧 Implementation

### Core Function: `ValidateAndNormalizeYAML`

```go
import helmutils "github.com/Groww-OSS/ocm-rollouts/internal/utils/helm"

// Automatically fixes common YAML issues
normalizedYAML, err := helmutils.ValidateAndNormalizeYAML(rawYAML)
if err != nil {
    // Get helpful error message with line numbers
    return err
}

// normalizedYAML is safe to pass to Helm
```

### What It Does:

#### 1. **Replaces Tabs with Spaces**

```yaml
# Input (with tabs)
name: service
labels:
	app: myapp    # ← Tab character
	env: prod     # ← Tab character

# Output (normalized)
name: service
labels:
  app: myapp    # ← 2 spaces
  env: prod     # ← 2 spaces
```

#### 2. **Validates YAML Syntax**

```yaml
# Invalid YAML
name: service
  : invalid  # ← Bad key

# Error message:
# invalid YAML: error converting YAML to JSON: 
# yaml: line 3: did not find expected key
#
# YAML content:
# name: service
# labels:
#   app: myapp
#   : invalid
```

#### 3. **Normalizes Indentation**

```yaml
# Input (inconsistent indentation)
name: service
labels:
    app: myapp    # 4 spaces
  env: prod       # 2 spaces

# Output (consistent 2-space indentation)
name: service
labels:
  app: myapp
  env: prod
```

## 📚 Integration Points

### 1. **ManifestGenerator** (Automatic)

```go
// In manifestgenerator.go
func (g *ManifestGenerator) createValuesFileFromYAML(valuesYAML []byte) (string, error) {
    // ✅ Automatically validates and normalizes
    normalizedYAML, err := ValidateAndNormalizeYAML(valuesYAML)
    if err != nil {
        return "", fmt.Errorf("invalid Helm values YAML: %w", err)
    }
    
    // Write clean YAML to file
    valuesFile := filepath.Join(g.workDir, "values.yaml")
    os.WriteFile(valuesFile, normalizedYAML, 0644)
    
    return valuesFile, nil
}
```

### 2. **Multi-Chart Generator** (Automatic)

```go
// In multi_chart_generator.go
func GenerateManifestsFromRollout(...) {
    // ✅ Validates common values before use
    valuesYAML, err = ValidateAndNormalizeYAML(commonValuesRaw.Raw)
    if err != nil {
        return nil, fmt.Errorf("invalid common values for chart %s: %w", 
            chartConfig.Name, err)
    }
    
    // Proceed with clean YAML
}
```

### 3. **Webhook Validation** (Future)

```go
// In webhook validator
func (v *Validator) ValidateRollout(rollout *v1beta1.ManifestWorkRollout) error {
    for chartName, valuesRaw := range rollout.Spec.HelmValues.CommonValues {
        if err := helmutils.ValidateYAMLSyntax(valuesRaw.Raw); err != nil {
            return fmt.Errorf("invalid commonValues for chart %s: %w", 
                chartName, err)
        }
    }
    return nil
}
```

## 🧪 Testing

### Test Coverage:

```bash
# Run YAML validation tests
go test -v ./internal/utils/helm/ -run "Test.*YAML"
```

**Test Cases:**
- ✅ Valid YAML with spaces
- ✅ YAML with tabs (auto-fixed)
- ✅ Mixed tabs and spaces (auto-fixed)  
- ✅ Empty YAML (error)
- ✅ Invalid syntax (error with details)
- ✅ Real-world YAML with tabs

### Example Test:

```go
func TestRealWorldYAMLWithTabs(t *testing.T) {
    input := []byte(`name: user-placement-service
labels:
	app: "user-placement-service"  # Tab here
	org: platform                  # Tab here
rollout:
	enabled: true                  # Tab here
	replicas: 4                    # Tab here`)

    // ✅ Should auto-fix tabs
    normalized, err := ValidateAndNormalizeYAML(input)
    require.NoError(t, err)
    
    // ✅ Verify no tabs in output
    assert.NotContains(t, string(normalized), "\t")
}
```

## 📊 Benefits

| Feature | Before | After |
|---------|--------|-------|
| **Tab handling** | ❌ Helm error | ✅ Auto-fixed |
| **Error messages** | Cryptic | Clear with line numbers |
| **Validation** | At Helm time | Early (before Helm) |
| **User experience** | Manual fixing | Automatic |

## 🎯 User Experience

### Before (Manual Fixing):
```
❌ Error: failed to parse values.yaml: 
   yaml: line 3: found character that cannot start any token

User: "What's wrong? Let me check line 3..."
User: *Manually replaces tabs with spaces*
User: *Re-applies manifest*
```

### After (Automatic):
```
✅ YAML validated and normalized automatically
✅ Manifests generated successfully

User: "It just works!" 🎉
```

## 🔍 API Functions

### `ValidateAndNormalizeYAML(yamlBytes []byte) ([]byte, error)`
- **Validates** syntax
- **Fixes** tabs → spaces
- **Normalizes** indentation
- **Returns** clean YAML ready for Helm

### `ValidateYAMLSyntax(yamlBytes []byte) error`
- **Only validates** (no modifications)
- **Helpful errors** with line numbers
- Use in webhooks for admission validation

### `NormalizeYAMLIndentation(yamlBytes []byte) ([]byte, error)`
- **Normalizes** to consistent 2-space indentation
- Preserves data structure

### `replaceTabs(yamlBytes []byte) []byte`  
- Simple tab → 2 spaces replacement
- Used internally

## 💡 Best Practices

1. **Don't expect users to write perfect YAML** - auto-fix common issues
2. **Validate early** - catch errors before Helm
3. **Provide helpful errors** - show line numbers and context
4. **Test edge cases** - tabs, mixed indentation, invalid syntax


## 📖 Related Docs

- [Multi-Chart Support](./multi-chart-support.md)
- [Helm Integration](./helm-integration.md)

---

**Summary**: Users don't need to worry about tabs, spaces, or YAML formatting. The system automatically fixes common issues and provides clear error messages when it can't. 🎯
