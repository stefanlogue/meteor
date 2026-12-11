package main

import (
	"bytes"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/charmbracelet/huh"
	"github.com/stefanlogue/meteor/pkg/config"
)

func noCommitters([]string) ([]string, error) {
	return nil, nil
}

func TestBuildRules(t *testing.T) {
	t.Run("it should use the defaults", func(t *testing.T) {
		c := testConfig()
		c.PrefixList = config.DefaultPrefixList

		got, err := buildRules(c, noBranchTicket, noCommitters)
		if err != nil {
			t.Fatalf("expected no error, got %s", err)
		}
		assertEqualStrings(t, "TYPE(SCOPE): MESSAGE", got.MessageFormat)
		assertEqualStrings(t, "", got.MessageWithTicketFormat)
		assertEqualStrings(t, "feat", got.Types[0].T)
		assertEqualStrings(t, "a new feature", got.Types[0].D)
		assertEqualBools(t, false, got.AllowCustomTypes)
		assertEqualBools(t, true, got.AllowCustomScopes)
		if got.Scopes == nil || got.Boards == nil || got.Coauthors == nil {
			t.Errorf("expected empty lists rather than nil, got %+v", got)
		}
	})

	t.Run("it should list configured scopes", func(t *testing.T) {
		c := testConfig()
		c.ScopeStrings = []string{"api", "ui"}

		got, err := buildRules(c, noBranchTicket, noCommitters)
		if err != nil {
			t.Fatalf("expected no error, got %s", err)
		}
		if !reflect.DeepEqual(got.Scopes, []string{"api", "ui"}) {
			t.Errorf("expected scopes [api ui], got %v", got.Scopes)
		}
		assertEqualBools(t, false, got.AllowCustomScopes)
	})

	t.Run("it should list boards and the ticket from the branch", func(t *testing.T) {
		c := withBoards(testConfig(), "NONE", "COMP")

		got, err := buildRules(c, func(board string) string {
			if board == "COMP" {
				return "COMP-7"
			}
			return ""
		}, noCommitters)
		if err != nil {
			t.Fatalf("expected no error, got %s", err)
		}
		if !reflect.DeepEqual(got.Boards, []string{"COMP"}) {
			t.Errorf("expected boards [COMP], got %v", got.Boards)
		}
		assertEqualStrings(t, "TICKET(SCOPE): <TYPE> MESSAGE", got.MessageWithTicketFormat)
		assertEqualStrings(t, "COMP-7", got.BranchTicket)
	})

	t.Run("it should show the ticket trailer only when boards are configured", func(t *testing.T) {
		c := testConfig()
		c.TicketTrailer = "Issue"

		got, err := buildRules(c, noBranchTicket, noCommitters)
		if err != nil {
			t.Fatalf("expected no error, got %s", err)
		}
		assertEqualStrings(t, "", got.TicketTrailer)

		got, err = buildRules(withBoards(c, "COMP"), noBranchTicket, noCommitters)
		if err != nil {
			t.Fatalf("expected no error, got %s", err)
		}
		assertEqualStrings(t, "Issue", got.TicketTrailer)
	})

	t.Run("it should list coauthors and committers without duplicates", func(t *testing.T) {
		c := testConfig()
		c.Coauthors = []huh.Option[string]{huh.NewOption("Jane <jane@example.com>", "Jane <jane@example.com>")}
		c.ReadContributorsFromGit = true

		got, err := buildRules(c, noBranchTicket, func([]string) ([]string, error) {
			return []string{"Jane <jane@example.com>", "John <john@example.com>", ""}, nil
		})
		if err != nil {
			t.Fatalf("expected no error, got %s", err)
		}
		if !reflect.DeepEqual(got.Coauthors, []string{"Jane <jane@example.com>", "John <john@example.com>"}) {
			t.Errorf("expected Jane and John, got %v", got.Coauthors)
		}
	})

	t.Run("it should only read committers when configured to", func(t *testing.T) {
		got, err := buildRules(testConfig(), noBranchTicket, func([]string) ([]string, error) {
			return []string{"John <john@example.com>"}, nil
		})
		if err != nil {
			t.Fatalf("expected no error, got %s", err)
		}
		if len(got.Coauthors) != 0 {
			t.Errorf("expected no coauthors, got %v", got.Coauthors)
		}
	})

	t.Run("it should return an error reading committers", func(t *testing.T) {
		c := testConfig()
		c.ReadContributorsFromGit = true

		_, err := buildRules(c, noBranchTicket, func([]string) ([]string, error) {
			return nil, errors.New("git failed")
		})
		if err == nil {
			t.Fatal("expected an error, got nil")
		}
	})
}

func TestWriteRulesJSON(t *testing.T) {
	c := testConfig()
	c.PrefixList = config.Prefixes{{T: "feat", D: "a new feature"}}
	c.Coauthors = []huh.Option[string]{huh.NewOption("Jane <jane@example.com>", "Jane <jane@example.com>")}

	r, err := buildRules(c, noBranchTicket, noCommitters)
	if err != nil {
		t.Fatalf("expected no error, got %s", err)
	}
	var buf bytes.Buffer
	if err := writeRulesJSON(&buf, r); err != nil {
		t.Fatalf("expected no error, got %s", err)
	}

	want := `{
  "messageFormat": "TYPE(SCOPE): MESSAGE",
  "types": [
    {
      "type": "feat",
      "description": "a new feature"
    }
  ],
  "allowCustomTypes": false,
  "scopes": [],
  "allowCustomScopes": true,
  "boards": [],
  "commitTitleCharLimit": 48,
  "commitBodyCharLimit": 0,
  "commitBodyLineLength": 0,
  "coauthors": [
    "Jane <jane@example.com>"
  ]
}
`
	assertEqualStrings(t, want, buf.String())
}

func TestWriteRulesText(t *testing.T) {
	c := withBoards(testConfig(), "COMP")
	c.PrefixList = config.Prefixes{{T: "feat", D: "a new feature"}}
	c.ScopeStrings = []string{"api"}
	c.CommitBodyLineLength = 72
	c.TicketTrailer = "Issue"

	r, err := buildRules(c, func(string) string { return "COMP-7" }, noCommitters)
	if err != nil {
		t.Fatalf("expected no error, got %s", err)
	}
	var buf bytes.Buffer
	if err := writeRulesText(&buf, r); err != nil {
		t.Fatalf("expected no error, got %s", err)
	}

	for _, want := range []string{
		"Format: TYPE(SCOPE): MESSAGE\n",
		"Format with a ticket: TICKET(SCOPE): <TYPE> MESSAGE\n",
		"Types:\n  feat - a new feature\n",
		"Scopes: api\n",
		"Boards: COMP\n",
		"Ticket from the branch name: COMP-7\n",
		"Ticket trailer: Issue: TICKET\n",
		"Title limit: 48 characters\n",
		"Body is wrapped at: 72 characters\n",
	} {
		if !strings.Contains(buf.String(), want) {
			t.Errorf("expected output to contain %q, got:\n%s", want, buf.String())
		}
	}
}
