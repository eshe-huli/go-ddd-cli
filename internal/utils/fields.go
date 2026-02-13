package utils

import (
	"fmt"
	"strings"
)

// Field represents a parsed entity field
type Field struct {
	Name       string
	Type       string
	GoType     string
	IsOptional bool
	IsUnique   bool
	IsIndex    bool
	GormTag    string
	JsonTag    string
	ValidateTag string
	SwaggerType string
}

// ParseFields parses field definitions like "name:string email:string:unique age:int:optional"
func ParseFields(fieldsStr string) ([]Field, error) {
	if fieldsStr == "" {
		return nil, nil
	}

	parts := strings.Fields(fieldsStr)
	var fields []Field

	for _, part := range parts {
		segments := strings.Split(part, ":")
		if len(segments) < 2 {
			return nil, fmt.Errorf("invalid field format: %s (expected name:type[:modifier...])", part)
		}

		f := Field{
			Name: segments[0],
			Type: segments[1],
		}

		// Parse modifiers
		for i := 2; i < len(segments); i++ {
			switch segments[i] {
			case "unique":
				f.IsUnique = true
			case "optional":
				f.IsOptional = true
			case "index":
				f.IsIndex = true
			}
		}

		// Map type
		f.GoType = mapGoType(f.Type)
		if f.IsOptional {
			f.GoType = "*" + f.GoType
		}

		// Build GORM tag
		f.GormTag = buildGormTag(f)
		f.JsonTag = ToSnakeCase(f.Name)
		f.SwaggerType = mapSwaggerType(f.Type)

		// Build validate tag
		if !f.IsOptional {
			f.ValidateTag = "required"
		}

		fields = append(fields, f)
	}

	return fields, nil
}

func mapGoType(t string) string {
	switch t {
	case "string":
		return "string"
	case "int":
		return "int"
	case "int64":
		return "int64"
	case "float":
		return "float64"
	case "bool":
		return "bool"
	case "date":
		return "time.Time"
	case "uuid":
		return "uuid.UUID"
	case "money":
		return "decimal.Decimal"
	default:
		return "string"
	}
}

func mapSwaggerType(t string) string {
	switch t {
	case "int", "int64":
		return "integer"
	case "float", "money":
		return "number"
	case "bool":
		return "boolean"
	default:
		return "string"
	}
}

func buildGormTag(f Field) string {
	var parts []string
	parts = append(parts, fmt.Sprintf("column:%s", ToSnakeCase(f.Name)))
	if f.IsUnique {
		parts = append(parts, "uniqueIndex")
	}
	if f.IsIndex {
		parts = append(parts, "index")
	}
	if !f.IsOptional && f.Type == "string" {
		parts = append(parts, "not null")
	}
	return strings.Join(parts, ";")
}

// NeedsTimeImport checks if any field uses time.Time
func NeedsTimeImport(fields []Field) bool {
	for _, f := range fields {
		if f.Type == "date" {
			return true
		}
	}
	return false
}

// NeedsUUIDImport checks if any field uses uuid.UUID
func NeedsUUIDImport(fields []Field) bool {
	for _, f := range fields {
		if f.Type == "uuid" {
			return true
		}
	}
	return false
}

// NeedsDecimalImport checks if any field uses decimal.Decimal
func NeedsDecimalImport(fields []Field) bool {
	for _, f := range fields {
		if f.Type == "money" {
			return true
		}
	}
	return false
}
