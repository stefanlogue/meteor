package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	flag "github.com/spf13/pflag"
)

const (
	LintCommand = "lint"
	stdinPath   = "-"
)

var (
	// templateParts maps the parts of a converted message template to the regular expressions that match them
	templateParts = []struct {
		part    string
		pattern string
	}{
		{"{{if .Scope}}({{.Scope}}){{end}}", `(?:\((?P<scope>[^()]+)\))?`},
		{"{{if .IsBreakingChange}}!{{end}}", `!?`},
		{"{{.Type}}", `(?P<type>[^\s()!:<>]+)`},
		{"{{.TicketNumber}}", `(?P<ticket>[^\s()!:<>]+)`},
		{"{{.Message}}", `(?P<message>\S.*)`},
	}
	// gitGeneratedTitles are the starts of commit titles that git writes itself, which don't follow the templates
	gitGeneratedTitles = []string{"Merge ", `Revert "`, "fixup! ", "squash! ", "amend! "}
	trailerRegex       = regexp.MustCompile(`^([A-Za-z0-9-]+|BREAKING CHANGE): \S`)
)

// isSubcommand reports whether meteor was run as "meteor <name>", rather than being passed the name for git after "--"
func isSubcommand(args []string, name string) bool {
	return len(args) > 0 && args[0] == name && flag.CommandLine.ArgsLenAtDash() != 0
}

// lintFilePath returns the absolute path of the commit message file passed to "meteor lint",
// or "-" to read the message from stdin
func lintFilePath(args []string) (string, error) {
	if len(args) != 2 {
		return "", fmt.Errorf("usage: meteor %s <commit message file>, or - to read from stdin", LintCommand)
	}
	if args[1] == stdinPath {
		return stdinPath, nil
	}
	return filepath.Abs(args[1])
}

// runLint checks the commit message in the file against the config, exiting with an error listing everything wrong with it
func runLint(config LoadConfigReturn, path string) {
	var contents []byte
	var err error
	if path == stdinPath {
		contents, err = io.ReadAll(os.Stdin)
	} else {
		contents, err = os.ReadFile(filepath.Clean(path))
	}
	if err != nil {
		fail(ErrorString, err)
	}

	errs := lintMessage(config, string(contents), getCommentChar())
	if len(errs) == 0 {
		return
	}
	var s strings.Builder
	s.WriteString("The commit message doesn't follow this repo's commit conventions:")
	for _, err := range errs {
		fmt.Fprintf(&s, "\n  - %s", err)
	}
	fail("%s", s.String())
}

// lintMessage checks a commit message against the config, returning everything wrong with it
func lintMessage(config LoadConfigReturn, contents, commentChar string) []error {
	title, body := parseCommitMessage(contents, commentChar)
	if title == "" {
		return []error{errors.New("the commit message is empty")}
	}
	for _, prefix := range gitGeneratedTitles {
		if strings.HasPrefix(title, prefix) {
			return nil
		}
	}

	errs := lintTitle(config, title)
	if err := validateBodyLength(config, bodyWithoutTrailers(body)); err != nil {
		errs = append(errs, err)
	}
	return errs
}

// lintTitle checks the commit title matches one of the message templates, and that its parts are allowed by the config.
// The ticket template is tried first when boards are configured, as a title with a ticket can also match the other template
func lintTitle(config LoadConfigReturn, title string) []error {
	templates := []string{config.MessageTemplate, config.MessageWithTicketTemplate}
	formats := []string{fmt.Sprintf("%q", describeTemplate(config.MessageTemplate))}
	if len(config.Boards) > 0 {
		templates = []string{config.MessageWithTicketTemplate, config.MessageTemplate}
		formats = append(formats, fmt.Sprintf("%q", describeTemplate(config.MessageWithTicketTemplate)))
	}

	var firstErrs []error
	for _, tmpl := range templates {
		re, err := templateRegexp(tmpl)
		if err != nil {
			return []error{err}
		}
		match := re.FindStringSubmatch(title)
		if match == nil {
			continue
		}
		errs := validateTitleParts(config, title, re, match)
		if len(errs) == 0 {
			return nil
		}
		if firstErrs == nil {
			firstErrs = errs
		}
	}
	if firstErrs == nil {
		return []error{fmt.Errorf("commit title %q doesn't match the format %s", title, strings.Join(formats, " or "))}
	}
	return firstErrs
}

// validateTitleParts checks the parts of a title matched by a template's regular expression are allowed by the config
func validateTitleParts(config LoadConfigReturn, title string, re *regexp.Regexp, match []string) []error {
	part := func(name string) string {
		if i := re.SubexpIndex(name); i >= 0 {
			return match[i]
		}
		return ""
	}

	var errs []error
	if err := validateType(config, part("type")); err != nil {
		errs = append(errs, err)
	}
	if err := validateScope(config, part("scope")); err != nil {
		errs = append(errs, err)
	}
	if ticket := part("ticket"); ticket != "" {
		if _, _, err := resolveTicket(config, ticket, noBranchTicket); err != nil {
			errs = append(errs, err)
		}
	}
	if err := validateTitleLength(config, title); err != nil {
		errs = append(errs, err)
	}
	return errs
}

// templateRegexp converts a message template into a regular expression matching the titles it produces
func templateRegexp(tmpl string) (*regexp.Regexp, error) {
	var pattern strings.Builder
	pattern.WriteString("^")
	for rest := tmpl; rest != ""; {
		matched := false
		for _, p := range templateParts {
			if strings.HasPrefix(rest, p.part) {
				pattern.WriteString(p.pattern)
				rest = rest[len(p.part):]
				matched = true
				break
			}
		}
		if matched {
			continue
		}
		if strings.HasPrefix(rest, "{{") {
			return nil, fmt.Errorf("can't lint against the message template %q", tmpl)
		}
		pattern.WriteString(regexp.QuoteMeta(rest[:1]))
		rest = rest[1:]
	}
	pattern.WriteString("$")
	return regexp.Compile(pattern.String())
}

// describeTemplate returns the format a message template produces, for showing to people and agents, e.g. "TYPE(SCOPE): MESSAGE"
func describeTemplate(tmpl string) string {
	description, err := renderMessage(LoadConfigReturn{MessageTemplate: tmpl}, Commit{
		Type:         "TYPE",
		Scope:        "SCOPE",
		TicketNumber: "TICKET",
		Message:      "MESSAGE",
	})
	if err != nil {
		return tmpl
	}
	return description
}

// noBranchTicket never finds a ticket, for checking tickets without falling back to the one in the branch name
func noBranchTicket(string) string {
	return ""
}

// bodyWithoutTrailers returns the body without its trailers (e.g. Co-authored-by), which aren't counted towards
// the body character limit, matching the wizard, which adds coauthors after the body has been written
func bodyWithoutTrailers(body string) string {
	paragraphs := strings.Split(body, "\n\n")
	for _, line := range strings.Split(paragraphs[len(paragraphs)-1], "\n") {
		if !trailerRegex.MatchString(line) {
			return body
		}
	}
	return strings.TrimSpace(strings.Join(paragraphs[:len(paragraphs)-1], "\n\n"))
}
