package main

import (
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/mattn/go-isatty"
	"github.com/stefanlogue/meteor/internal/util"
	cfg "github.com/stefanlogue/meteor/pkg/config"
)

const (
	TypeFlag                = "type"
	ScopeFlag               = "scope"
	MessageFlag             = "message"
	BodyFlag                = "body"
	BreakingFlag            = "breaking"
	BreakingDescriptionFlag = "breaking-description"
	TicketFlag              = "ticket"
	CoauthorFlag            = "coauthor"
	DryRunFlag              = "dry-run"
	noTicket                = "NONE"
)

// commitFlags holds the parts of the commit passed on the command line, for use without the wizard
type commitFlags struct {
	Type                string
	Scope               string
	Message             string
	Body                string
	BreakingDescription string
	Ticket              string
	Coauthors           []string
	IsBreaking          bool
	DryRun              bool
}

var (
	flags         commitFlags
	coauthorRegex = regexp.MustCompile(`^.+ <[^<>\s]+>$`)
)

// hasCommitFlags reports whether any of the flags for building a commit without the wizard were passed
func hasCommitFlags() bool {
	for _, name := range []string{TypeFlag, ScopeFlag, MessageFlag, BodyFlag, BreakingFlag, BreakingDescriptionFlag, TicketFlag, CoauthorFlag, DryRunFlag} {
		if util.IsFlagPassed(name) {
			return true
		}
	}
	return false
}

// isTerminal reports whether stdin is a terminal, which the wizard needs to run
func isTerminal() bool {
	fd := os.Stdin.Fd()
	return isatty.IsTerminal(fd) || isatty.IsCygwinTerminal(fd)
}

// runNonInteractive builds the commit from the command line flags and commits it,
// writes it to the commit message file when used as GIT_EDITOR, or prints it for a dry run
func runNonInteractive(config LoadConfigReturn, args []string, commitFile string) {
	if flags.DryRun && commitFile != "" {
		fail("--%s can't be used with --%s", DryRunFlag, AsGitEditor)
	}

	newCommit, err := buildCommitFromFlags(config, flags, getBranchTicketNumber)
	if err != nil {
		fail(ErrorString, err)
	}

	if flags.DryRun {
		fmt.Print(string(buildCommitFileContents(newCommit.Message, newCommit.Body)))
		return
	}

	if commitFile != "" {
		if err := os.WriteFile(commitFile, buildCommitFileContents(newCommit.Message, newCommit.Body), 0o600); err != nil {
			fail(ErrorString, err)
		}
		return
	}

	rawCommitCommand, printableCommitCommand := buildCommitCommand(newCommit.Message, newCommit.Body, args)
	if err := commit(rawCommitCommand); err != nil {
		fail("The commit failed: %s\nTo try again, run: %s", err, printableCommitCommand)
	}
}

// buildCommitFromFlags checks the flags against the config and builds the commit message and body from them.
// branchTicket returns the ticket number for a board from the current branch name, or an empty string if there isn't one
func buildCommitFromFlags(config LoadConfigReturn, f commitFlags, branchTicket func(board string) string) (Commit, error) {
	if f.Type == "" {
		return Commit{}, fmt.Errorf("--%s is required", TypeFlag)
	}
	if f.Message == "" {
		return Commit{}, fmt.Errorf("--%s is required", MessageFlag)
	}
	if err := validateType(config, f.Type); err != nil {
		return Commit{}, err
	}
	if err := validateScope(config, f.Scope); err != nil {
		return Commit{}, err
	}

	board, ticket, err := resolveTicket(config, f.Ticket, branchTicket)
	if err != nil {
		return Commit{}, err
	}

	// describing a breaking change makes the commit a breaking change, without --breaking needing to be passed too
	breakingDescription := strings.TrimSpace(f.BreakingDescription)
	newCommit := Commit{
		Board:                     board,
		TicketNumber:              ticket,
		Type:                      f.Type,
		Scope:                     f.Scope,
		Message:                   f.Message,
		IsBreakingChange:          f.IsBreaking || breakingDescription != "",
		BreakingChangeDescription: breakingDescription,
	}
	newCommit.Message, err = renderMessage(config, newCommit)
	if err != nil {
		return Commit{}, err
	}
	if err := validateTitleLength(config, newCommit.Message); err != nil {
		return Commit{}, err
	}

	body := strings.TrimSpace(f.Body)
	if err := validateBodyLength(config, body); err != nil {
		return Commit{}, err
	}
	if config.CommitBodyLineLength >= minimumCommitBodyLineLength {
		body = wordWrap(body, config.CommitBodyLineLength)
	}

	if err := validateCoauthors(f.Coauthors); err != nil {
		return Commit{}, err
	}
	newCommit.Coauthors = f.Coauthors
	newCommit.Body = cfg.AppendTrailers(body, buildTrailers(config, newCommit))

	return newCommit, nil
}

// validateType checks the type is one of the configured prefixes, unless custom prefixes are allowed
func validateType(config LoadConfigReturn, commitType string) error {
	if !config.AllowCustomPrefixes && !slices.Contains(config.Prefixes, commitType) {
		return fmt.Errorf("type %q is not allowed; valid types: %s", commitType, strings.Join(config.Prefixes, ", "))
	}
	return nil
}

// validateScope checks the scope is one of the configured scopes, unless there aren't any or custom scopes are allowed
func validateScope(config LoadConfigReturn, scope string) error {
	if scope != "" && len(config.ScopeStrings) > 0 && !config.AllowCustomScopes && !slices.Contains(config.ScopeStrings, scope) {
		return fmt.Errorf("scope %q is not allowed; valid scopes: %s", scope, strings.Join(config.ScopeStrings, ", "))
	}
	return nil
}

// validateTitleLength checks the whole first line of the commit fits within the title character limit
func validateTitleLength(config LoadConfigReturn, title string) error {
	if length := utf8.RuneCountInString(title); length > config.CommitTitleCharLimit {
		return fmt.Errorf("commit title %q is %d characters, over the limit of %d", title, length, config.CommitTitleCharLimit)
	}
	return nil
}

// validateBodyLength checks the body fits within the body character limit, if there is one
func validateBodyLength(config LoadConfigReturn, body string) error {
	if length := utf8.RuneCountInString(body); config.CommitBodyCharLimit > 0 && length > config.CommitBodyCharLimit {
		return fmt.Errorf("commit body is %d characters, over the limit of %d", length, config.CommitBodyCharLimit)
	}
	return nil
}

// resolveTicket returns the board and ticket number for the commit: the ticket passed on the command line,
// or one from the current branch name for any of the configured boards
func resolveTicket(config LoadConfigReturn, ticket string, branchTicket func(board string) string) (string, string, error) {
	boards := configuredBoards(config)

	if strings.EqualFold(ticket, noTicket) {
		return "", "", nil
	}

	if ticket == "" {
		for _, board := range boards {
			if found := branchTicket(board); found != "" {
				return board, found, nil
			}
		}
		return "", "", nil
	}

	if len(boards) == 0 {
		board, _, _ := strings.Cut(ticket, "-")
		return board, ticket, nil
	}
	for _, board := range boards {
		if len(ticket) > len(board)+1 && strings.EqualFold(ticket[:len(board)+1], board+"-") {
			return board, ticket, nil
		}
	}
	return "", "", fmt.Errorf("ticket %q doesn't match a configured board; valid boards: %s", ticket, strings.Join(boards, ", "))
}

// configuredBoards returns the boards in the config, apart from NONE, which means a commit without a ticket
func configuredBoards(config LoadConfigReturn) []string {
	var boards []string
	for _, option := range config.Boards {
		if option.Value != noTicket {
			boards = append(boards, option.Value)
		}
	}
	return boards
}

// validateCoauthors checks each coauthor is in the form "Name <email>"
func validateCoauthors(coauthors []string) error {
	for _, coauthor := range coauthors {
		if !coauthorRegex.MatchString(coauthor) {
			return fmt.Errorf(`coauthor %q must be in the form "Name <email>"`, coauthor)
		}
	}
	return nil
}
