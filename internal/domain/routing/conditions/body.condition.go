package conditions

import (
	"regexp"

	"github.com/alexander-danilenko/shipnotes/internal/domain/routing"
)

// Body matches the whole commit message.
var Body = Definition{
	Key:         "body",
	Value:       Regex,
	Description: "The whole commit message matches the regex; use the m flag to anchor ^ and $ at each line.",
	Regex: func(re *regexp.Regexp) routing.Condition {
		return holdsFunc(func(commit routing.Commit) bool { return re.MatchString(commit.Body) })
	},
}
