package main

import (
	"fmt"
	"io"
	"strings"
	"text/tabwriter"

	flag "github.com/spf13/pflag"
)

const (
	HelpFlag    = "help"
	HelpCommand = "help"
)

// helpFlagGroups are the flags shown in the help, grouped by what they're for
var helpFlagGroups = []struct {
	title string
	names []string
}{
	{"Commit without the wizard (for scripts and AI agents)", []string{TypeFlag, MessageFlag, ScopeFlag, BodyFlag, BreakingFlag, BreakingDescriptionFlag, TicketFlag, CoauthorFlag, DryRunFlag}},
	{"Wizard", []string{"skip-intro", "skip-breaking-change"}},
	{"Other", []string{AsGitEditor, JSONFlag, "debug", HelpFlag, "version"}},
}

// printHelp writes the help for meteor: how to run it, its flags, and how scripts and agents should use it
func printHelp(w io.Writer) {
	var s strings.Builder
	s.WriteString(`meteor writes conventional commit messages that follow your config, then commits them.
Use it wherever you'd run git commit.

Usage:
  meteor [flags] [-- <git commit flags>]
      Write the commit with the interactive wizard.
  meteor --type <type> --message <message> [flags] [-- <git commit flags>]
      Commit without the wizard, e.g. from a script or an AI agent.
  meteor rules [--json]
      Show the commit conventions for this repo: types, scopes, boards and limits.
  meteor lint <file | ->
      Check a commit message from a file or stdin against them, e.g. in a commit-msg hook.
  meteor help
      Show this help.
`)

	for _, group := range helpFlagGroups {
		fmt.Fprintf(&s, "\n%s:\n", group.title)
		writeFlags(&s, group.names)
	}

	s.WriteString(`
For scripts and AI agents:
  1. Run "meteor rules --json" to see the allowed types, scopes, boards and limits.
  2. Check the message with --dry-run:
       meteor --type feat --scope api --message "add login" --dry-run
  3. Commit by running the same command without --dry-run. Put flags for git commit after --:
       meteor --type fix --message "handle empty input" --body "Explain why" -- --signoff
  If a value isn't allowed, meteor exits with status 1 and an error listing the valid options.
  When a board is configured and --ticket isn't passed, the ticket in the branch name is used.
  Without a terminal, meteor never starts the wizard.

Config is read from .meteor.json in the repo or a parent directory, or ~/.config/meteor/config.json.
More at https://github.com/stefanlogue/meteor
`)

	_, _ = io.WriteString(w, s.String())
}

// writeFlags writes the named flags with their shorthands, value types and descriptions, lined up in columns
func writeFlags(w io.Writer, names []string) {
	tw := tabwriter.NewWriter(w, 0, 0, 3, ' ', 0)
	for _, name := range names {
		f := flag.Lookup(name)
		if f == nil {
			continue
		}
		shorthand := "    "
		if f.Shorthand != "" {
			shorthand = "-" + f.Shorthand + ", "
		}
		// repeatable flags are shown with the type of each value, e.g. "--coauthor string" rather than "stringArray"
		valueName, usage := flag.UnquoteUsage(f)
		if valueName != "" {
			valueName = " " + strings.TrimSuffix(valueName, "Array")
		}
		fmt.Fprintf(tw, "  %s--%s%s\t%s\n", shorthand, f.Name, valueName, usage)
	}
	_ = tw.Flush()
}
