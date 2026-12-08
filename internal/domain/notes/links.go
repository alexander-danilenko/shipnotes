package notes

import (
	"net/url"
	"regexp"
	"strconv"
)

// pullRequestReference matches a pull-request reference like "(#123)", the
// form GitHub writes into squash-merge subjects.
var pullRequestReference = regexp.MustCompile(`\(#(\d+)\)`)

// commitURL is the commit's GitHub page, or "" when the repository is unknown.
func commitURL(githubBaseURL, hash string) string {
	if githubBaseURL == "" {
		return ""
	}

	return githubBaseURL + "/commit/" + hash
}

// pullRequestURL is the pull request's GitHub page, or "" when the repository
// is unknown.
func pullRequestURL(githubBaseURL, number string) string {
	if githubBaseURL == "" {
		return ""
	}

	return githubBaseURL + "/pull/" + number
}

// pullRequests returns the pull requests a topic refers to, in order, each
// listed once. Their URLs are "" when the repository is unknown.
func pullRequests(topic, githubBaseURL string) []PullRequest {
	found := []PullRequest{}
	seen := map[int]bool{}

	for _, match := range pullRequestReference.FindAllStringSubmatch(topic, -1) {
		number, err := strconv.Atoi(match[1])
		if err != nil || seen[number] {
			continue // a number too large for an int is not a real pull request
		}

		seen[number] = true
		found = append(found, PullRequest{Number: number, URL: pullRequestURL(githubBaseURL, match[1])})
	}

	return found
}

// ticketURL builds the "browse" URL for an issue key on the Jira site's scheme
// and host, or "" when the site is unknown. Only the scheme and host are kept
// because the browse page lives at the site root even when base_url has a path.
func ticketURL(jiraBaseURL, key string) string {
	if jiraBaseURL == "" {
		return ""
	}

	parsed, err := url.Parse(jiraBaseURL)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return jiraBaseURL + "/browse/" + key
	}

	return parsed.Scheme + "://" + parsed.Host + "/browse/" + key
}
