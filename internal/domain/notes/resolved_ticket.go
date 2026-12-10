package notes

import (
	"strings"
	"time"

	"github.com/alexander-danilenko/shipnotes/internal/domain/issue"
	"github.com/alexander-danilenko/shipnotes/internal/domain/routing"
)

// resolvedTicket is everything the builder derives about one ticket key, worked
// out once so that routing, the tickets index, the projects and the missing
// tickets all read the same answer.
type resolvedTicket struct {
	key          string
	title        string
	status       string
	projectKey   string
	projectTitle string
	// createdAt is the creation time as RFC 3339, empty when unknown.
	createdAt string
	// inFilter reports whether the filter query returned the ticket; with no
	// filter every ticket is in it.
	inFilter bool
	inRange  bool
	// fields are the configured Jira fields by alias, every alias present.
	fields map[string]string
}

// resolveTickets resolves every ticket the commits carry (rangeKeys) and every
// ticket the filter returned (filterKeys), from what Jira loaded. A nil
// filterKeys means no filter is set, so every ticket is in it; a non-nil empty
// one means the query matched nothing. fieldAliases are the configured Jira
// fields every ticket carries.
func resolveTickets(
	rangeKeys map[string]bool, filterKeys []string, loaded map[string]issue.Issue, configured []ProjectName,
	fieldAliases []string,
) map[string]resolvedTicket {
	var inFilter map[string]bool
	if filterKeys != nil {
		inFilter = toSet(filterKeys)
	}

	titles := configuredTitles(configured)
	resolved := make(map[string]resolvedTicket, len(rangeKeys)+len(filterKeys))

	resolve := func(key string) {
		found := loaded[key]
		project := projectKey(key, found)

		createdAt := ""
		if !found.Created.IsZero() {
			createdAt = found.Created.Format(time.RFC3339)
		}

		resolved[key] = resolvedTicket{
			key:          key,
			title:        found.Title,
			status:       found.Status,
			projectKey:   project,
			projectTitle: projectTitle(project, titles, found),
			createdAt:    createdAt,
			inFilter:     inFilter == nil || inFilter[key],
			inRange:      rangeKeys[key],
			fields:       ticketFields(fieldAliases, found.Fields),
		}
	}

	for key := range rangeKeys {
		resolve(key)
	}

	for _, key := range filterKeys {
		resolve(key)
	}

	return resolved
}

// routingTicket is the ticket as routing rules see it.
func (t resolvedTicket) routingTicket() routing.Ticket {
	return routing.Ticket{
		Status:      t.status,
		Title:       t.title,
		ProjectKey:  t.projectKey,
		ProjectName: t.projectTitle,
		InFilter:    t.inFilter,
	}
}

// modelTicket is the ticket as the notes show it, with no commits yet.
func (t resolvedTicket) modelTicket(jiraBaseURL string) Ticket {
	return Ticket{
		Key:         t.key,
		Project:     t.projectKey,
		Title:       t.title,
		Status:      t.status,
		CreatedAt:   t.createdAt,
		URL:         ticketURL(jiraBaseURL, t.key),
		MatchFilter: t.inFilter,
		Commits:     []string{},
		Tags:        []string{},
		Fields:      t.fields,
	}
}

// ticketFields gives every configured alias its loaded value, or "" when Jira
// did not return the field or the ticket, so a template never meets a missing key.
func ticketFields(aliases []string, loaded map[string]string) map[string]string {
	fields := make(map[string]string, len(aliases))
	for _, alias := range aliases {
		fields[alias] = loaded[alias]
	}

	return fields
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

// configuredTitles maps each configured project key to its display title.
func configuredTitles(configured []ProjectName) map[string]string {
	titles := make(map[string]string, len(configured))
	for _, project := range configured {
		titles[project.Key] = project.Title
	}

	return titles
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
