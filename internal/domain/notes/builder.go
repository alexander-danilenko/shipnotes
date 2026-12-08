package notes

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/alexander-danilenko/shipnotes/internal/domain/commit"
	"github.com/alexander-danilenko/shipnotes/internal/domain/issue"
	"github.com/alexander-danilenko/shipnotes/internal/domain/parser"
	"github.com/alexander-danilenko/shipnotes/internal/domain/report"
)

// Settings are the configured rules the builder follows. The caller translates
// its config into these values, so this package never imports the config.
type Settings struct {
	// TicketSubject finds ticket keys in a commit's subject. Nil means Jira is
	// off: no commit carries a ticket, and Jira is never asked for anything.
	TicketSubject *regexp.Regexp
	// TicketBody, when set, also finds ticket keys in the full commit message.
	TicketBody *regexp.Regexp
	// Rules are the commit parsers, in config order.
	Rules []parser.Rule
	// Groups are the configured group names; their order is the output order.
	Groups []string
	// Projects are the configured Jira projects; their order is the output order.
	Projects []ProjectName
	// Coordinates are the GitHub and Jira addresses the model's links are built on.
	Coordinates Coordinates
	// GeneratedAt is the time written as the notes' generation time; zero
	// leaves it empty.
	GeneratedAt time.Time
	// ReplacePullRequestLinks turns each "(#123)" in a commit's topic and body
	// into a Markdown link, when the GitHub index knows that pull request.
	ReplacePullRequestLinks bool
	// ReplaceHashLinks turns each short commit hash in a commit's topic and
	// body into a Markdown link, when the GitHub index knows that commit.
	ReplaceHashLinks bool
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
	if b.settings.TicketSubject == nil {
		filterKeys = nil // Jira is off: there are no tickets to filter or miss.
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

	var inFilter map[string]bool
	if filterKeys != nil {
		inFilter = toSet(filterKeys)
	}

	kept := b.classify(commits, keysByCommit, tickets, inFilter)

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
		model.addCommit(k, tickets, inFilter, b.settings.Coordinates, links)
	}

	// Missing tickets join the tickets index before it is ordered, so they get
	// the same ticket order and projects as every other ticket.
	model.addMissingTickets(filterKeys, rangeKeys, tickets, b.settings.Coordinates)
	model.GroupsOrder = orderNames(model.Groups, b.settings.Groups)
	model.setTicketsOrder()
	model.addProjects(b.settings.Projects, tickets)

	return model, nil
}

// keptCommit is a commit the parsers kept, with the groups it joined and all
// of its ticket keys (never nil).
type keptCommit struct {
	commit commit.Commit
	groups []string
	keys   []string
}

// classify runs every commit through the parsers, and returns the commits that
// are not skipped, in order. They are collected before
// any is added to the model so the GitHub index is asked once for the range.
func (b *Builder) classify(
	commits []commit.Commit, keysByCommit map[string][]string, tickets map[string]issue.Issue, inFilter map[string]bool,
) []keptCommit {
	var kept []keptCommit

	for _, c := range commits {
		keys := keysByCommit[c.CanonicalHash]

		result := parser.Classify(b.settings.Rules, parser.Input{
			Subject:        c.Topic,
			Body:           c.Message,
			TicketStatuses: statuses(keys, tickets),
			TicketTitles:   titles(keys, tickets),
			AlreadyShipped: c.IsAlreadyShipped,
			TicketFilterMismatch: slices.ContainsFunc(keys, func(key string) bool {
				return !matchesFilter(key, inFilter)
			}),
		})
		if result.Skipped {
			continue
		}

		// keys is non-nil so a commit with no tickets writes "tickets": [].
		kept = append(kept, keptCommit{commit: c, groups: result.Groups, keys: append([]string{}, keys...)})
	}

	return kept
}

// githubLinks asks the GitHub index which pull requests and commits named in
// the texts exist, for each replace setting that is on. Turned off (or with no
// index) it returns a linker that changes nothing and asks nothing.
func (b *Builder) githubLinks(ctx context.Context, texts []string) (linker, error) {
	links := linker{baseURL: b.settings.Coordinates.GithubBaseURL}
	if b.github == nil {
		return links, nil
	}

	if b.settings.ReplacePullRequestLinks && hasPullRequestReference(texts) {
		found, err := b.github.PullRequests(ctx)
		if err != nil {
			return linker{}, err
		}

		links.pullRequests = found
	}

	if b.settings.ReplaceHashLinks {
		if candidates := hashCandidates(texts); len(candidates) > 0 {
			found, err := b.github.Commits(ctx, candidates)
			if err != nil {
				return linker{}, err
			}

			links.commits = found
		}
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

	if len(rangeKeys) > 0 && len(loaded) == 0 {
		b.warnNoIssuesFound(rangeKeys)
	}

	byKey := make(map[string]issue.Issue, len(loaded))
	for _, found := range loaded {
		byKey[found.Key] = found
	}

	return byKey, nil
}

// warnNoIssuesFound explains a common credential mismatch: commits carried
// ticket keys, but Jira returned none of them.
func (b *Builder) warnNoIssuesFound(keys []string) {
	b.reporter.Warn("⚠️  Warning: No JIRA issues were retrieved despite finding JIRA keys in commits.")
	b.reporter.Warn("   This might indicate an email + API key mismatch in your JIRA credentials.")
	b.reporter.Warn(fmt.Sprintf("   Expected to find %d issues: %s", len(keys), strings.Join(keys, ", ")))
}

// matchesFilter reports whether the ticket key is in the filter query's
// result. With no filter (a nil set) every ticket matches.
func matchesFilter(key string, inFilter map[string]bool) bool {
	return inFilter == nil || inFilter[key]
}

// statuses returns the known statuses of the given tickets, for the parsers'
// ticket_status_label conditions. Every ticket the commit carries counts, inside
// the filter or not: the status is a fact about the commit's work.
func statuses(keys []string, tickets map[string]issue.Issue) []string {
	var found []string

	for _, key := range keys {
		if status := tickets[key].Status; status != "" {
			found = append(found, status)
		}
	}

	return found
}

// titles returns the known titles of the given tickets, for the parsers'
// ticket_title conditions. Like statuses, every ticket the commit carries counts.
func titles(keys []string, tickets map[string]issue.Issue) []string {
	var found []string

	for _, key := range keys {
		if title := tickets[key].Title; title != "" {
			found = append(found, title)
		}
	}

	return found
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
	kept keptCommit, tickets map[string]issue.Issue, inFilter map[string]bool, coords Coordinates, links linker,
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
			ticket = newTicket(key, tickets, coords, matchesFilter(key, inFilter))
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

// newTicket builds a ticket from what Jira returned for key, with no commits.
func newTicket(key string, tickets map[string]issue.Issue, coords Coordinates, matchFilter bool) Ticket {
	found := tickets[key]

	createdAt := ""
	if !found.Created.IsZero() {
		createdAt = found.Created.Format(time.RFC3339)
	}

	return Ticket{
		Key:         key,
		Project:     projectKey(key, found),
		Title:       found.Title,
		Status:      found.Status,
		CreatedAt:   createdAt,
		URL:         ticketURL(coords.JiraBaseURL, key),
		MatchFilter: matchFilter,
		Commits:     []string{},
	}
}

// projectKey is the ticket's project as Jira reports it, or the part of the key
// before its last dash when Jira did not return the ticket.
func projectKey(key string, found issue.Issue) string {
	if found.Project != "" {
		return found.Project
	}

	if dash := strings.LastIndex(key, "-"); dash > 0 {
		return key[:dash]
	}

	return key
}

// addProjects builds the projects from the model's tickets, which must already
// be ordered. A project's title is the configured one, else Jira's project name,
// else its key.
func (m *ReleaseNotes) addProjects(configured []ProjectName, tickets map[string]issue.Issue) {
	titles := map[string]string{}
	for _, project := range configured {
		titles[project.Key] = project.Title
	}

	for _, key := range m.TicketsOrder {
		projectKey := m.Tickets[key].Project

		project, ok := m.Projects[projectKey]
		if !ok {
			project = Project{Key: projectKey, Title: projectTitle(projectKey, titles, tickets[key]), Tickets: []string{}}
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

// projectTitle picks a project's display title.
func projectTitle(key string, configured map[string]string, found issue.Issue) string {
	switch {
	case configured[key] != "":
		return configured[key]
	case found.ProjectName != "":
		return found.ProjectName
	default:
		return key
	}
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
// missing tickets. rangeKeys holds every commit's keys from before any parser
// skipped a commit, so a ticket whose commits were all skipped is not missing:
// its work is in the range, the config just hides it.
func (m *ReleaseNotes) addMissingTickets(
	filterKeys []string, rangeKeys map[string]bool, tickets map[string]issue.Issue, coords Coordinates,
) {
	missing := map[string]Ticket{}

	for _, key := range filterKeys {
		if !rangeKeys[key] {
			ticket := newTicket(key, tickets, coords, true) // the filter returned it
			ticket.MissingInRange = true
			missing[key] = ticket
		}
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
