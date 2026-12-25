package protocol

import (
	"encoding/json"
	"strings"
)

func CleanToolSchemaNodeForTarget(schema any, schemaNode, vertex bool) any {
	if schema == nil {
		return nil
	}

	switch v := schema.(type) {
	case map[string]any:
		if !schemaNode {
			cleaned := make(map[string]any, len(v))
			for key, value := range v {
				cleaned[key] = CleanToolSchemaNodeForTarget(value, false, vertex)
			}
			return cleaned
		}

		cleaned := make(map[string]any)
		for key, value := range v {
			if vertex {
				if key == "oneOf" {
					if _, exists := v["anyOf"]; !exists {
						key = "anyOf"
					}
				}
				if !vertexToolSchemaFields[key] {
					continue
				}
			} else if key == "$schema" || key == "$id" || key == "$ref" ||
				key == "$defs" || key == "definitions" ||
				key == "additionalProperties" || key == "patternProperties" || key == "minLength" ||
				key == "maxLength" || key == "minItems" || key == "maxItems" || key == "exclusiveMinimum" ||
				key == "deprecated" || key == "examples" {
				continue
			}

			switch key {
			case "properties", "dependentSchemas", "defs":
				if propertySchemas, ok := value.(map[string]any); ok {
					cleanedProperties := make(map[string]any, len(propertySchemas))
					for propertyName, propertySchema := range propertySchemas {
						cleanedProperties[propertyName] = CleanToolSchemaNodeForTarget(propertySchema, true, vertex)
					}
					cleaned[key] = cleanedProperties
				} else {
					cleaned[key] = CleanToolSchemaNodeForTarget(value, false, vertex)
				}
			case "items", "contains", "propertyNames", "if", "then", "else", "not", "contentSchema",
				"additionalItems", "unevaluatedItems", "unevaluatedProperties", "additionalProperties":
				cleaned[key] = CleanToolSchemaNodeForTarget(value, true, vertex)
			case "dependencies":
				if dependencies, ok := value.(map[string]any); ok {
					cleanedDependencies := make(map[string]any, len(dependencies))
					for propertyName, dependency := range dependencies {
						if dependencySchema, ok := dependency.(map[string]any); ok {
							cleanedDependencies[propertyName] = CleanToolSchemaNodeForTarget(dependencySchema, true, vertex)
						} else {
							cleanedDependencies[propertyName] = CleanToolSchemaNodeForTarget(dependency, false, vertex)
						}
					}
					cleaned[key] = cleanedDependencies
				} else {
					cleaned[key] = CleanToolSchemaNodeForTarget(value, false, vertex)
				}
			case "anyOf", "allOf", "oneOf", "prefixItems":
				if schemas, ok := value.([]any); ok {
					cleanedSchemas := make([]any, len(schemas))
					for i, childSchema := range schemas {
						cleanedSchemas[i] = CleanToolSchemaNodeForTarget(childSchema, true, vertex)
					}
					cleaned[key] = cleanedSchemas
				} else {
					cleaned[key] = CleanToolSchemaNodeForTarget(value, false, vertex)
				}
			default:
				cleaned[key] = CleanToolSchemaNodeForTarget(value, false, vertex)
			}
		}
		if constValue, exists := v["const"]; exists {
			if stringValue, ok := constValue.(string); ok {
				if originalEnum, hasEnum := v["enum"].([]any); hasEnum {
					intersection := make([]any, 0, 1)
					for _, value := range originalEnum {
						if enumString, ok := value.(string); ok && enumString == stringValue {
							intersection = append(intersection, stringValue)
							break
						}
					}
					cleaned["enum"] = intersection
				} else {
					cleaned["enum"] = []any{stringValue}
				}
				if _, hasType := cleaned["type"]; !hasType {
					cleaned["type"] = "STRING"
				}
			}
			// Non-string constants are unsupported: omit the constant, retain the
			// original type, and do not stringify the constant or infer a type.
			delete(cleaned, "const")
		}
		if enum, ok := cleaned["enum"].([]any); ok {
			if normalized, ok := normalizeGeminiEnum(enum); ok {
				cleaned["enum"] = normalized
			} else {
				delete(cleaned, "enum")
			}
		}
		// 规范化 type 字段为大写
		if typeVal, ok := cleaned["type"].(string); ok {
			cleaned["type"] = strings.ToUpper(typeVal)
		} else if typeValues, ok := cleaned["type"].([]any); ok {
			for _, typeValue := range typeValues {
				typeName, ok := typeValue.(string)
				if ok && !strings.EqualFold(typeName, "null") {
					cleaned["type"] = strings.ToUpper(typeName)
					break
				}
			}
			if _, ok := cleaned["type"].([]any); ok {
				delete(cleaned, "type")
			}
		}
		if cleaned["type"] == "INTEGER" {
			if minimum, ok := incrementIntegralSchemaBound(v["exclusiveMinimum"]); ok {
				if existing, exists := cleaned["minimum"]; !exists || schemaNumberLess(existing, minimum) {
					cleaned["minimum"] = minimum
				}
			}
		}
		if vertex {
			format, hasFormat := cleaned["format"]
			kind, _ := cleaned["type"].(string)
			value, _ := format.(string)
			if hasFormat && !vertexToolSchemaFormats[kind][value] {
				delete(cleaned, "format")
			}
		}
		if cleaned["type"] == "ARRAY" {
			if items, ok := cleaned["items"].(map[string]any); !ok || len(items) == 0 {
				if tuple, ok := v["items"].([]any); ok {
					if encoded, err := json.Marshal(tuple); err == nil {
						description, _ := cleaned["description"].(string)
						cleaned["description"] = strings.TrimSpace(description + "\nTuple items: " + string(encoded))
					}
				}
				cleaned["items"] = map[string]any{"type": "STRING"}
			}
		}
		return cleaned
	case []any:
		cleaned := make([]any, len(v))
		for i, item := range v {
			cleaned[i] = CleanToolSchemaNodeForTarget(item, schemaNode, vertex)
		}
		return cleaned
	default:
		return v
	}
}

// Vertex AI v1 uses a fixed Schema message for function parameters.
var vertexToolSchemaFields = map[string]bool{
	"type": true, "format": true, "title": true, "description": true, "nullable": true, "default": true,
	"items": true, "minItems": true, "maxItems": true, "enum": true, "properties": true, "propertyOrdering": true,
	"required": true, "minProperties": true, "maxProperties": true, "minimum": true, "maximum": true,
	"minLength": true, "maxLength": true, "pattern": true, "example": true, "anyOf": true,
	"additionalProperties": true, "ref": true, "defs": true,
}

var vertexToolSchemaFormats = map[string]map[string]bool{
	"STRING":  {"email": true, "byte": true, "date": true, "date-time": true, "password": true, "enum": true},
	"NUMBER":  {"float": true, "double": true},
	"INTEGER": {"int32": true, "int64": true},
}
