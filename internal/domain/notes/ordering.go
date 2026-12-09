package notes

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// orderNames returns the keys of present in declared (config) order first, then
// the keys that were not declared, sorted. Declared names absent from present are
// left out: an empty group or project has nothing to show.
func orderNames[V any](present map[string]V, declared []string) []string {
	order := []string{}

	for _, name := range declared {
		if _, ok := present[name]; ok && !slices.Contains(order, name) {
			order = append(order, name)
		}
	}

	var rest []string

	for name := range present {
		if !slices.Contains(order, name) {
			rest = append(rest, name)
		}
	}

	slices.Sort(rest)

	return append(order, rest...)
}

// orderTickets orders ticket keys oldest ticket first (see compareTickets).
func orderTickets(tickets map[string]Ticket) []string {
	list := make([]Ticket, 0, len(tickets))
	for _, ticket := range tickets {
		list = append(list, ticket)
	}

	slices.SortFunc(list, compareTickets)

	keys := make([]string, len(list))
	for i, ticket := range list {
		keys[i] = ticket.Key
	}

	return keys
}

// compareTickets orders tickets by creation date, oldest first. A ticket with
// no known date (Jira did not return it) goes after the dated ones. Ties fall
// back to the key, comparing its number as a number so FE-9 precedes FE-10.
func compareTickets(a, b Ticket) int {
	if a.CreatedAt != b.CreatedAt {
		switch {
		case a.CreatedAt == "":
			return 1
		case b.CreatedAt == "":
			return -1
		}

		if byDate := compareTimes(a.CreatedAt, b.CreatedAt); byDate != 0 {
			return byDate
		}
	}

	return compareKeys(a.Key, b.Key)
}

// compareTimes compares two RFC 3339 timestamps. They are parsed rather than
// compared as text because each keeps Jira's own zone offset.
func compareTimes(a, b string) int {
	ta, errA := time.Parse(time.RFC3339, a)
	tb, errB := time.Parse(time.RFC3339, b)

	if errA != nil || errB != nil {
		return strings.Compare(a, b)
	}

	return ta.Compare(tb)
}

// compareKeys orders ticket keys by project, then by number.
func compareKeys(a, b string) int {
	projectA, numberA := splitKey(a)
	projectB, numberB := splitKey(b)

	return cmp.Or(strings.Compare(projectA, projectB), cmp.Compare(numberA, numberB), strings.Compare(a, b))
}

// splitKey splits "FE-12" into "FE" and 12. A key with no number gives 0.
func splitKey(key string) (string, int) {
	project, digits, found := strings.CutLast(key, "-")
	if !found {
		return key, 0
	}

	number, err := strconv.Atoi(digits)
	if err != nil {
		return key, 0
	}

	return project, number
}

// toSet turns a slice into a set for fast membership checks.
func toSet(keys []string) map[string]bool {
	set := make(map[string]bool, len(keys))
	for _, key := range keys {
		set[key] = true
	}

	return set
}

// sortedSet returns a set's members, sorted.
func sortedSet(set map[string]bool) []string {
	keys := make([]string, 0, len(set))
	for key := range set {
		keys = append(keys, key)
	}

	slices.Sort(keys)

	return keys
}
