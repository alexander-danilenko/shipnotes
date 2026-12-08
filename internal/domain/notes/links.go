package notes

import (
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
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

// shortHash matches a word that could be a commit hash: 7 to 40 lowercase hex
// characters, the form git prints.
var shortHash = regexp.MustCompile(`\b[0-9a-f]{7,40}\b`)

// alreadyLinked matches the text a rewrite must not touch: an existing
// Markdown link, or any run of non-space characters holding a URL. Without it a
// hash inside a pasted commit URL would be linked again, breaking the URL.
var alreadyLinked = regexp.MustCompile(`\[[^\]]*\]\([^)\s]*\)|\S*://\S*`)

// linker rewrites pull-request references and commit hashes into Markdown
// links, but only for the ones GitHub confirmed. Empty maps change nothing.
type linker struct {
	baseURL      string
	pullRequests map[int]bool      // pull-request numbers that exist
	commits      map[string]string // short hash -> full hash, for commits that exist
}

// rewrite returns text with every confirmed "(#123)" and short hash turned
// into a Markdown link. Pull requests go first; the links they add are then
// skipped by the hash pass, so a seven-digit pull-request number is not
// linked twice.
func (l linker) rewrite(text string) string {
	if len(l.pullRequests) > 0 {
		text = outsideLinks(text, func(part string) string {
			return pullRequestReference.ReplaceAllStringFunc(part, func(reference string) string {
				digits := reference[2 : len(reference)-1] // "(#123)" -> "123"

				number, err := strconv.Atoi(digits)
				if err != nil || !l.pullRequests[number] {
					return reference
				}

				return "[" + reference + "](" + pullRequestURL(l.baseURL, digits) + ")"
			})
		})
	}

	if len(l.commits) > 0 {
		text = outsideLinks(text, func(part string) string {
			return shortHash.ReplaceAllStringFunc(part, func(hash string) string {
				full, ok := l.commits[hash]
				if !ok {
					return hash
				}

				return "[" + hash + "](" + commitURL(l.baseURL, full) + ")"
			})
		})
	}

	return text
}

// outsideLinks applies change to the parts of text that are not already a link
// or a URL, and keeps those parts as they are.
func outsideLinks(text string, change func(string) string) string {
	var out strings.Builder

	start := 0
	for _, span := range alreadyLinked.FindAllStringIndex(text, -1) {
		out.WriteString(change(text[start:span[0]]))
		out.WriteString(text[span[0]:span[1]])
		start = span[1]
	}

	out.WriteString(change(text[start:]))

	return out.String()
}

// partsOutsideLinks returns the pieces of text that are not already a link or
// a URL, in order.
func partsOutsideLinks(text string) []string {
	var parts []string

	start := 0
	for _, span := range alreadyLinked.FindAllStringIndex(text, -1) {
		parts = append(parts, text[start:span[0]])
		start = span[1]
	}

	return append(parts, text[start:])
}

// hasPullRequestReference reports whether any text holds a "(#123)" outside an
// existing link, so a range without one does not ask GitHub at all.
func hasPullRequestReference(texts []string) bool {
	for _, text := range texts {
		if slices.ContainsFunc(partsOutsideLinks(text), pullRequestReference.MatchString) {
			return true
		}
	}

	return false
}

// hashCandidates returns every distinct hash-like word in the texts outside an
// existing link, in first-seen order.
func hashCandidates(texts []string) []string {
	var candidates []string

	for _, text := range texts {
		for _, part := range partsOutsideLinks(text) {
			for _, hash := range shortHash.FindAllString(part, -1) {
				if !slices.Contains(candidates, hash) {
					candidates = append(candidates, hash)
				}
			}
		}
	}

	return candidates
}
