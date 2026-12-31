package jira

import (
	"encoding/json"
	"testing"
)

func TestFieldValue(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		raw         string
		wantValue   string
		wantProblem string
	}{
		{name: "missing", raw: "", wantValue: ""},
		{name: "null", raw: `null`, wantValue: ""},
		{name: "string", raw: `"Payments"`, wantValue: "Payments"},
		{name: "datetime as Jira sends it", raw: `"2026-01-15T10:30:00.000+0000"`, wantValue: "2026-01-15T10:30:00.000+0000"},
		{name: "whole number written as float", raw: `3.0`, wantValue: "3"},
		{name: "fraction", raw: `2.5`, wantValue: "2.5"},
		{name: "large whole number keeps its digits", raw: `12345678901234567`, wantValue: "12345678901234567"},
		{name: "exponent", raw: `1e3`, wantValue: "1000"},
		{name: "bool", raw: `false`, wantValue: "false"},
		{name: "option", raw: `{"self":"https://x/1","value":"High","id":"1"}`, wantValue: "High"},
		{name: "user", raw: `{"accountId":"5b1","displayName":"Jane Smith","name":"jane"}`, wantValue: "Jane Smith"},
		{name: "version list", raw: `[{"id":"1","name":"1.2.0"},{"id":"2","name":"1.2.1"}]`, wantValue: "1.2.0, 1.2.1"},
		{name: "Flagged set", raw: `[{"self":"https://x/2","value":"Impediment","id":"10000"}]`, wantValue: "Impediment"},
		{name: "empty list", raw: `[]`, wantValue: ""},
		{name: "labels", raw: `["ui","backend"]`, wantValue: "ui, backend"},
		{name: "key only", raw: `{"id":"9","key":"PROJ"}`, wantValue: "PROJ"},
		{name: "object with no readable key", raw: `{"id":"9","self":"https://x/9"}`, wantProblem: unreadableProblem},
		{name: "rich text", raw: `{"type":"doc","version":1,"content":[]}`, wantProblem: richTextProblem},
		{name: "unreadable item spoils the list", raw: `[{"value":"A"},{"id":"2"}]`, wantProblem: unreadableProblem},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			value, problem := fieldValue(json.RawMessage(test.raw))
			if value != test.wantValue || problem != test.wantProblem {
				t.Errorf("fieldValue(%s) = %q, %q; want %q, %q", test.raw, value, problem, test.wantValue, test.wantProblem)
			}
		})
	}
}
