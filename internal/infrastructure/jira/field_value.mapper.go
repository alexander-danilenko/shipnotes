package jira

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"
)

// The reasons a field's value cannot be shown, printed once per field.
const (
	richTextProblem   = "rich-text (ADF) fields are not supported yet"
	unreadableProblem = "the value has no displayName, name, value or key to show"
)

// fieldValue turns one Jira field value, as Jira sent it, into one readable
// string for the notes. problem is "" when the value could be read; otherwise it
// says why, and value is "".
func fieldValue(raw json.RawMessage) (value, problem string) {
	if len(raw) == 0 {
		return "", ""
	}

	// UseNumber keeps a number's digits, so 12345678901234567 is not rounded.
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()

	var decoded any
	if err := decoder.Decode(&decoded); err != nil {
		return "", "the value is not valid JSON"
	}

	return readable(decoded)
}

// readable maps one decoded JSON value: null is "", a string stays as it is, a
// number has no exponent or trailing ".0", a bool is "true" or "false", an
// object shows its first readable key, and an array joins its items with ", ".
func readable(decoded any) (value, problem string) {
	switch typed := decoded.(type) {
	case string:
		return typed, ""
	case bool:
		return strconv.FormatBool(typed), ""
	case json.Number:
		return formatNumber(typed), ""
	case []any:
		return readableList(typed)
	case map[string]any:
		return readableObject(typed)
	default: // nil: JSON null
		return "", ""
	}
}

// readableList maps each item and joins the non-empty ones with ", ". One
// unreadable item makes the whole value unreadable rather than half shown.
func readableList(items []any) (value, problem string) {
	parts := make([]string, 0, len(items))

	for _, item := range items {
		part, problem := readable(item)
		if problem != "" {
			return "", problem
		}

		if part != "" {
			parts = append(parts, part)
		}
	}

	return strings.Join(parts, ", "), ""
}

// readableObject shows an object by its first present readable key. A rich-text
// document (Atlassian Document Format, `"type": "doc"`) is not converted yet.
func readableObject(object map[string]any) (value, problem string) {
	if object["type"] == "doc" {
		return "", richTextProblem
	}

	// The keys display text is taken from, in order of preference. An object's
	// id and self (its API URL) are never shown.
	for _, key := range []string{"displayName", "name", "value", "key"} {
		if item, ok := object[key]; ok && item != nil {
			return readable(item)
		}
	}

	return "", unreadableProblem
}

// formatNumber writes a number without an exponent or a trailing ".0": 3.0 is
// "3", 2.5 is "2.5". Whole numbers that fit in an int64 keep every digit.
func formatNumber(number json.Number) string {
	if whole, err := number.Int64(); err == nil {
		return strconv.FormatInt(whole, 10)
	}

	if float, err := number.Float64(); err == nil {
		return strconv.FormatFloat(float, 'f', -1, 64)
	}

	return number.String()
}
