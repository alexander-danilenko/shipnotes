package notes

import (
	"cmp"
	"context"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/alexander-danilenko/shipnotes/internal/domain/commit"
	"github.com/alexander-danilenko/shipnotes/internal/domain/issue"
	"github.com/alexander-danilenko/shipnotes/internal/domain/report"
	"github.com/alexander-danilenko/shipnotes/internal/domain/routing"
)

// Settings are the configured rules the builder follows. The caller translates
// its config into these values, so this package never imports the config.
type Settings struct {
	// TicketSubject finds ticket keys in a commit's subject. Nil means Jira is
	// off: no commit carries a ticket, and Jira is never asked for anything.
	TicketSubject *regexp.Regexp
	// TicketBody, when set, also finds ticket keys in the full commit message.
	TicketBody *regexp.Regexp
	// Rules are the routing rules, in config order.
	Rules []routing.Rule
	// Groups are the configured group names; their order is the output order.
	Groups []string
	// Projects are the configured Jira projects; their order is the output order.
	Projects []ProjectName
	// Coordinates are the GitHub and Jira addresses the model's links are built on.
	Coordinates Coordinates
	// GeneratedAt is the time written as the notes' generation time; zero
	// leaves it empty.
	GeneratedAt time.Time
	// GithubLinks turns each "(#123)" and short commit hash in a commit's
	// topic and body into a Markdown link, when the GitHub index knows that
	// pull request or commit.
	GithubLinks bool
	// ReplaceTicketLinks turns each of a commit's own ticket keys in its topic
	// and body into a Markdown link to the ticket. No request checks that the
	// ticket exists.
	ReplaceTicketLinks bool
}

// ProjectName gives a Jira project its display title.
type ProjectName struct {
	Key   string
	Title string
}

// Builder assembles the shipnotes model. Build one with NewBuilder.
type Builder struct {
	issues   issue.Provider
	github   GithubIndex
	reporter report.Reporter
	settings Settings
}

// NewBuilder wires the builder with its ticket provider, GitHub index, progress
// reporter and settings. The provider may be nil when Jira is off
// (TicketSubject is nil); the index may be nil when neither replace setting is on.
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

	tickets, err := b.loadTickets(ctx, sortedSet(rangeKeys), filterKeys)
	if err != nil {
		return ReleaseNotes{}, err
	}

	resolved := resolveTickets(rangeKeys, filterKeys, tickets, b.settings.Projects)

	kept := b.classify(commits, keysByCommit, resolved)

	var texts []string
	for _, k := range kept {
		texts = append(texts, k.commit.Topic, k.commit.Message)
	}

	links, err := b.githubLinks(ctx, texts)
	if err != nil {
		return ReleaseNotes{}, err
	}

	if b.settings.ReplaceTicketLinks {
		links.jiraBaseURL = b.settings.Coordinates.JiraBaseURL
	}

	model := newModel(b.settings)
	for _, k := range kept {
		model.addCommit(k, resolved, b.settings.Coordinates, links)
	}

	// Missing tickets join the tickets index before it is ordered, so they get
	// the same ticket order and projects as every other ticket.
	model.addMissingTickets(filterKeys, resolved, b.settings.Coordinates.JiraBaseURL)
	model.GroupsOrder = orderNames(model.Groups, b.settings.Groups)
	model.setTicketsOrder()
	model.addProjects(b.settings.Projects, resolved)

	return model, nil
}

// keptCommit is a commit the routing rules kept, with the groups it joined and all
// of its ticket keys (never nil).
type keptCommit struct {
	commit commit.Commit
	groups []string
	keys   []string
}

// classify runs every commit through the routing rules, and returns the commits that
// are not skipped, in order. They are collected before
// any is added to the model so the GitHub index is asked once for the range.
func (b *Builder) classify(
	commits []commit.Commit, keysByCommit map[string][]string, resolved map[string]resolvedTicket,
) []keptCommit {
	var kept []keptCommit

	for _, c := range commits {
		keys := keysByCommit[c.CanonicalHash]

		routed := routing.Commit{Subject: c.Topic, Body: c.Message, AlreadyShipped: c.IsAlreadyShipped}

		// Every ticket the commit carries counts, inside the filter or not, and
		// its project is the one the notes show for it.
		for _, key := range keys {
			routed.Tickets = append(routed.Tickets, resolved[key].routingTicket())
		}

		result := routing.Classify(b.settings.Rules, routed)
		if result.Skipped {
			continue
		}

		// keys is non-nil so a commit with no tickets writes "tickets": [].
		kept = append(kept, keptCommit{commit: c, groups: result.Groups, keys: append([]string{}, keys...)})
	}

	return kept
}

// githubLinks asks the GitHub index which pull requests and commits named in
// the texts exist, when the github_markdown_links preprocessor is on. Turned
// off (or with no index) it returns a linker that changes nothing and asks
// nothing.
func (b *Builder) githubLinks(ctx context.Context, texts []string) (linker, error) {
	links := linker{baseURL: b.settings.Coordinates.GithubBaseURL}
	if b.github == nil || !b.settings.GithubLinks {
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

// newModel returns a model with no commits, whose lists and maps are all
// non-nil, stamped with the generation time and repository address.
func newModel(settings Settings) ReleaseNotes {
	generatedAt := ""
	if !settings.GeneratedAt.IsZero() {
		generatedAt = settings.GeneratedAt.Format(time.RFC3339)
	}

	return ReleaseNotes{
		GeneratedAt:    generatedAt,
		RepositoryURL:  settings.Coordinates.GithubBaseURL,
		Commits:        map[string]Commit{},
		CommitsOrder:   []string{},
		Groups:         map[string]Group{},
		GroupsOrder:    []string{},
		Ungrouped:      []string{},
		Projects:       map[string]Project{},
		ProjectsOrder:  []string{},
		Tickets:        map[string]Ticket{},
		TicketsOrder:   []string{},
		MissingTickets: []string{},
	}
}

// addCommit records one kept commit in the commits, groups and tickets.
func (m *ReleaseNotes) addCommit(
	kept keptCommit, resolved map[string]resolvedTicket, coords Coordinates, links linker,
) {
	c, groups, keys := kept.commit, kept.groups, kept.keys
	hash := c.CanonicalHash

	m.Commits[hash] = Commit{
		Hash:         hash,
		ShortHash:    c.Hash,
		URL:          commitURL(coords.GithubBaseURL, hash),
		Topic:        links.rewrite(c.Topic, keys),
		Body:         links.rewrite(c.Message, keys),
		Authors:      append([]string{}, c.Authors...),
		Groups:       append([]string{}, groups...),
		Tickets:      keys,
		PullRequests: pullRequests(c.Topic, coords.GithubBaseURL),
	}
	m.CommitsOrder = append(m.CommitsOrder, hash)

	if len(groups) == 0 {
		m.Ungrouped = append(m.Ungrouped, hash)
	}

	for _, name := range groups {
		group, ok := m.Groups[name]
		if !ok {
			group = Group{Commits: []string{}, Tickets: map[string][]string{}, TicketsOrder: []string{}}
		}

		group.Commits = append(group.Commits, hash)
		for _, key := range keys {
			group.Tickets[key] = append(group.Tickets[key], hash)
		}

		m.Groups[name] = group
	}

	for _, key := range keys {
		ticket, ok := m.Tickets[key]
		if !ok {
			ticket = resolved[key].modelTicket(coords.JiraBaseURL)
		}

		ticket.Commits = append(ticket.Commits, hash)
		m.Tickets[key] = ticket
	}
}

// setTicketsOrder fills tickets_order, oldest ticket first, and each group's
// tickets_order in the same order.
func (m *ReleaseNotes) setTicketsOrder() {
	m.TicketsOrder = orderTickets(m.Tickets)

	for name, group := range m.Groups {
		for _, key := range m.TicketsOrder {
			if _, ok := group.Tickets[key]; ok {
				group.TicketsOrder = append(group.TicketsOrder, key)
			}
		}

		m.Groups[name] = group
	}
}

// addProjects builds the projects from the model's tickets, which must already
// be ordered. A project's title is the resolved project title of its first
// ticket in that order, so a ticket Jira returned names the project before one
// it did not.
func (m *ReleaseNotes) addProjects(configured []ProjectName, resolved map[string]resolvedTicket) {
	for _, key := range m.TicketsOrder {
		projectKey := m.Tickets[key].Project

		project, ok := m.Projects[projectKey]
		if !ok {
			project = Project{Key: projectKey, Title: resolved[key].projectTitle, Tickets: []string{}}
		}

		project.Tickets = append(project.Tickets, key)
		m.Projects[projectKey] = project
	}

	declared := make([]string, len(configured))
	for i, project := range configured {
		declared[i] = project.Key
	}

	m.ProjectsOrder = orderNames(m.Projects, declared)
}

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

// addMissingTickets adds the filter's tickets that no commit in the range
// carries to the tickets index, and lists their keys, oldest first, as the
// missing tickets. A ticket is in the range when any commit carries it, counted
// before any routing rule skipped a commit, so a ticket whose commits were all
// skipped is not missing: its work is in the range, the config just hides it.
func (m *ReleaseNotes) addMissingTickets(filterKeys []string, resolved map[string]resolvedTicket, jiraBaseURL string) {
	missing := map[string]Ticket{}

	for _, key := range filterKeys {
		if resolved[key].inRange {
			continue
		}

		ticket := resolved[key].modelTicket(jiraBaseURL)
		ticket.MissingInRange = true
		missing[key] = ticket
	}

	maps.Copy(m.Tickets, missing)
	m.MissingTickets = orderTickets(missing)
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
	dash := strings.LastIndex(key, "-")
	if dash < 0 {
		return key, 0
	}

	number, err := strconv.Atoi(key[dash+1:])
	if err != nil {
		return key, 0
	}

	return key[:dash], number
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
