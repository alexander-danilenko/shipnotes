package markdown

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"text/template"
)

// templateName names every Markdown template, so Go's error messages read
// "template: markdown.template:3: …", pointing at the config key.
const templateName = "markdown.template"

// TemplateError is a template that does not parse, with the line inside the
// template where the parser stopped.
type TemplateError struct {
	Line    int
	Message string
}

func (e *TemplateError) Error() string {
	return fmt.Sprintf("template line %d: %s", e.Line, e.Message)
}

// parseErrorPattern splits Go's parse error text, "template: NAME:LINE: message".
// text/template has no structured parse error, so its text is the only source
// of the line; parse_test.go pins the format.
var parseErrorPattern = regexp.MustCompile(`^template: [^:]*:(\d+): (.*)$`)

// ParseTemplate parses a Markdown template with the functions every template
// may use. A key the data does not have is an execution error rather than the
// text "<no value>", so a typo in a key name cannot go unnoticed.
func ParseTemplate(text string) (*template.Template, error) {
	parsed, err := template.New(templateName).
		Option("missingkey=error").
		Funcs(template.FuncMap{"join": join}).
		Parse(text)
	if err == nil {
		return parsed, nil
	}

	match := parseErrorPattern.FindStringSubmatch(err.Error())
	if match == nil {
		return nil, err
	}

	line, convErr := strconv.Atoi(match[1])
	if convErr != nil {
		return nil, err
	}

	return nil, &TemplateError{Line: line, Message: match[2]}
}

// join writes a list's items separated by separator. The separator comes first
// so the list can be piped in: {{ $commit.authors | join ", " }}.
func join(separator string, items []any) string {
	texts := make([]string, len(items))
	for index, item := range items {
		texts[index] = fmt.Sprint(item)
	}

	return strings.Join(texts, separator)
}
