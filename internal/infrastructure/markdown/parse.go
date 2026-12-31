package markdown

import (
	"fmt"
	"regexp"
	"strconv"

	"github.com/mitsuhiko/minijinja/minijinja-go/v3"
	"github.com/mitsuhiko/minijinja/minijinja-go/v3/syntax"
)

// templateName names every Markdown template, so minijinja's error messages
// read "… (at markdown.template line 3)", pointing at the config key. minijinja
// picks HTML escaping by file extension, and this name asks for none.
const templateName = "markdown.template"

// parseErrorPatterns split minijinja's parse error text into its line and its
// message. The library's parse error type is private, so the text is the only
// source of the line; parse_test.go pins both formats. The first one is an
// invalid character: its line is inside the message, and the "(line 1)" that
// minijinja puts at its end is always 1, so it must be tried first.
var parseErrorPatterns = []*regexp.Regexp{
	regexp.MustCompile(`^SyntaxError: syntax error at line (?P<line>\d+), col \d+: (?P<message>.*) \(line 1\)$`),
	regexp.MustCompile(`^SyntaxError: (?P<message>.*) \(line (?P<line>\d+)\)$`),
}

// ParseTemplate parses a Markdown template. Reading a key the data does not
// have is an error while rendering rather than an empty text, so a typo in a
// key name cannot go unnoticed.
func ParseTemplate(text string) (*minijinja.Template, error) {
	environment := minijinja.NewEnvironment()
	environment.SetUndefinedBehavior(minijinja.UndefinedStrict)
	// Without debug, an error while rendering does not say its line.
	environment.SetDebug(true)
	// Block tags keep the whitespace around them, as minijinja's documentation
	// describes, so a template trims it with {%- and -%}. Only the template's
	// last line break, which minijinja drops by default, is kept.
	environment.SetWhitespace(syntax.WhitespaceConfig{KeepTrailingNewline: true})

	parsed, err := environment.TemplateFromNamedString(templateName, text)
	if err == nil {
		return parsed, nil
	}

	for _, pattern := range parseErrorPatterns {
		match := pattern.FindStringSubmatch(err.Error())
		if match == nil {
			continue
		}

		line, convErr := strconv.Atoi(match[pattern.SubexpIndex("line")])
		if convErr != nil {
			return nil, err
		}

		return nil, &TemplateError{Line: line, Message: match[pattern.SubexpIndex("message")]}
	}

	return nil, err
}

// TemplateError is a template that does not parse, with the line inside the
// template where the parser stopped.
type TemplateError struct {
	Line    int
	Message string
}

func (e *TemplateError) Error() string {
	return fmt.Sprintf("template line %d: %s", e.Line, e.Message)
}
