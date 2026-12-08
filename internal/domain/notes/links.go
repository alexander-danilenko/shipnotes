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
// links, but only for the ones GitHub confirmed, and a commit's ticket keys
// into Jira links. Empty maps and an empty jiraBaseURL change nothing.
type linker struct {
	baseURL      string
	pullRequests map[int]bool      // pull-request numbers that exist
	commits      map[string]string // short hash -> full hash, for commits that exist
	jiraBaseURL  string            // set only when ticket keys are linked
}

// rewrite returns text with every confirmed "(#123)" and short hash, and each
// of keys (the commit's own ticket keys), turned into a Markdown link. The
// passes always run in this order, pull requests, then hashes, then ticket
// keys, whatever order the preprocessors are listed in. Each pass skips the
// links the passes before it added, so nothing is linked twice.
func (l linker) rewrite(text string, keys []string) string {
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

	if l.jiraBaseURL != "" && len(keys) > 0 {
		reference := ticketReference(keys)
		text = outsideLinks(text, func(part string) string {
			return reference.ReplaceAllStringFunc(part, func(key string) string {
				return "[" + key + "](" + ticketURL(l.jiraBaseURL, strings.ToUpper(key)) + ")"
			})
		})
	}

	return text
}

// ticketReference matches any of keys as a whole word, in any case, since a
// case-insensitive ticket regex may have found "fe-1" for the key "FE-1". The
// word boundaries keep "FE-1" from matching inside "FE-12" or "XFE-1".
func ticketReference(keys []string) *regexp.Regexp {
	quoted := make([]string, len(keys))
	for i, key := range keys {
		quoted[i] = regexp.QuoteMeta(key)
	}

	return regexp.MustCompile(`(?i)\b(?:` + strings.Join(quoted, "|") + `)\b`)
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

// hasPullRequestReference reports whether any text holds a "(#123)" outside an
// existing link, so a range without one does not ask GitHub at all.
func hasPullRequestReference(texts []string) bool {
	found := false

	for _, text := range texts {
		// outsideLinks is the one place that knows what is already a link;
		// this change only looks at each part and returns it unchanged.
		outsideLinks(text, func(part string) string {
			found = found || pullRequestReference.MatchString(part)

			return part
		})
	}

	return found
}

// hashCandidates returns every distinct hash-like word in the texts outside an
// existing link, in first-seen order.
func hashCandidates(texts []string) []string {
	var candidates []string

	for _, text := range texts {
		// outsideLinks is the one place that knows what is already a link;
		// this change only collects each part's hashes and returns it unchanged.
		outsideLinks(text, func(part string) string {
			for _, hash := range shortHash.FindAllString(part, -1) {
				if !slices.Contains(candidates, hash) {
					candidates = append(candidates, hash)
				}
			}

			return part
		})
	}

	return candidates
}
