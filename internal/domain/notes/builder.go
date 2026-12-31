package notes

import (
	"context"
	"fmt"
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
	github   GithubIndex
	reporter report.Reporter
	settings Settings
}

// NewBuilder wires the builder with its GitHub index, progress reporter and
// settings. A nil index turns the github_markdown_links preprocessor off:
// "(#123)" and short hashes stay plain text. It must be an untyped nil, since a
// nil pointer stored in the interface does not equal nil.
func NewBuilder(github GithubIndex, reporter report.Reporter, settings Settings) *Builder {
	return &Builder{github: github, reporter: reporter, settings: settings}
}

// Build turns the range's commits, oldest first, into the model. A commit that
// is marked as filtered out is only counted, and located when it is evidence.
//
// filterKeys are the ticket keys the Jira filter query returned. Nil means no
// filter is set; a non-nil empty list means the query matched nothing, so every
// ticket is outside the release.
func (b *Builder) Build(ctx context.Context, commits []commit.Commit, filterKeys []string) (ReleaseNotes, error) {
	// With Jira off the empty settings find no ticket key, so together with no
	// filter keys they keep loadTickets from calling the missing provider.
	settings := b.settings
	if settings.Jira == nil {
		settings.Jira, filterKeys = &Jira{}, nil
	}

	jira := settings.Jira

	if filterKeys != nil && len(filterKeys) == 0 {
		// Printed first, so it follows the Jira client's "matched no issues".
		b.reporter.Warn("   No ticket counts as part of the release; every ticket gets match_filter: false.")
	}

	commits, filteredOut := b.selectCommits(commits, &settings.Run)

	keysByCommit := make(map[string][]string, len(commits))
	rangeKeys := map[string]bool{}

	for _, c := range commits {
		keys := jira.ticketKeys(c)
		keysByCommit[c.CanonicalHash] = keys

		for _, key := range keys {
			rangeKeys[key] = true
		}
	}

	loaded, err := jira.loadTickets(ctx, sortedSet(rangeKeys), filterKeys)
	if err != nil {
		return ReleaseNotes{}, err
	}

	resolved := resolveTickets(rangeKeys, filterKeys, loaded, jira)

	kept, skipped := b.classify(commits, keysByCommit, resolved)

	links, err := b.newLinker(ctx, kept, jira)
	if err != nil {
		return ReleaseNotes{}, err
	}

	where := evidenceLocations(kept, skipped, filteredOut)

	model := newModel(settings)
	for _, k := range kept {
		model.addCommit(k, resolved, b.settings.GithubBaseURL, links, where)
	}

	for _, s := range skipped {
		model.addSkippedCommit(s, b.settings.GithubBaseURL, where)
	}

	// Missing tickets join the tickets index before it is ordered, so they get
	// the same ticket order and projects as every other ticket.
	model.addMissingTickets(filterKeys, resolved)
	model.GroupsOrder = orderNames(model.Groups, b.settings.Groups)
	model.setTicketsOrder()
	model.addProjects(jira.Projects, resolved)
	model.addGateFailures(kept, b.settings.FailOn)

	return model, nil
}

// selectCommits splits the range into the commits the notes are built from and
// the filtered-out ones, records their numbers in run, and reports the numbers
// when the run selects by folder.
func (b *Builder) selectCommits(commits []commit.Commit, run *Run) (selected, filteredOut []commit.Commit) {
	for _, c := range commits {
		if c.FilteredOut {
			filteredOut = append(filteredOut, c)
		} else {
			selected = append(selected, c)
		}
	}

	run.CommitsInRange = len(commits)
	run.CommitsFilteredOut = len(filteredOut)
	run.CommitsSelected = len(selected)

	if len(run.Workdirs) > 0 {
		b.reporter.Dim(fmt.Sprintf(
			"   Commits: %d in the range, %d filtered out (no change in the selected folders), %d for the release notes",
			run.CommitsInRange, run.CommitsFilteredOut, run.CommitsSelected,
		))
	}

	return selected, filteredOut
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
// notes holds it, or that it is filtered out. A hash it does not list is
// outside the range.
func evidenceLocations(kept, skipped []routedCommit, filteredOut []commit.Commit) map[string]EvidenceLocation {
	where := make(map[string]EvidenceLocation, len(kept)+len(skipped)+len(filteredOut))

	for _, c := range filteredOut {
		where[c.CanonicalHash] = InFilteredOut
	}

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
func (b *Builder) newLinker(ctx context.Context, kept []routedCommit, jira *Jira) (linker, error) {
	links := linker{baseURL: b.settings.GithubBaseURL}
	if jira.ReplaceTicketLinks {
		links.jiraBaseURL = jira.BaseURL
	}

	if b.github == nil {
		return links, nil
	}

	var texts []string
	for _, k := range kept {
		texts = append(texts, k.commit.Topic, k.commit.Message)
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
func (j *Jira) ticketKeys(c commit.Commit) []string {
	return findKeys(j.TicketBody, c.Message, findKeys(j.TicketSubject, c.Topic, nil))
}

// findKeys appends the keys pattern finds in text to keys, skipping ones
// already there. When the pattern has a capture group, the key is the first
// group (so `/refs ([A-Z]+-[0-9]+)/` yields "FE-1", not "refs FE-1"); otherwise
// it is the whole match. Keys are upper-cased because Jira's keys always are,
// and a case-insensitive pattern may match "fe-1". A nil pattern finds nothing.
func findKeys(pattern *regexp.Regexp, text string, keys []string) []string {
	if pattern == nil {
		return keys
	}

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
func (j *Jira) loadTickets(ctx context.Context, rangeKeys, filterKeys []string) (map[string]issue.Issue, error) {
	keys := slices.Clone(rangeKeys)
	for _, key := range filterKeys {
		if !slices.Contains(keys, key) {
			keys = append(keys, key)
		}
	}

	if len(keys) == 0 {
		return map[string]issue.Issue{}, nil
	}

	loaded, err := j.Issues.LoadByKeys(ctx, keys)
	if err != nil {
		return nil, err
	}

	byKey := make(map[string]issue.Issue, len(loaded))
	for _, found := range loaded {
		byKey[found.Key] = found
	}

	return byKey, nil
}
