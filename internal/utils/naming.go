package utils

import (
	"strings"
	"unicode"
)

// ToSnakeCase converts PascalCase/camelCase to snake_case
func ToSnakeCase(s string) string {
	var result []rune
	for i, r := range s {
		if unicode.IsUpper(r) {
			if i > 0 {
				result = append(result, '_')
			}
			result = append(result, unicode.ToLower(r))
		} else {
			result = append(result, r)
		}
	}
	return string(result)
}

// ToPascalCase converts snake_case/kebab-case to PascalCase
func ToPascalCase(s string) string {
	s = strings.ReplaceAll(s, "-", "_")
	parts := strings.Split(s, "_")
	var result string
	for _, p := range parts {
		if len(p) == 0 {
			continue
		}
		result += strings.ToUpper(p[:1]) + p[1:]
	}
	return result
}

// Go reserved keywords that can't be used as identifiers
var goKeywords = map[string]string{
	"type": "entityType", "func": "fn", "var": "v", "const": "constant",
	"map": "mapping", "range": "rng", "select": "sel", "case": "c",
	"default": "def", "interface": "iface", "struct": "st", "chan": "ch",
	"go": "goroutine", "defer": "deferFn", "return": "ret", "break": "brk",
	"continue": "cont", "for": "loop", "if": "cond", "else": "alt",
	"switch": "sw", "package": "pkg", "import": "imp",
}

// ToCamelCase converts snake_case/kebab-case to camelCase, escaping Go keywords
func ToCamelCase(s string) string {
	pascal := ToPascalCase(s)
	if len(pascal) == 0 {
		return ""
	}
	result := strings.ToLower(pascal[:1]) + pascal[1:]
	if escaped, ok := goKeywords[result]; ok {
		return escaped
	}
	return result
}

// ToKebabCase converts snake_case/PascalCase to kebab-case
func ToKebabCase(s string) string {
	return strings.ReplaceAll(ToSnakeCase(s), "_", "-")
}

// Pluralize is a simple English pluralization
func Pluralize(s string) string {
	if strings.HasSuffix(s, "s") || strings.HasSuffix(s, "x") || strings.HasSuffix(s, "z") ||
		strings.HasSuffix(s, "ch") || strings.HasSuffix(s, "sh") {
		return s + "es"
	}
	if strings.HasSuffix(s, "y") && len(s) > 1 {
		prev := s[len(s)-2]
		if prev != 'a' && prev != 'e' && prev != 'i' && prev != 'o' && prev != 'u' {
			return s[:len(s)-1] + "ies"
		}
	}
	return s + "s"
}
