package conditions_test

import (
	"testing"

	"github.com/alexander-danilenko/shipnotes/internal/domain/routing/conditions"
)

func TestRegistryEntriesAreComplete(t *testing.T) {
	seen := map[string]bool{}

	for _, definition := range conditions.Registry {
		if definition.Key == "" || seen[definition.Key] {
			t.Errorf("key %q is empty or listed twice", definition.Key)
		}

		seen[definition.Key] = true

		if definition.Description == "" {
			t.Errorf("%s has no description", definition.Key)
		}

		hasRegex, hasBool := definition.Regex != nil, definition.Bool != nil

		switch definition.Value {
		case conditions.Regex:
			if !hasRegex || hasBool {
				t.Errorf("%s takes a regex, so it must set Regex and only Regex", definition.Key)
			}
		case conditions.Bool:
			if !hasBool || hasRegex {
				t.Errorf("%s takes a bool, so it must set Bool and only Bool", definition.Key)
			}
		default:
			t.Errorf("%s has unknown value kind %d", definition.Key, definition.Value)
		}
	}
}

func TestLookupFindsEveryRegisteredKey(t *testing.T) {
	for _, definition := range conditions.Registry {
		if got, ok := conditions.Lookup(definition.Key); !ok || got.Key != definition.Key {
			t.Errorf("Lookup(%q) = %v, %v", definition.Key, got.Key, ok)
		}
	}

	if _, ok := conditions.Lookup("subjet"); ok {
		t.Error("Lookup found a key that is not registered")
	}
}
