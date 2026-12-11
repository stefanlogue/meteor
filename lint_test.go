package main

import (
	"strings"
	"testing"

	"github.com/stefanlogue/meteor/pkg/config"
)

func TestLintMessage(t *testing.T) {
	scoped := testConfig()
	scoped.ScopeStrings = []string{"api", "ui"}
	boards := withBoards(testConfig(), "COMP", "NONE")
	bodyLimit := testConfig()
	bodyLimit.CommitBodyCharLimit = 10
	custom := testConfig()
	custom.MessageTemplate = mustConvertTemplate(t, "[@type] @message")

	cases := []struct {
		Desc     string
		config   LoadConfigReturn
		contents string
		wantErrs []string
	}{
		{Desc: "it should accept a valid message", config: testConfig(), contents: "feat: add login\n"},
		{Desc: "it should accept a scope and breaking change", config: scoped, contents: "fix(api)!: drop v1\n"},
		{Desc: "it should ignore comments and the scissors line", config: testConfig(), contents: "feat: add login\n# Please enter the commit message\n# ------------------------ >8 ------------------------\ndiff --git a/x b/x\n"},
		{Desc: "it should reject an empty message", config: testConfig(), contents: "# just a comment\n", wantErrs: []string{"the commit message is empty"}},
		{Desc: "it should reject a title not matching the template", config: testConfig(), contents: "add login\n", wantErrs: []string{`commit title "add login" doesn't match the format "TYPE(SCOPE): MESSAGE"`}},
		{Desc: "it should show the ticket format when boards are configured", config: boards, contents: "add login\n", wantErrs: []string{`format "TYPE(SCOPE): MESSAGE" or "TICKET(SCOPE): <TYPE> MESSAGE"`}},
		{Desc: "it should reject an unknown type", config: testConfig(), contents: "feature: add login\n", wantErrs: []string{`type "feature" is not allowed`}},
		{Desc: "it should reject an unknown scope", config: scoped, contents: "feat(db): add login\n", wantErrs: []string{`scope "db" is not allowed`}},
		{Desc: "it should report every problem", config: scoped, contents: "feature(db): " + strings.Repeat("a", 40) + "\n", wantErrs: []string{`type "feature"`, `scope "db"`, "over the limit of 48"}},
		{Desc: "it should accept a ticket for a configured board", config: boards, contents: "COMP-12(api): <feat> add login\n"},
		{Desc: "it should accept a message without a ticket when boards are configured", config: boards, contents: "feat: add login\n"},
		{Desc: "it should reject a ticket for an unknown board", config: boards, contents: "PERS-1: <feat> add login\n", wantErrs: []string{`ticket "PERS-1" doesn't match a configured board`}},
		{Desc: "it should match a custom template", config: custom, contents: "[feat] add login\n"},
		{Desc: "it should reject a body over the limit", config: bodyLimit, contents: "feat: x\n\nmore than ten\n", wantErrs: []string{"commit body is 13 characters"}},
		{Desc: "it should not count trailers towards the body limit", config: bodyLimit, contents: "feat: x\n\nshort\n\nCo-authored-by: Jane <jane@example.com>\nSigned-off-by: Jane <jane@example.com>\n"},
		{Desc: "it should skip merge commits", config: testConfig(), contents: "Merge branch 'main' into feat\n"},
		{Desc: "it should skip reverts made by git", config: testConfig(), contents: "Revert \"feat: add login\"\n"},
		{Desc: "it should skip fixup commits", config: testConfig(), contents: "fixup! feat: add login\n"},
	}

	for _, tc := range cases {
		t.Run(tc.Desc, func(t *testing.T) {
			errs := lintMessage(tc.config, tc.contents, "#")
			if len(errs) != len(tc.wantErrs) {
				t.Fatalf("expected %d errors, got %v", len(tc.wantErrs), errs)
			}
			for i, want := range tc.wantErrs {
				if !strings.Contains(errs[i].Error(), want) {
					t.Errorf("expected error %d to contain %q, got %q", i, want, errs[i])
				}
			}
		})
	}
}

func TestLintMessageAcceptsNonInteractiveCommits(t *testing.T) {
	c := withBoards(testConfig(), "COMP")
	c.ScopeStrings = []string{"api"}
	c.CommitBodyCharLimit = 20
	flagSets := []commitFlags{
		{Type: "feat", Message: "add login"},
		{Type: "fix", Scope: "api", Message: "drop v1", IsBreaking: true, Body: "some details"},
		{Type: "feat", Message: "add login", Ticket: "COMP-12", Coauthors: []string{"Jane <jane@example.com>"}},
	}

	ticketTrailer := withBoards(testConfig(), "COMP")
	ticketTrailer.TicketTrailer = "Issue"
	ticketTrailer.MessageWithTicketTemplate = mustConvertTemplate(t, "@type(@scope): @message")
	ticketTrailer.CommitBodyCharLimit = 5
	configs := []LoadConfigReturn{c, c, c, ticketTrailer, ticketTrailer}
	flagSets = append(flagSets,
		commitFlags{Type: "feat", Message: "add login", Body: "short", Ticket: "COMP-12", Coauthors: []string{"Jane <jane@example.com>"}},
		commitFlags{Type: "feat", Message: "drop v1", Body: "short", BreakingDescription: "the v1 endpoints have been removed"},
	)

	for i, f := range flagSets {
		c := configs[i]
		newCommit, err := buildCommitFromFlags(c, f, noBranchTicket)
		if err != nil {
			t.Fatalf("expected no error, got %s", err)
		}
		contents := string(buildCommitFileContents(newCommit.Message, newCommit.Body))
		if errs := lintMessage(c, contents, "#"); len(errs) != 0 {
			t.Errorf("expected %q to pass lint, got %v", contents, errs)
		}
	}
}

func TestBodyWithoutTrailers(t *testing.T) {
	cases := []struct {
		Desc string
		body string
		want string
	}{
		{"it should return an empty body", "", ""},
		{"it should keep a body without trailers", "first\n\nsecond", "first\n\nsecond"},
		{"it should remove trailers", "details\n\nCo-authored-by: Jane <jane@example.com>", "details"},
		{"it should remove a breaking change footer", "details\n\nBREAKING CHANGE: drops v1", "details"},
		{"it should keep a last paragraph that isn't all trailers", "details\n\nsee: the docs\nfor more", "details\n\nsee: the docs\nfor more"},
	}

	for _, tc := range cases {
		t.Run(tc.Desc, func(t *testing.T) {
			assertEqualStrings(t, tc.want, bodyWithoutTrailers(tc.body))
		})
	}
}

func mustConvertTemplate(t testing.TB, tmpl string) string {
	t.Helper()
	converted, err := config.ConvertTemplate(tmpl)
	if err != nil {
		t.Fatalf("expected no error, got %s", err)
	}
	return converted
}
