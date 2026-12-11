package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"al.essio.dev/pkg/shellescape"
)

// getGitPath returns the path to the git executable if git is in PATH and returns an error if not
func getGitPath() (string, error) {
	path, err := exec.LookPath("git")
	if err != nil {
		return "", fmt.Errorf("git not found in PATH: %w", err)
	}
	return path, nil
}

// findGitDir returns the root of the git repository
func findGitDir(gitPath string) (string, error) {
	cmd := exec.Command(gitPath, "rev-parse", "--show-toplevel")
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", errors.New(string(out))
	}
	return strings.TrimSpace(string(out)), nil
}

func checkBoardMatchesBranch(board, msg string) bool {
	match, _ := regexp.MatchString(fmt.Sprintf(`(?i)%s-\d{1,}`, board), msg)
	return match
}

// getGitTicketNumber returns the ticket number from the current git branch,
// or failing that from the most recent commit mentioning the board
func getGitTicketNumber(board string) string {
	if ticket := getBranchTicketNumber(board); ticket != "" {
		return ticket
	}
	// #nosec G204 -- board is passed to git as a single argument, not through a shell
	cmd := exec.Command("git", "log", "-1", "--grep", board, "--oneline", "--format=%s") // NOSONAR
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(getTicketNumberFromString(string(out), board))
}

// getBranchTicketNumber returns the ticket number for the board from the current git branch name,
// or an empty string if the branch name doesn't have one
func getBranchTicketNumber(board string) string {
	cmd := exec.Command("git", "branch", "--show-current") // NOSONAR
	out, err := cmd.Output()
	if err != nil || !checkBoardMatchesBranch(board, string(out)) {
		return ""
	}
	return strings.TrimSpace(getTicketNumberFromString(string(out), board))
}

func getTicketNumberFromString(str, sub string) string {
	expr := fmt.Sprintf(`(?i).*((%s-)\d{1,})|(.*)`, sub)

	re := regexp.MustCompile(expr)
	return re.ReplaceAllString(str, "$1")
}

// buildCommitCommand builds the git commit command
func buildCommitCommand(msg, body string, osArgs []string) ([]string, string) {
	args := append([]string{"commit", "-m", msg}, osArgs...)
	if body != "" {
		args = append(args, "-m", body)
	}
	return args, fmt.Sprintf("git %v", shellescape.QuoteCommand(args))
}

// buildCommitFileContents builds the contents of the commit message file (.git/COMMIT_EDITMSG)
// in the same format as git would have: the message, a blank line, and the body, with a single trailing newline
func buildCommitFileContents(msg, body string) []byte {
	contents := bytes.TrimRight([]byte(msg+"\n\n"+body), "\n")
	return append(contents, '\n')
}

// isCommitMessageFile reports whether the file git asked us to edit is a commit message,
// rather than e.g. interactive rebase instructions, a tag message or a patch
func isCommitMessageFile(path string) bool {
	return filepath.Base(path) == "COMMIT_EDITMSG"
}

// getEditor returns the editor git would fall back to if GIT_EDITOR and core.editor weren't set
func getEditor() string {
	if editor := os.Getenv("VISUAL"); editor != "" {
		return editor
	}
	if editor := os.Getenv("EDITOR"); editor != "" {
		return editor
	}
	return "vi"
}

// runFallbackEditor opens the file in the user's regular editor, running it through the shell
// in the same way git does so that editors with arguments (e.g. "code --wait") work
func runFallbackEditor(path string) error {
	editor := getEditor()
	// #nosec G204 -- runs the user's own editor, the same way git does
	cmd := exec.Command("sh", "-c", editor+` "$@"`, editor, path) // NOSONAR
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	if err := cmd.Run(); err != nil {
		return fmt.Errorf("editor %q failed: %w", editor, err)
	}
	return nil
}

// getCommentChar returns the character git uses to mark comment lines in commit messages
func getCommentChar() string {
	out, err := getOutput([]string{"config", "--get", "core.commentChar"})
	if err != nil {
		return "#"
	}
	commentChar := strings.TrimSpace(out[0])
	if commentChar == "" || commentChar == "auto" {
		return "#"
	}
	return commentChar
}

// readCommitMessageFile returns the message and body already in the commit message file,
// which git pre-fills when amending, rewording or squashing
func readCommitMessageFile(path string) (string, string, error) {
	contents, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return "", "", err
	}
	msg, body := parseCommitMessage(string(contents), getCommentChar())
	return msg, body, nil
}

// parseCommitMessage splits a commit message file into the message and body,
// ignoring comment lines and the diff below the scissors line added by git commit --verbose
func parseCommitMessage(contents, commentChar string) (string, string) {
	scissors := commentChar + " ------------------------ >8 ------------------------"
	var lines []string
	for _, line := range strings.Split(contents, "\n") {
		if line == scissors {
			break
		}
		if strings.HasPrefix(line, commentChar) {
			continue
		}
		lines = append(lines, strings.TrimRight(line, " \t\r"))
	}
	msg, body, _ := strings.Cut(strings.TrimSpace(strings.Join(lines, "\n")), "\n")
	return strings.TrimSpace(msg), strings.TrimSpace(body)
}

// hasCommits reports whether the current branch has any commits yet
func hasCommits() bool {
	_, err := getOutput([]string{"rev-parse", "--verify", "--quiet", "HEAD"})
	return err == nil
}

// getComitters returns a list of comitters from the git log,
// or an empty list if the current branch doesn't have any commits yet
func getComitters(osArgs []string) ([]string, error) {
	if !hasCommits() {
		return []string{}, nil
	}
	args := append([]string{"log", "--pretty=format:%an <%ae>"}, osArgs...)
	getComitters, err := getOutput(args)
	if err != nil {
		return nil, err
	}
	result := []string{}
	seen := map[string]bool{}
	for _, comitter := range getComitters {
		if _, ok := seen[comitter]; !ok {
			seen[comitter] = true
			result = append(result, comitter)
		}
	}
	return result, nil
}

// commit commits the changes to git
func commit(command []string) error {
	// #nosec G204 -- the arguments are passed to git directly, not through a shell
	cmd := exec.Command("git", command...) // NOSONAR
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	return cmd.Run()
}

// getOutput returns the output of a git command
func getOutput(command []string) ([]string, error) {
	// #nosec G204 -- the arguments are passed to git directly, not through a shell
	cmd := exec.Command("git", command...) // NOSONAR

	var b []byte
	buf := bytes.NewBuffer(b)
	cmd.Stdin = os.Stdin
	cmd.Stdout = buf
	cmd.Stderr = os.Stderr

	err := cmd.Run()
	if err != nil {
		return nil, err
	}
	return strings.Split(buf.String(), "\n"), nil
}
