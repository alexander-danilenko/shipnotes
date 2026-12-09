package notes

import (
	"maps"
	"time"
)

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
