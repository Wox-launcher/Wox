package plugin

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"

	"github.com/google/jsonschema-go/jsonschema"
)

// Most registered tools are only listed. Keep their checked JSON and retain
// a validator only after a caller actually uses the tool.
type pluginToolSchema struct {
	document []byte
	resolve  func() (*jsonschema.Resolved, error)
}

// Resolve at registration so invalid contracts still fail before publication.
func compilePluginToolSchema(raw map[string]any, rejectAdditionalProperties bool) (*pluginToolSchema, *PluginToolError) {
	copied, err := copyJSONObject(raw)
	if err != nil {
		return nil, newPluginToolError(PluginToolErrorInvalidRegistration, err.Error())
	}
	if err := validatePluginToolSchemaDocument(copied); err != nil {
		return nil, newPluginToolError(PluginToolErrorInvalidRegistration, err.Error())
	}

	data, err := json.Marshal(copied)
	if err != nil {
		return nil, newPluginToolError(PluginToolErrorInvalidRegistration, fmt.Sprintf("invalid schema: %s", err.Error()))
	}
	if len(data) > pluginToolMaxSchemaBytes {
		return nil, newPluginToolError(PluginToolErrorInvalidRegistration, fmt.Sprintf("schema exceeds %d bytes", pluginToolMaxSchemaBytes))
	}

	// Rebuild from the original JSON. The catalog representation can omit
	// meaningful empty arrays such as an enum that admits no values.
	parse := func() (*jsonschema.Schema, error) {
		var schema jsonschema.Schema
		if err := json.Unmarshal(data, &schema); err != nil {
			return nil, fmt.Errorf("invalid JSON Schema: %w", err)
		}
		if schema.Type != "" && schema.Type != "object" {
			return nil, fmt.Errorf("schema type must be object")
		}
		schema.Type = "object"
		if rejectAdditionalProperties && schema.AdditionalProperties == nil {
			schema.AdditionalProperties = jsonschemaFalse()
		}
		return &schema, nil
	}

	schema, err := parse()
	if err != nil {
		return nil, newPluginToolError(PluginToolErrorInvalidRegistration, err.Error())
	}
	if _, err := schema.Resolve(nil); err != nil {
		return nil, newPluginToolError(PluginToolErrorInvalidRegistration, fmt.Sprintf("schema is not supported: %s", err.Error()))
	}

	document, err := json.Marshal(schema)
	if err != nil {
		return nil, newPluginToolError(PluginToolErrorInvalidRegistration, fmt.Sprintf("schema cannot be copied: %s", err))
	}
	resolve := sync.OnceValues(func() (*jsonschema.Resolved, error) {
		compiled, err := parse()
		if err != nil {
			return nil, err
		}
		return compiled.Resolve(nil)
	})
	return &pluginToolSchema{document: document, resolve: resolve}, nil
}

func jsonschemaFalse() *jsonschema.Schema {
	return &jsonschema.Schema{Not: &jsonschema.Schema{}}
}

// Each listing owns its copy, independent of other callers and the validator.
func (s *pluginToolSchema) catalogCopy() map[string]any {
	var copied map[string]any
	_ = json.Unmarshal(s.document, &copied)
	return copied
}

func validatePluginToolSchemaDocument(raw map[string]any) error {
	if raw == nil {
		return fmt.Errorf("schema is required")
	}
	if err := rejectExternalSchemaRefs(raw, 0); err != nil {
		return err
	}
	return nil
}

func rejectExternalSchemaRefs(value any, depth int) error {
	if depth > pluginToolMaxSchemaDepth {
		return fmt.Errorf("schema exceeds max depth %d", pluginToolMaxSchemaDepth)
	}
	switch typed := value.(type) {
	case map[string]any:
		if ref, ok := typed["$ref"].(string); ok && strings.TrimSpace(ref) != "" && !strings.HasPrefix(ref, "#") {
			return fmt.Errorf("schema $ref must be an in-document pointer: %s", ref)
		}
		for _, child := range typed {
			if err := rejectExternalSchemaRefs(child, depth+1); err != nil {
				return err
			}
		}
	case []any:
		for _, child := range typed {
			if err := rejectExternalSchemaRefs(child, depth+1); err != nil {
				return err
			}
		}
	}
	return nil
}

func copyJSONObject(raw map[string]any) (map[string]any, error) {
	if raw == nil {
		return nil, fmt.Errorf("schema is required")
	}
	normalized, err := normalizeJSONObject(raw)
	if err != nil {
		return nil, err
	}
	return normalized, nil
}

func normalizeJSONObject(raw map[string]any) (map[string]any, error) {
	if raw == nil {
		return map[string]any{}, nil
	}
	data, err := json.Marshal(raw)
	if err != nil {
		return nil, fmt.Errorf("value is not valid JSON: %w", err)
	}
	if len(data) > pluginToolMaxArgumentsBytes {
		return nil, fmt.Errorf("JSON payload exceeds %d bytes", pluginToolMaxArgumentsBytes)
	}
	var copied map[string]any
	if err := json.Unmarshal(data, &copied); err != nil {
		return nil, fmt.Errorf("value is not a JSON object: %w", err)
	}
	if copied == nil {
		copied = map[string]any{}
	}
	return copied, nil
}

// Concurrent calls share the same immutable validator.
func (s *pluginToolSchema) validate(value map[string]any, invalidCode string) *PluginToolError {
	resolved, err := s.resolve()
	if err != nil {
		return newPluginToolError(invalidCode, err.Error())
	}
	if err := resolved.Validate(value); err != nil {
		return newPluginToolError(invalidCode, err.Error())
	}
	return nil
}
