package config

// Preprocessor names one step that rewrites the commit text after routing and
// before the output is built. Listing a name turns the step on.
type Preprocessor string

// The preprocessors.
const (
	// PreprocessorGithubLinks turns "(#123)" and short commit hashes into
	// Markdown links, for pull requests and commits that exist on GitHub.
	PreprocessorGithubLinks Preprocessor = "github_markdown_links"
	// PreprocessorJiraLinks turns a commit's own ticket keys into Markdown
	// links to the tickets.
	PreprocessorJiraLinks Preprocessor = "jira_markdown_links"
)
