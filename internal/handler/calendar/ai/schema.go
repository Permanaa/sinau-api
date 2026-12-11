package ai

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

func StripFences(raw []byte) []byte {
	s := strings.TrimSpace(string(raw))
	if !strings.HasPrefix(s, "```") {
		return []byte(s)
	}

	s = strings.TrimPrefix(s, "```")
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[i+1:]
	} else {
		s = ""
	}
	if i := strings.LastIndex(s, "```"); i >= 0 {
		s = s[:i]
	}

	return []byte(strings.TrimSpace(s))
}

func Validate(schema json.RawMessage, data []byte) error {
	var raw any
	if err := json.Unmarshal(schema, &raw); err != nil {
		return fmt.Errorf("invalid schema: %w", err)
	}

	root, ok := raw.(map[string]any)
	if !ok {
		return fmt.Errorf("schema must be a JSON object")
	}

	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()

	var value any
	if err := dec.Decode(&value); err != nil {
		return fmt.Errorf("invalid JSON: %w", err)
	}

	return validateNode(root, value, "$")
}

func validateNode(schema map[string]any, value any, path string) error {
	if value == nil {
		if nullable, _ := schema["nullable"].(bool); nullable {
			return nil
		}
		switch t := schema["type"].(type) {
		case string:
			if t != "null" {
				return fmt.Errorf("%s: expected %s, got null", path, t)
			}
		case []any:
			for _, item := range t {
				if item == "null" {
					return nil
				}
			}
		}
		return nil
	}

	switch t := schema["type"].(type) {
	case string:
		if t != "" && !matchesType(t, value) {
			return fmt.Errorf("%s: expected %s", path, t)
		}
	case []any:
		matched := false
		for _, item := range t {
			name, _ := item.(string)
			if matchesType(name, value) {
				matched = true
				break
			}
		}
		if !matched {
			return fmt.Errorf("%s: unexpected type", path)
		}
	}

	if enum, ok := schema["enum"].([]any); ok && len(enum) > 0 {
		found := false
		for _, candidate := range enum {
			if fmt.Sprint(candidate) == fmt.Sprint(value) {
				found = true
				break
			}
		}
		if !found {
			return fmt.Errorf("%s: value is not one of the allowed enum values", path)
		}
	}

	if object, ok := value.(map[string]any); ok {
		properties, _ := schema["properties"].(map[string]any)

		if required, ok := schema["required"].([]any); ok {
			for _, name := range required {
				key, _ := name.(string)
				if _, present := object[key]; !present {
					return fmt.Errorf("%s: missing required field %q", path, key)
				}
			}
		}

		for name, sub := range properties {
			child, present := object[name]
			if !present {
				continue
			}
			subSchema, ok := sub.(map[string]any)
			if !ok {
				continue
			}
			if err := validateNode(subSchema, child, path+"."+name); err != nil {
				return err
			}
		}
	}

	if array, ok := value.([]any); ok {
		if items, ok := schema["items"].(map[string]any); ok {
			for i, item := range array {
				if err := validateNode(items, item, fmt.Sprintf("%s[%d]", path, i)); err != nil {
					return err
				}
			}
		}
	}

	return nil
}

func matchesType(name string, value any) bool {
	switch name {
	case "object":
		_, ok := value.(map[string]any)
		return ok
	case "array":
		_, ok := value.([]any)
		return ok
	case "string":
		_, ok := value.(string)
		return ok
	case "boolean":
		_, ok := value.(bool)
		return ok
	case "number":
		_, ok := value.(json.Number)
		return ok
	case "integer":
		number, ok := value.(json.Number)
		if !ok {
			return false
		}
		_, err := number.Int64()
		return err == nil
	case "null":
		return value == nil
	}
	return true
}

func GeminiSchema(schema json.RawMessage) any {
	var raw any
	if err := json.Unmarshal(schema, &raw); err != nil {
		return nil
	}

	return convertGeminiNode(raw)
}

func convertGeminiNode(node any) any {
	schema, ok := node.(map[string]any)
	if !ok {
		return node
	}

	out := make(map[string]any, len(schema))

	for _, key := range []string{
		"type", "description", "format", "title", "enum", "nullable",
		"minimum", "maximum", "minItems", "maxItems", "pattern", "required",
	} {
		if value, ok := schema[key]; ok {
			out[key] = value
		}
	}

	if types, ok := out["type"].([]any); ok {
		var concrete []string
		nullable := false
		for _, item := range types {
			name, _ := item.(string)
			switch name {
			case "null":
				nullable = true
			case "":
			default:
				concrete = append(concrete, name)
			}
		}
		if len(concrete) == 1 {
			out["type"] = concrete[0]
		} else {
			delete(out, "type")
		}
		if nullable {
			out["nullable"] = true
		}
	}

	if properties, ok := schema["properties"].(map[string]any); ok {
		converted := make(map[string]any, len(properties))
		for name, sub := range properties {
			converted[name] = convertGeminiNode(sub)
		}
		out["properties"] = converted
	}

	if items, ok := schema["items"]; ok {
		out["items"] = convertGeminiNode(items)
	}

	return out
}
