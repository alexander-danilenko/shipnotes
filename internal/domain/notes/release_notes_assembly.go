package notes

import (
	"maps"
	"slices"
	"time"

	"github.com/alexander-danilenko/shipnotes/internal/domain/commit"
	"github.com/alexander-danilenko/shipnotes/internal/domain/routing"
)

// newModel returns a model with no commits, whose lists and maps are all
// non-nil, stamped with the generation time, the repository address and the run
// record. settings.Jira must not be nil.
func newModel(settings Settings) ReleaseNotes {
	generatedAt := ""
	if !settings.GeneratedAt.IsZero() {
		generatedAt = settings.GeneratedAt.Format(time.RFC3339)
	}

	run := settings.Run
	run.JiraFilterJQL = settings.Jira.FilterJQL
	run.Workdirs = append([]string{}, run.Workdirs...)

	rules, rulesOrder := indexRules(settings.Rules)

	return ReleaseNotes{
		GeneratedAt:         generatedAt,
		RepositoryURL:       settings.GithubBaseURL,
		Run:                 run,
		Commits:             map[string]Commit{},
		CommitsOrder:        []string{},
		SkippedCommits:      map[string]SkippedCommit{},
		SkippedCommitsOrder: []string{},
		Groups:              map[string]Group{},
		GroupsOrder:         []string{},
		Ungrouped:           []string{},
		Rules:               rules,
		RulesOrder:          rulesOrder,
		Projects:            map[string]Project{},
		ProjectsOrder:       []string{},
		Tickets:             map[string]Ticket{},
		TicketsOrder:        []string{},
		TicketFieldsOrder:   append([]string{}, settings.Jira.TicketFields...),
		MissingTickets:      []string{},
		GateFailures:        []GateFailure{},
	}
}

// indexRules lists every configured routing rule by id, in config order, each
// with no matched commits yet; recordSteps fills those in.
func indexRules(configured []routing.Rule) (map[string]Rule, []string) {
	rules := make(map[string]Rule, len(configured))
	order := make([]string, 0, len(configured))

	for index, rule := range configured {
		actions := make([]RuleAction, 0, len(rule.Actions))
		for _, action := range rule.Actions {
			actions = append(actions, RuleAction{
				Kind: string(action.Kind), Group: action.Group, Tag: action.Tag, Reason: action.Reason,
			})
		}

		rules[rule.ID] = Rule{
			ID: rule.ID, Name: rule.Name, Index: index, Actions: actions,
			Commits: []string{}, SkippedCommits: []string{},
		}
		order = append(order, rule.ID)
	}

	return rules, order
}

// addCommit records one kept commit in the commits, groups, rules and tickets;
// each of its tickets also takes the commit's tags.
func (m *ReleaseNotes) addCommit(
	kept routedCommit, resolved map[string]resolvedTicket, githubBaseURL string, links linker,
	where map[string]EvidenceLocation,
) {
	c, groups, keys := kept.commit, kept.groups, kept.keys
	hash := c.CanonicalHash

	m.Commits[hash] = Commit{
		Hash:            hash,
		ShortHash:       c.Hash,
		URL:             commitURL(githubBaseURL, hash),
		Topic:           links.rewrite(c.Topic, keys),
		Body:            links.rewrite(c.Message, keys),
		Authors:         append([]string{}, c.Authors...),
		Groups:          append([]string{}, groups...),
		Tags:            append([]string{}, kept.tags...),
		Tickets:         keys,
		PullRequests:    pullRequests(c.Topic, githubBaseURL),
		RoutedBy:        m.recordSteps(kept.steps, hash, false),
		AlreadyShipped:  c.IsAlreadyShipped(),
		ShippedEvidence: shippedEvidence(c.ShippedEvidence, githubBaseURL, where),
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
			ticket = resolved[key].modelTicket()
		}

		ticket.Commits = append(ticket.Commits, hash)

		for _, tag := range kept.tags {
			if !slices.Contains(ticket.Tags, tag) {
				ticket.Tags = append(ticket.Tags, tag)
			}
		}

		m.Tickets[key] = ticket
	}
}

// addSkippedCommit records one commit a skip dropped, with its raw text: the
// preprocessors do not run on it, and it joins no group and lists no ticket.
func (m *ReleaseNotes) addSkippedCommit(skipped routedCommit, githubBaseURL string, where map[string]EvidenceLocation) {
	c := skipped.commit
	hash := c.CanonicalHash

	m.SkippedCommits[hash] = SkippedCommit{
		Hash:            hash,
		ShortHash:       c.Hash,
		URL:             commitURL(githubBaseURL, hash),
		Topic:           c.Topic,
		Body:            c.Message,
		Authors:         append([]string{}, c.Authors...),
		RoutedBy:        m.recordSteps(skipped.steps, hash, true),
		AlreadyShipped:  c.IsAlreadyShipped(),
		ShippedEvidence: shippedEvidence(c.ShippedEvidence, githubBaseURL, where),
	}
	m.SkippedCommitsOrder = append(m.SkippedCommitsOrder, hash)
}

// recordSteps lists hash under each matching rule, in the rule's skipped or
// kept commits, and returns the steps as the commit's routed_by.
func (m *ReleaseNotes) recordSteps(steps []routing.Step, hash string, skipped bool) []RoutingStep {
	routedBy := make([]RoutingStep, 0, len(steps))

	for _, step := range steps {
		routedBy = append(routedBy, RoutingStep{
			Rule:          step.RuleID,
			AddedGroups:   append([]string{}, step.AddedGroups...),
			AddedTags:     append([]string{}, step.AddedTags...),
			AddedFailures: append([]string{}, step.AddedFailures...),
			Stopped:       step.Stopped,
		})

		rule := m.Rules[step.RuleID]
		if skipped {
			rule.SkippedCommits = append(rule.SkippedCommits, hash)
		} else {
			rule.Commits = append(rule.Commits, hash)
		}

		m.Rules[step.RuleID] = rule
	}

	return routedBy
}

// shippedEvidence turns a commit's evidence into the model's, adding each named
// commit's link and where in the notes it is: a hash where does not hold is
// outside the range, on the shipped ref.
func shippedEvidence(
	found []commit.ShippedEvidence, githubBaseURL string, where map[string]EvidenceLocation,
) []ShippedEvidence {
	evidence := make([]ShippedEvidence, 0, len(found))

	for _, entry := range found {
		location, inRange := where[entry.Hash]
		if !inRange {
			location = OnShippedRef
		}

		evidence = append(evidence, ShippedEvidence{
			Method: entry.Method, Hash: entry.Hash, ShortHash: entry.ShortHash,
			URL: commitURL(githubBaseURL, entry.Hash), Location: location, Ref: entry.Ref,
		})
	}

	return evidence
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

// addMissingTickets adds the filter's tickets that no commit in the range
// carries to the tickets index, and lists their keys, oldest first, as the
// missing tickets. A ticket is in the range when any commit carries it, counted
// before any routing rule skipped a commit, so a ticket whose commits were all
// skipped is not missing: its work is in the range, the config just hides it.
func (m *ReleaseNotes) addMissingTickets(filterKeys []string, resolved map[string]resolvedTicket) {
	missing := map[string]Ticket{}

	for _, key := range filterKeys {
		if resolved[key].inRange {
			continue
		}

		ticket := resolved[key].modelTicket()
		ticket.MissingInRange = true
		missing[key] = ticket
	}

	maps.Copy(m.Tickets, missing)
	m.MissingTickets = orderTickets(missing)
}

// addGateFailures lists the gate failures, in order: each kept commit's fail
// action reasons, oldest commit first; then, when failOn lists them, the
// Ungrouped commits and the missing tickets. It runs after the commits and
// missing tickets are in the model.
func (m *ReleaseNotes) addGateFailures(kept []routedCommit, failOn []GateCheck) {
	for _, k := range kept {
		for _, reason := range k.failures {
			m.GateFailures = append(m.GateFailures, GateFailure{
				Check: GateRule, Reason: reason, Commit: k.commit.CanonicalHash,
			})
		}
	}

	if slices.Contains(failOn, GateUngrouped) {
		for _, hash := range m.Ungrouped {
			m.GateFailures = append(m.GateFailures, GateFailure{
				Check: GateUngrouped, Reason: "commit is in no group", Commit: hash,
			})
		}
	}

	if slices.Contains(failOn, GateMissingTickets) {
		// A filtered-out commit in the range can carry the ticket.
		searched := "the range"
		if len(m.Run.Workdirs) > 0 {
			searched = "the selected folders"
		}

		for _, key := range m.MissingTickets {
			m.GateFailures = append(m.GateFailures, GateFailure{
				Check:  GateMissingTickets,
				Reason: "ticket is in the Jira filter but no commit in " + searched + " carries it",
				Ticket: key,
			})
		}
	}
}
