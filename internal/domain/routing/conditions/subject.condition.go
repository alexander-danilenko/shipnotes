package conditions

import (
	"regexp"

	"github.com/alexander-danilenko/shipnotes/internal/domain/routing"
)

// Subject matches the first line of the commit message.
var Subject = Definition{
	Key:         "subject",
	Value:       Regex,
	Description: "The first line of the commit message matches the regex.",
	Regex: func(re *regexp.Regexp) routing.Condition {
		return holdsFunc(func(commit routing.Commit) bool { return re.MatchString(commit.Subject) })
	},
}
