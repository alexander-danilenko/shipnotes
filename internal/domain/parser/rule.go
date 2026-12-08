package parser

import (
	"regexp"
	"slices"
)

// Rule is one compiled commit parser: a set of match conditions and the
// actions to run when they all hold.
//
// Each regex list is a condition only when it is non-empty; an empty list is
// left out of the match. A positive list (Subject, Body, TicketStatus, TicketTitle) holds
// when any of its regexes matches. A negated list (the *Not fields) holds only
// when none of its regexes matches. A rule with no conditions at all matches
// every commit, which makes it a catch-all.
type Rule struct {
	// Subject is matched against the first line of the commit message.
	Subject []*regexp.Regexp
	// SubjectNot holds when no regex matches the subject.
	SubjectNot []*regexp.Regexp
	// Body is matched against the full commit message.
	Body []*regexp.Regexp
	// BodyNot holds when no regex matches the body.
	BodyNot []*regexp.Regexp
	// TicketStatus holds when any ticket on the commit has a status that a
	// regex matches. A commit without tickets never matches it.
	TicketStatus []*regexp.Regexp
	// TicketStatusNot holds when no ticket on the commit has a status that a
	// regex matches. A commit without tickets always matches it.
	TicketStatusNot []*regexp.Regexp
	// TicketTitle holds when any ticket on the commit has a title that a
	// regex matches. A commit without tickets never matches it.
	TicketTitle []*regexp.Regexp
	// TicketTitleNot holds when no ticket on the commit has a title that a
	// regex matches. A commit without tickets always matches it.
	TicketTitleNot []*regexp.Regexp
	// AlreadyShipped, when set, must equal the commit's already-shipped flag.
	// It is a pointer so that "not set" (nil, no condition) differs from false
	// ("only commits that have not shipped").
	AlreadyShipped *bool
	// TicketFilterMismatch, when set, must equal the commit's filter-mismatch
	// flag: true for a commit carrying a ticket outside the Jira filter.
	TicketFilterMismatch *bool
	// Actions run in order when every condition holds.
	Actions []Action
}

// ActionKind names what an Action does.
type ActionKind int

const (
	// AddGroup adds the commit to the group named in Action.Group.
	AddGroup ActionKind = iota + 1
	// Skip removes the commit from the release notes and stops later rules.
	Skip
	// Break stops later rules for this commit; the current rule's remaining
	// actions still run.
	Break
)

// Action is one step a matching rule takes.
type Action struct {
	// Kind is what the action does.
	Kind ActionKind
	// Group is the group name, used only by AddGroup.
	Group string
}

func (r Rule) matches(in Input) bool {
	if r.AlreadyShipped != nil && *r.AlreadyShipped != in.AlreadyShipped {
		return false
	}

	if r.TicketFilterMismatch != nil && *r.TicketFilterMismatch != in.TicketFilterMismatch {
		return false
	}

	return holds(r.Subject, r.SubjectNot, in.Subject) &&
		holds(r.Body, r.BodyNot, in.Body) &&
		holds(r.TicketStatus, r.TicketStatusNot, in.TicketStatuses...) &&
		holds(r.TicketTitle, r.TicketTitleNot, in.TicketTitles...)
}

// holds checks one condition pair against the texts: the positive list must
// match (unless it is empty, meaning "no condition") and the negated list must
// not match.
func holds(positive, negated []*regexp.Regexp, texts ...string) bool {
	return (len(positive) == 0 || anyMatches(positive, texts...)) && !anyMatches(negated, texts...)
}

// anyMatches reports whether any regex matches any of the texts. It is false
// when either list is empty.
func anyMatches(regexes []*regexp.Regexp, texts ...string) bool {
	for _, re := range regexes {
		if slices.ContainsFunc(texts, re.MatchString) {
			return true
		}
	}

	return false
}
