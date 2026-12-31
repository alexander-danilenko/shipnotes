package notes

import (
	"context"
	"regexp"
	"slices"
	"strings"

	"github.com/alexander-danilenko/shipnotes/internal/domain/commit"
	"github.com/alexander-danilenko/shipnotes/internal/domain/issue"
	"github.com/alexander-danilenko/shipnotes/internal/domain/report"
	"github.com/alexander-danilenko/shipnotes/internal/domain/routing"
)

// Builder assembles the shipnotes model. Build one with NewBuilder.
type Builder struct {
	issues   issue.Provider
	github   GithubIndex
	reporter report.Reporter
	settings Settings
}

// NewBuilder wires the builder with its ticket provider, GitHub index, progress
// reporter and settings. The provider may be nil when Jira is off
// (TicketSubject is nil). A nil index turns the github_markdown_links
// preprocessor off: "(#123)" and short hashes stay plain text. It must be an
// untyped nil, since a nil pointer stored in the interface does not equal nil.
func NewBuilder(issues issue.Provider, github GithubIndex, reporter report.Reporter, settings Settings) *Builder {
	return &Builder{issues: issues, github: github, reporter: reporter, settings: settings}
}

// Build turns the range's commits, oldest first, into the model.
//
// filterKeys are the ticket keys the Jira filter query returned. Nil means no
// filter is set; a non-nil empty list means the query matched nothing, so every
// ticket is outside the release.
func (b *Builder) Build(ctx context.Context, commits []commit.Commit, filterKeys []string) (ReleaseNotes, error) {
	// With Jira off there is no provider, and an empty key list keeps
	// loadTickets from ever calling it.
	if b.settings.TicketSubject == nil {
		filterKeys = nil
	}

	if filterKeys != nil && len(filterKeys) == 0 {
		// Printed first, so it follows the Jira client's "matched no issues".
		b.reporter.Warn("   No ticket counts as part of the release; every ticket gets match_filter: false.")
	}

	keysByCommit := make(map[string][]string, len(commits))
	rangeKeys := map[string]bool{}

	for _, c := range commits {
		keys := b.ticketKeys(c)
		keysByCommit[c.CanonicalHash] = keys

		for _, key := range keys {
			rangeKeys[key] = true
		}
	}

	loaded, err := b.loadTickets(ctx, sortedSet(rangeKeys), filterKeys)
	if err != nil {
		return ReleaseNotes{}, err
	}

	resolved := resolveTickets(rangeKeys, filterKeys, loaded, b.settings.Projects, b.settings.TicketFields)

	kept, skipped := b.classify(commits, keysByCommit, resolved)

	var texts []string
	for _, k := range kept {
		texts = append(texts, k.commit.Topic, k.commit.Message)
	}

	links, err := b.newLinker(ctx, texts)
	if err != nil {
		return ReleaseNotes{}, err
	}

	where := evidenceLocations(kept, skipped)

	model := newModel(b.settings)
	for _, k := range kept {
		model.addCommit(k, resolved, b.settings.Coordinates, links, where)
	}

	for _, s := range skipped {
		model.addSkippedCommit(s, b.settings.Coordinates.GithubBaseURL, where)
	}

	// Missing tickets join the tickets index before it is ordered, so they get
	// the same ticket order and projects as every other ticket.
	model.addMissingTickets(filterKeys, resolved, b.settings.Coordinates.JiraBaseURL)
	model.GroupsOrder = orderNames(model.Groups, b.settings.Groups)
	model.setTicketsOrder()
	model.addProjects(b.settings.Projects, resolved)
	model.addGateFailures(kept, b.settings.FailOn)

	return model, nil
}

// routedCommit is a commit the routing rules ran over, with the groups it
// joined, the tags it got, the gate failures its rules recorded, all of its
// ticket keys (never nil) and the steps of the rules that matched it.
type routedCommit struct {
	commit   commit.Commit
	groups   []string
	tags     []string
	failures []string
	keys     []string
	steps    []routing.Step
}

// classify runs every commit through the routing rules, and returns the commits
// that are kept and those a skip dropped, each in order. A skipped commit with
// a gate failure is kept, so the commit that blocks the release is never
// hidden and every gate failure names a commit in the notes. They are collected
// before any is added to the model so the GitHub index is asked once for the
// range.
func (b *Builder) classify(
	commits []commit.Commit, keysByCommit map[string][]string, resolved map[string]resolvedTicket,
) (kept, skipped []routedCommit) {
	for _, c := range commits {
		keys := keysByCommit[c.CanonicalHash]

		routed := routing.Commit{Subject: c.Topic, Body: c.Message, AlreadyShipped: c.IsAlreadyShipped()}

		// Every ticket the commit carries counts, inside the filter or not, and
		// its project is the one the notes show for it.
		for _, key := range keys {
			routed.Tickets = append(routed.Tickets, resolved[key].routingTicket())
		}

		result := routing.Classify(b.settings.Rules, routed)
		if result.Skipped && len(result.Failures) == 0 {
			skipped = append(skipped, routedCommit{commit: c, steps: result.Steps})

			continue
		}

		// keys is non-nil so a commit with no tickets writes "tickets": [].
		kept = append(kept, routedCommit{
			commit: c, groups: result.Groups, tags: result.Tags, failures: result.Failures,
			keys: append([]string{}, keys...), steps: result.Steps,
		})
	}

	return kept, skipped
}

// evidenceLocations says, for every commit in the range, which map of the
// notes holds it. A hash it does not list is outside the range.
func evidenceLocations(kept, skipped []routedCommit) map[string]EvidenceLocation {
	where := make(map[string]EvidenceLocation, len(kept)+len(skipped))

	for _, s := range skipped {
		where[s.commit.CanonicalHash] = InSkippedCommits
	}

	for _, k := range kept {
		where[k.commit.CanonicalHash] = InCommits
	}

	return where
}

// newLinker builds the linker that rewrites the kept commits' texts. With a
// GitHub index it asks which pull requests and commits named in the texts
// exist; with no index it asks nothing and links none of them. With
// ReplaceTicketLinks on it also links each commit's own ticket keys.
func (b *Builder) newLinker(ctx context.Context, texts []string) (linker, error) {
	links := linker{baseURL: b.settings.Coordinates.GithubBaseURL}
	if b.settings.ReplaceTicketLinks {
		links.jiraBaseURL = b.settings.Coordinates.JiraBaseURL
	}

	if b.github == nil {
		return links, nil
	}

	if hasPullRequestReference(texts) {
		found, err := b.github.PullRequests(ctx)
		if err != nil {
			return linker{}, err
		}

		links.pullRequests = found
	}

	if candidates := hashCandidates(texts); len(candidates) > 0 {
		found, err := b.github.Commits(ctx, candidates)
		if err != nil {
			return linker{}, err
		}

		links.commits = found
	}

	return links, nil
}

// ticketKeys returns the ticket keys a commit carries, upper-cased and
// de-duplicated in first-seen order: the subject's first, then the body's.
func (b *Builder) ticketKeys(c commit.Commit) []string {
	if b.settings.TicketSubject == nil {
		return nil
	}

	keys := findKeys(b.settings.TicketSubject, c.Topic, nil)
	if b.settings.TicketBody != nil {
		keys = findKeys(b.settings.TicketBody, c.Message, keys)
	}

	return keys
}

// findKeys appends the keys pattern finds in text to keys, skipping ones
// already there. When the pattern has a capture group, the key is the first
// group (so `/refs ([A-Z]+-[0-9]+)/` yields "FE-1", not "refs FE-1"); otherwise
// it is the whole match. Keys are upper-cased because Jira's keys always are,
// and a case-insensitive pattern may match "fe-1".
func findKeys(pattern *regexp.Regexp, text string, keys []string) []string {
	for _, match := range pattern.FindAllStringSubmatch(text, -1) {
		key := match[0]
		if len(match) > 1 {
			key = match[1]
		}

		key = strings.ToUpper(strings.TrimSpace(key))
		if key != "" && !slices.Contains(keys, key) {
			keys = append(keys, key)
		}
	}

	return keys
}

// loadTickets asks Jira for every ticket the commits carry and every ticket the
// filter returned, and indexes them by key. It makes no request when there is
// nothing to ask for, which is always the case with Jira off.
func (b *Builder) loadTickets(ctx context.Context, rangeKeys, filterKeys []string) (map[string]issue.Issue, error) {
	keys := slices.Clone(rangeKeys)
	for _, key := range filterKeys {
		if !slices.Contains(keys, key) {
			keys = append(keys, key)
		}
	}

	if len(keys) == 0 {
		return map[string]issue.Issue{}, nil
	}

	loaded, err := b.issues.LoadByKeys(ctx, keys)
	if err != nil {
		return nil, err
	}

	byKey := make(map[string]issue.Issue, len(loaded))
	for _, found := range loaded {
		byKey[found.Key] = found
	}

	return byKey, nil
}
