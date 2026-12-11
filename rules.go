package main

import (
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/stefanlogue/meteor/pkg/config"
)

const (
	RulesCommand = "rules"
	JSONFlag     = "json"
)

var jsonOutput bool

// rules are the commit conventions for the current repo, for agents (and people) to follow when committing
type rules struct {
	MessageFormat           string          `json:"messageFormat"`
	MessageWithTicketFormat string          `json:"messageWithTicketFormat,omitempty"`
	Types                   config.Prefixes `json:"types"`
	AllowCustomTypes        bool            `json:"allowCustomTypes"`
	Scopes                  []string        `json:"scopes"`
	AllowCustomScopes       bool            `json:"allowCustomScopes"`
	Boards                  []string        `json:"boards"`
	BranchTicket            string          `json:"branchTicket,omitempty"`
	TicketTrailer           string          `json:"ticketTrailer,omitempty"`
	CommitTitleCharLimit    int             `json:"commitTitleCharLimit"`
	CommitBodyCharLimit     int             `json:"commitBodyCharLimit"`
	CommitBodyLineLength    int             `json:"commitBodyLineLength"`
	Coauthors               []string        `json:"coauthors"`
}

// runRules prints the commit conventions for the current repo, as JSON if --json was passed
func runRules(config LoadConfigReturn, w io.Writer) {
	r, err := buildRules(config, getBranchTicketNumber, getComitters)
	if err != nil {
		fail(ErrorString, err)
	}
	if jsonOutput {
		err = writeRulesJSON(w, r)
	} else {
		err = writeRulesText(w, r)
	}
	if err != nil {
		fail(ErrorString, err)
	}
}

// buildRules gathers the commit conventions from the config.
// branchTicket returns the ticket number for a board from the current branch name, and committers returns the
// people who've committed to the repo, which are only listed as coauthors if readContributorsFromGit is set
func buildRules(config LoadConfigReturn, branchTicket func(board string) string, committers func(osArgs []string) ([]string, error)) (rules, error) {
	r := rules{
		MessageFormat:        describeTemplate(config.MessageTemplate),
		Types:                config.PrefixList,
		AllowCustomTypes:     config.AllowCustomPrefixes,
		Scopes:               []string{},
		AllowCustomScopes:    config.AllowCustomScopes || len(config.ScopeStrings) == 0,
		Boards:               []string{},
		CommitTitleCharLimit: config.CommitTitleCharLimit,
		CommitBodyCharLimit:  config.CommitBodyCharLimit,
		CommitBodyLineLength: config.CommitBodyLineLength,
		Coauthors:            []string{},
	}
	if len(config.ScopeStrings) > 0 {
		r.Scopes = config.ScopeStrings
	}

	if boards := configuredBoards(config); len(boards) > 0 {
		r.Boards = boards
		r.MessageWithTicketFormat = describeTemplate(config.MessageWithTicketTemplate)
		r.TicketTrailer = config.TicketTrailer
		_, r.BranchTicket, _ = resolveTicket(config, "", branchTicket)
	}

	for _, option := range config.Coauthors {
		r.Coauthors = append(r.Coauthors, option.Value)
	}
	if config.ReadContributorsFromGit {
		people, err := committers([]string{})
		if err != nil {
			return rules{}, err
		}
		for _, person := range people {
			if person != "" && !slices.Contains(r.Coauthors, person) {
				r.Coauthors = append(r.Coauthors, person)
			}
		}
	}

	return r, nil
}

// writeRulesJSON writes the rules as indented JSON, without escaping the angle brackets in formats and coauthors
func writeRulesJSON(w io.Writer, r rules) error {
	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	return encoder.Encode(r)
}

// writeRulesText writes the rules in a form for people to read
func writeRulesText(w io.Writer, r rules) error {
	var s strings.Builder
	fmt.Fprintf(&s, "Format: %s\n", r.MessageFormat)
	if r.MessageWithTicketFormat != "" {
		fmt.Fprintf(&s, "Format with a ticket: %s\n", r.MessageWithTicketFormat)
	}

	s.WriteString("\nTypes")
	if r.AllowCustomTypes {
		s.WriteString(" (others are allowed too)")
	}
	s.WriteString(":\n")
	for _, t := range r.Types {
		fmt.Fprintf(&s, "  %s - %s\n", t.T, t.D)
	}

	switch {
	case len(r.Scopes) == 0:
		s.WriteString("\nScopes: any\n")
	case r.AllowCustomScopes:
		fmt.Fprintf(&s, "\nScopes (others are allowed too): %s\n", strings.Join(r.Scopes, ", "))
	default:
		fmt.Fprintf(&s, "\nScopes: %s\n", strings.Join(r.Scopes, ", "))
	}

	if len(r.Boards) > 0 {
		fmt.Fprintf(&s, "Boards: %s\n", strings.Join(r.Boards, ", "))
	}
	if r.BranchTicket != "" {
		fmt.Fprintf(&s, "Ticket from the branch name: %s\n", r.BranchTicket)
	}
	if r.TicketTrailer != "" {
		fmt.Fprintf(&s, "Ticket trailer: %s: TICKET\n", r.TicketTrailer)
	}

	fmt.Fprintf(&s, "\nTitle limit: %d characters\n", r.CommitTitleCharLimit)
	if r.CommitBodyCharLimit > 0 {
		fmt.Fprintf(&s, "Body limit: %d characters\n", r.CommitBodyCharLimit)
	}
	if r.CommitBodyLineLength > 0 {
		fmt.Fprintf(&s, "Body is wrapped at: %d characters\n", r.CommitBodyLineLength)
	}

	if len(r.Coauthors) > 0 {
		s.WriteString("\nCoauthors:\n")
		for _, coauthor := range r.Coauthors {
			fmt.Fprintf(&s, "  %s\n", coauthor)
		}
	}

	_, err := io.WriteString(w, s.String())
	return err
}
