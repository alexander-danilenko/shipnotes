// Package routing runs the routing rules from the config: an ordered list of
// rules, each a tree of conditions plus the actions to take when it holds. It
// decides which groups one commit joins, or that the commit is dropped. It is
// pure domain logic with no I/O: the config layer reads the rule tree, the cli
// builds Rule values from it, and the notes builder feeds each commit in.
package routing

import (
	"fmt"
	"regexp"
	"strings"
)

// ParseRegex compiles a regex written as /pattern/flags, the notation the
// config file uses (for example "/^fix/i"). The pattern sits between the first
// and the last slash, so a slash inside it needs no escaping. The flags may be
// any of i (case-insensitive), m (^ and $ match at each line) and s (. also
// matches a newline). Text that is not slash-delimited, an unknown flag, or a
// pattern Go's regexp engine rejects (such as a lookahead) returns an error.
func ParseRegex(literal string) (*regexp.Regexp, error) {
	last := strings.LastIndex(literal, "/")
	if !strings.HasPrefix(literal, "/") || last == 0 {
		return nil, fmt.Errorf("regex %q must be written as /pattern/flags, for example /^fix/i", literal)
	}

	pattern, flags := literal[1:last], literal[last+1:]

	for _, flag := range flags {
		if !strings.ContainsRune("ims", flag) {
			return nil, fmt.Errorf("regex %q has unknown flag %q; allowed flags are i, m and s", literal, string(flag))
		}
	}

	// Go's regexp takes flags as an inline "(?ims)" prefix on the pattern.
	if flags != "" {
		pattern = "(?" + flags + ")" + pattern
	}

	re, err := regexp.Compile(pattern)
	if err != nil {
		// RE2's own message names only the `(?!` it rejects; say what it means.
		for _, lookaround := range []string{"(?=", "(?!", "(?<=", "(?<!"} {
			if strings.Contains(pattern, lookaround) {
				return nil, fmt.Errorf("regex %q uses lookahead or lookbehind, which Go's regexp does not support: %w",
					literal, err)
			}
		}

		return nil, fmt.Errorf("regex %q is invalid: %w", literal, err)
	}

	return re, nil
}
