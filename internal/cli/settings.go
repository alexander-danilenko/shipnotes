package cli

import (
	"slices"

	"github.com/alexander-danilenko/shipnotes/internal/domain/notes"
	"github.com/alexander-danilenko/shipnotes/internal/domain/routing"
	"github.com/alexander-danilenko/shipnotes/internal/infrastructure/config"
)

// builderSettings turns the validated config into the builder's settings. The
// config has already passed gate 3, so its routing conditions are built and
// its Jira regexes compile; an error here would mean validation missed one,
// and is returned rather than panicking.
func builderSettings(cfg config.Config) (notes.Settings, error) {
	var settings notes.Settings

	for _, group := range cfg.Groups {
		settings.Groups = append(settings.Groups, group.Name)
	}

	for _, configured := range cfg.Routing {
		settings.Rules = append(settings.Rules, ruleFrom(configured))
	}

	// The fail_on values are spelled like the notes' gate checks.
	for _, check := range cfg.FailOn {
		settings.FailOn = append(settings.FailOn, notes.GateCheck(check))
	}

	// With Jira off there are no tickets: a nil TicketSubject tells the builder so.
	if !cfg.Jira.Enabled {
		return settings, nil
	}

	var err error

	if settings.TicketSubject, err = routing.ParseRegex(cfg.Jira.CommitSubjectRegex); err != nil {
		return notes.Settings{}, err
	}

	if cfg.Jira.CommitBodyRegex != "" {
		if settings.TicketBody, err = routing.ParseRegex(cfg.Jira.CommitBodyRegex); err != nil {
			return notes.Settings{}, err
		}
	}

	settings.ReplaceTicketLinks = slices.Contains(cfg.Preprocessors, config.PreprocessorJiraLinks)

	for _, project := range cfg.Jira.Projects {
		settings.Projects = append(settings.Projects, notes.ProjectName{Key: project.Key, Title: project.Name})
	}

	return settings, nil
}

// ruleFrom turns one configured routing rule into a domain rule. The config
// already built its conditions and its id; only the action kinds are mapped here.
func ruleFrom(configured config.Rule) routing.Rule {
	kinds := map[config.ActionKind]routing.ActionKind{
		config.ActionAddGroup: routing.AddGroup,
		config.ActionSkip:     routing.Skip,
		config.ActionBreak:    routing.Break,
		config.ActionTag:      routing.Tag,
		config.ActionFail:     routing.Fail,
	}

	rule := routing.Rule{ID: configured.ID, Name: configured.Name, When: configured.When}

	for _, action := range configured.Actions {
		rule.Actions = append(rule.Actions, routing.Action{
			Kind: kinds[action.Kind], Group: action.Group, Tag: action.Tag, Reason: action.Reason,
		})
	}

	return rule
}
