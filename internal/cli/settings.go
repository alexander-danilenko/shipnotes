package cli

import (
	"time"

	"github.com/alexander-danilenko/shipnotes/internal/domain/notes"
	"github.com/alexander-danilenko/shipnotes/internal/infrastructure/config"
)

// builderSettings builds the complete settings of the builder from the
// validated config, the resolved repository and the Jira settings that
// provideJira returned. The config has already passed gate 3, so its routing
// rules are complete.
func builderSettings(cfg config.Config, repository repositoryContext, jiraSettings *notes.Jira) notes.Settings {
	settings := notes.Settings{
		Jira:          jiraSettings,
		GithubBaseURL: repository.githubBaseURL,
		GeneratedAt:   time.Now(),
		Run:           repository.run,
	}

	for _, group := range cfg.Groups {
		settings.Groups = append(settings.Groups, group.Name)
	}

	for _, configured := range cfg.Routing {
		settings.Rules = append(settings.Rules, configured.Rule)
	}

	// The fail_on values are spelled like the notes' gate checks.
	for _, check := range cfg.FailOn {
		settings.FailOn = append(settings.FailOn, notes.GateCheck(check))
	}

	return settings
}
