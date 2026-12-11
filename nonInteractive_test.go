package main

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/charmbracelet/huh"
	"github.com/stefanlogue/meteor/pkg/config"
)

func testConfig() LoadConfigReturn {
	return LoadConfigReturn{
		MessageTemplate:           defaultMessageTemplate,
		MessageWithTicketTemplate: defaultMessageWithTicketTemplate,
		Prefixes:                  config.DefaultPrefixes,
		CommitTitleCharLimit:      defaultCommitTitleCharLimit,
	}
}

func withBoards(c LoadConfigReturn, boards ...string) LoadConfigReturn {
	for _, board := range boards {
		c.Boards = append(c.Boards, huh.NewOption(board, board))
	}
	return c
}

func TestBuildCommitFromFlags(t *testing.T) {
	scoped := testConfig()
	scoped.ScopeStrings = []string{"api", "ui"}
	customScopes := scoped
	customScopes.AllowCustomScopes = true
	customPrefixes := testConfig()
	customPrefixes.AllowCustomPrefixes = true
	bodyLimit := testConfig()
	bodyLimit.CommitBodyCharLimit = 10
	wrapped := testConfig()
	wrapped.CommitBodyLineLength = 20
	ticketTrailer := withBoards(testConfig(), "COMP")
	ticketTrailer.TicketTrailer = "Issue"
	ticketTrailer.MessageWithTicketTemplate = defaultMessageTemplate

	cases := []struct {
		Desc         string
		config       LoadConfigReturn
		flags        commitFlags
		branchTicket func(string) string
		wantMsg      string
		wantBody     string
		wantErr      string
	}{
		{Desc: "it should build a message without a scope", config: testConfig(), flags: commitFlags{Type: "feat", Message: "add login"}, wantMsg: "feat: add login"},
		{Desc: "it should build a message with a scope and body", config: testConfig(), flags: commitFlags{Type: "fix", Scope: "api", Message: "handle nil", Body: "  details  "}, wantMsg: "fix(api): handle nil", wantBody: "details"},
		{Desc: "it should mark a breaking change", config: testConfig(), flags: commitFlags{Type: "feat", Message: "drop v1", IsBreaking: true}, wantMsg: "feat!: drop v1"},
		{Desc: "it should require a type", config: testConfig(), flags: commitFlags{Message: "add login"}, wantErr: "--type is required"},
		{Desc: "it should require a message", config: testConfig(), flags: commitFlags{Type: "feat"}, wantErr: "--message is required"},
		{Desc: "it should reject an unknown type and list the valid ones", config: testConfig(), flags: commitFlags{Type: "feature", Message: "x"}, wantErr: `type "feature" is not allowed; valid types: feat, fix,`},
		{Desc: "it should allow an unknown type when custom prefixes are allowed", config: customPrefixes, flags: commitFlags{Type: "wip", Message: "x"}, wantMsg: "wip: x"},
		{Desc: "it should reject a scope that isn't configured", config: scoped, flags: commitFlags{Type: "feat", Scope: "db", Message: "x"}, wantErr: `scope "db" is not allowed; valid scopes: api, ui`},
		{Desc: "it should allow a configured scope", config: scoped, flags: commitFlags{Type: "feat", Scope: "ui", Message: "x"}, wantMsg: "feat(ui): x"},
		{Desc: "it should allow an unconfigured scope when custom scopes are allowed", config: customScopes, flags: commitFlags{Type: "feat", Scope: "db", Message: "x"}, wantMsg: "feat(db): x"},
		{Desc: "it should use the ticket template with a ticket", config: withBoards(testConfig(), "COMP"), flags: commitFlags{Type: "feat", Message: "x", Ticket: "COMP-12"}, wantMsg: "COMP-12: <feat> x"},
		{Desc: "it should match the board case-insensitively", config: withBoards(testConfig(), "COMP"), flags: commitFlags{Type: "feat", Message: "x", Ticket: "comp-12"}, wantMsg: "comp-12: <feat> x"},
		{Desc: "it should reject a ticket for an unknown board", config: withBoards(testConfig(), "COMP", "NONE"), flags: commitFlags{Type: "feat", Message: "x", Ticket: "PERS-1"}, wantErr: `ticket "PERS-1" doesn't match a configured board; valid boards: COMP`},
		{Desc: "it should accept any ticket when no boards are configured", config: testConfig(), flags: commitFlags{Type: "feat", Message: "x", Ticket: "PERS-1"}, wantMsg: "PERS-1: <feat> x"},
		{Desc: "it should use the ticket from the branch", config: withBoards(testConfig(), "NONE", "COMP"), flags: commitFlags{Type: "feat", Message: "x"}, branchTicket: func(board string) string {
			if board == "COMP" {
				return "COMP-7"
			}
			return ""
		}, wantMsg: "COMP-7: <feat> x"},
		{Desc: "it should skip the branch ticket with NONE", config: withBoards(testConfig(), "COMP"), flags: commitFlags{Type: "feat", Message: "x", Ticket: "none"}, branchTicket: func(string) string { return "COMP-7" }, wantMsg: "feat: x"},
		{Desc: "it should reject a title over the limit", config: testConfig(), flags: commitFlags{Type: "feat", Message: strings.Repeat("a", 43)}, wantErr: "is 49 characters, over the limit of 48"},
		{Desc: "it should reject a body over the limit", config: bodyLimit, flags: commitFlags{Type: "feat", Message: "x", Body: "more than ten"}, wantErr: "commit body is 13 characters, over the limit of 10"},
		{Desc: "it should wrap the body", config: wrapped, flags: commitFlags{Type: "feat", Message: "x", Body: "one two three four five six"}, wantMsg: "feat: x", wantBody: "one two three four\nfive six"},
		{Desc: "it should add coauthor trailers", config: testConfig(), flags: commitFlags{Type: "feat", Message: "x", Body: "details", Coauthors: []string{"Jane <jane@example.com>", "John Doe <john@example.com>"}}, wantMsg: "feat: x", wantBody: "details\n\nCo-authored-by: Jane <jane@example.com>\nCo-authored-by: John Doe <john@example.com>"},
		{Desc: "it should add coauthor trailers without a body", config: testConfig(), flags: commitFlags{Type: "feat", Message: "x", Coauthors: []string{"Jane <jane@example.com>"}}, wantMsg: "feat: x", wantBody: "Co-authored-by: Jane <jane@example.com>"},
		{Desc: "it should add the ticket as a trailer before coauthors", config: ticketTrailer, flags: commitFlags{Type: "feat", Message: "x", Ticket: "COMP-12", Coauthors: []string{"Jane <jane@example.com>"}}, wantMsg: "feat: x", wantBody: "Issue: COMP-12\nCo-authored-by: Jane <jane@example.com>"},
		{Desc: "it should add the ticket from the branch as a trailer", config: ticketTrailer, flags: commitFlags{Type: "feat", Message: "x", Body: "details"}, branchTicket: func(string) string { return "COMP-7" }, wantMsg: "feat: x", wantBody: "details\n\nIssue: COMP-7"},
		{Desc: "it should describe a breaking change in a trailer", config: testConfig(), flags: commitFlags{Type: "feat", Message: "drop v1", IsBreaking: true, Body: "details", BreakingDescription: " v1 is gone "}, wantMsg: "feat!: drop v1", wantBody: "details\n\nBREAKING-CHANGE: v1 is gone"},
		{Desc: "it should make a commit with a breaking change description breaking", config: testConfig(), flags: commitFlags{Type: "feat", Message: "drop v1", BreakingDescription: "v1 is gone"}, wantMsg: "feat!: drop v1", wantBody: "BREAKING-CHANGE: v1 is gone"},
		{Desc: "it should skip a blank breaking change description", config: testConfig(), flags: commitFlags{Type: "feat", Message: "drop v1", IsBreaking: true, BreakingDescription: "  "}, wantMsg: "feat!: drop v1"},
		{Desc: "it should put the breaking change trailer first", config: ticketTrailer, flags: commitFlags{Type: "feat", Message: "x", Ticket: "COMP-12", BreakingDescription: "v1 is gone", Coauthors: []string{"Jane <jane@example.com>"}}, wantMsg: "feat!: x", wantBody: "BREAKING-CHANGE: v1 is gone\nIssue: COMP-12\nCo-authored-by: Jane <jane@example.com>"},
		{Desc: "it should reject a malformed coauthor", config: testConfig(), flags: commitFlags{Type: "feat", Message: "x", Coauthors: []string{"jane@example.com"}}, wantErr: `coauthor "jane@example.com" must be in the form "Name <email>"`},
	}

	for _, tc := range cases {
		t.Run(tc.Desc, func(t *testing.T) {
			branchTicket := tc.branchTicket
			if branchTicket == nil {
				branchTicket = noBranchTicket
			}
			got, err := buildCommitFromFlags(tc.config, tc.flags, branchTicket)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("expected error containing %q, got %v", tc.wantErr, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("expected no error, got %s", err)
			}
			assertEqualStrings(t, tc.wantMsg, got.Message)
			assertEqualStrings(t, tc.wantBody, got.Body)
		})
	}
}

func TestGetBranchTicketNumber(t *testing.T) {
	dir := t.TempDir()
	runGit(t, "init", "--quiet", "--initial-branch", "fix-COMP-123-login", dir)
	t.Setenv("GIT_DIR", filepath.Join(dir, ".git"))
	t.Setenv("GIT_WORK_TREE", dir)

	assertEqualStrings(t, "COMP-123", getBranchTicketNumber("COMP"))
	assertEqualStrings(t, "", getBranchTicketNumber("PERS"))
}
