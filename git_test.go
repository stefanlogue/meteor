package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestBuildCommitCommand(t *testing.T) {
	msg := "test"
	body := "test body"
	expected := "git commit -m test -m 'test body'"
	_, got := buildCommitCommand(msg, body, nil)
	if got != expected {
		t.Errorf("expected %s, got %s", expected, got)
	}
}

func TestBuildCommitFileContents(t *testing.T) {
	cases := []struct {
		Desc string
		msg  string
		body string
		want string
	}{
		{"it should write only the message when body is empty", "feat: add login", "", "feat: add login\n"},
		{"it should separate message and body with a blank line", "feat: add login", "test body", "feat: add login\n\ntest body\n"},
		{"it should keep a body ending in n", "feat: add login", "added migration", "feat: add login\n\nadded migration\n"},
		{"it should keep a body ending in a slash", "feat: add login", "see docs/", "feat: add login\n\nsee docs/\n"},
		{"it should trim trailing newlines from the body", "feat: add login", "test body\n\n", "feat: add login\n\ntest body\n"},
		{"it should keep coauthors", "feat: add login", "test body\n\nCo-authored-by: Jane <jane@example.com>", "feat: add login\n\ntest body\n\nCo-authored-by: Jane <jane@example.com>\n"},
	}

	for _, tc := range cases {
		t.Run(tc.Desc, func(t *testing.T) {
			got := buildCommitFileContents(tc.msg, tc.body)
			assertEqualStrings(t, tc.want, string(got))
		})
	}
}

func TestIsCommitMessageFile(t *testing.T) {
	cases := []struct {
		Desc string
		path string
		want bool
	}{
		{"it should match the commit message file", "/repo/.git/COMMIT_EDITMSG", true},
		{"it should match the commit message file in a worktree", "/repo/.git/worktrees/feature/COMMIT_EDITMSG", true},
		{"it should not match the rebase todo list", "/repo/.git/rebase-merge/git-rebase-todo", false},
		{"it should not match a tag message", "/repo/.git/TAG_EDITMSG", false},
		{"it should not match a merge message", "/repo/.git/MERGE_MSG", false},
	}

	for _, tc := range cases {
		t.Run(tc.Desc, func(t *testing.T) {
			got := isCommitMessageFile(tc.path)
			assertEqualBools(t, tc.want, got)
		})
	}
}

func TestGetEditor(t *testing.T) {
	cases := []struct {
		Desc   string
		visual string
		editor string
		want   string
	}{
		{"it should prefer VISUAL", "nvim", "nano", "nvim"},
		{"it should fall back to EDITOR", "", "nano", "nano"},
		{"it should fall back to vi", "", "", "vi"},
	}

	for _, tc := range cases {
		t.Run(tc.Desc, func(t *testing.T) {
			t.Setenv("VISUAL", tc.visual)
			t.Setenv("EDITOR", tc.editor)
			assertEqualStrings(t, tc.want, getEditor())
		})
	}
}

func TestRunFallbackEditor(t *testing.T) {
	path := filepath.Join(t.TempDir(), "git-rebase-todo")
	t.Setenv("VISUAL", "")
	t.Setenv("EDITOR", "echo edited >")

	if err := runFallbackEditor(path); err != nil {
		t.Fatalf("expected no error, got %s", err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("expected no error, got %s", err)
	}
	assertEqualStrings(t, "edited\n", string(got))
}

func TestGetComitters(t *testing.T) {
	dir := t.TempDir()
	runGit(t, "init", "--quiet", dir)
	t.Setenv("GIT_DIR", filepath.Join(dir, ".git"))
	t.Setenv("GIT_WORK_TREE", dir)

	t.Run("no commits yet", func(t *testing.T) {
		got, err := getComitters([]string{})
		if err != nil {
			t.Fatalf("expected no error, got %s", err)
		}
		if len(got) != 0 {
			t.Errorf("expected no comitters, got %v", got)
		}
	})

	t.Run("with commits", func(t *testing.T) {
		runGit(t, "-c", "user.name=Jane Doe", "-c", "user.email=jane@example.com", "-c", "commit.gpgsign=false", "commit", "--quiet", "--allow-empty", "-m", "init")

		got, err := getComitters([]string{})
		if err != nil {
			t.Fatalf("expected no error, got %s", err)
		}
		if len(got) != 1 {
			t.Fatalf("expected 1 comitter, got %v", got)
		}
		assertEqualStrings(t, "Jane Doe <jane@example.com>", got[0])
	})
}

func runGit(t testing.TB, args ...string) {
	t.Helper()
	if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
		t.Fatalf("git %v failed: %s\n%s", args, err, out)
	}
}

func TestParseCommitMessage(t *testing.T) {
	cases := []struct {
		Desc        string
		contents    string
		commentChar string
		wantMsg     string
		wantBody    string
	}{
		{"it should return nothing for a new commit", "\n# Please enter the commit message for your changes.\n#\n# On branch main\n", "#", "", ""},
		{"it should return the message when amending", "feat: add login\n\n# Please enter the commit message for your changes.\n", "#", "feat: add login", ""},
		{"it should return the message and body", "feat: add login\n\nadded migration\n\nCo-authored-by: Jane <jane@example.com>\n# comment\n", "#", "feat: add login", "added migration\n\nCo-authored-by: Jane <jane@example.com>"},
		{"it should ignore the diff below the scissors line", "feat: add login\n# ------------------------ >8 ------------------------\ndiff --git a/main.go b/main.go\n", "#", "feat: add login", ""},
		{"it should use a custom comment character", "feat: add login\n; comment\n#123 is fixed\n", ";", "feat: add login", "#123 is fixed"},
	}

	for _, tc := range cases {
		t.Run(tc.Desc, func(t *testing.T) {
			gotMsg, gotBody := parseCommitMessage(tc.contents, tc.commentChar)
			assertEqualStrings(t, tc.wantMsg, gotMsg)
			assertEqualStrings(t, tc.wantBody, gotBody)
		})
	}
}

func TestCheckBoardMatchesBranch(t *testing.T) {
	cases := []struct {
		Desc string
		msg  string
		want bool
	}{
		{"it should match with 1 digit", "TICKET-1", true},
		{"it should match with 2 digits", "TICKET-12", true},
		{"it should match with 3 digits", "TICKET-123", true},
		{"it should match with 4 digits", "TICKET-1234", true},
		{"it should match with 5 digits", "TICKET-12345", true},
		{"it should match with 6 digits", "TICKET-123456", true},
		{"it should match different case", "ticket-1234", true},
		{"it should match different format", "fix-for-TICKET-1234", true},
		{"it should not match with no digits", "TICKET-", false},
	}

	for _, tc := range cases {
		t.Run(tc.Desc, func(t *testing.T) {
			got := checkBoardMatchesBranch("TICKET", tc.msg)
			assertEqualBools(t, tc.want, got)
		})
	}
}

func TestGetTicketNumberFromString(t *testing.T) {
	cases := []struct {
		Desc string
		msg  string
		sub  string
		want string
	}{
		{"it should return the ticket number", "TICKET-1234", "TICKET", "TICKET-1234"},
		{"it should return when ticket is not at the beginning", "this is a TICKET-1234", "TICKET", "TICKET-1234"},
	}

	for _, tc := range cases {
		t.Run(tc.Desc, func(t *testing.T) {
			got := getTicketNumberFromString(tc.msg, tc.sub)
			assertEqualStrings(t, tc.want, got)
		})
	}
}

func assertEqualStrings(t testing.TB, expected, got string) {
	t.Helper()
	if got != expected {
		t.Errorf("expected %s, got %s", expected, got)
	}
}

func assertEqualBools(t testing.TB, expected, got bool) {
	t.Helper()
	if got != expected {
		t.Errorf("expected %t, got %t", expected, got)
	}
}
