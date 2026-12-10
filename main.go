package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"text/template"
	"time"

	"github.com/charmbracelet/log"
	"github.com/fatih/color"
	"github.com/stefanlogue/meteor/internal/util"
	cfg "github.com/stefanlogue/meteor/pkg/config"

	"github.com/atotto/clipboard"
	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/huh"
	"github.com/spf13/afero"
	flag "github.com/spf13/pflag"
)

type Commit struct {
	Board            string
	TicketNumber     string
	Type             string
	Scope            string
	Message          string
	Body             string
	Coauthors        []string
	IsBreakingChange bool
}

var (
	version            = "dev"
	debugMode          bool
	skipIntro          bool
	skipBreakingChange bool
	FS                 afero.Fs     = afero.NewOsFs()
	AFS                *afero.Afero = &afero.Afero{Fs: FS}
)

const (
	AsGitEditor = "as-git-editor"
	ErrorString = "Error: %s"
	ShiftTab    = "shift+tab"
)

func init() {
	flag.BoolP("version", "v", false, "show version")
	flag.BoolP(AsGitEditor, "e", false, "used as GIT_EDITOR")
	flag.BoolVarP(&skipIntro, "skip-intro", "s", false, "skip intro splash")
	flag.BoolVarP(&debugMode, "debug", "D", false, "enable debug mode")
	flag.BoolVarP(&skipBreakingChange, "skip-breaking-change", "b", false, "skip breaking change prompt")
	flag.Parse()
	if util.IsFlagPassed("version") {
		fmt.Printf("meteor version %s\n", version)
		os.Exit(0)
	}

	programLevel := log.InfoLevel
	if debugMode {
		programLevel = log.DebugLevel
	}
	logger := log.NewWithOptions(os.Stderr, log.Options{
		ReportCaller:    false,
		ReportTimestamp: true,
		TimeFormat:      time.DateTime,
	})

	logger.SetLevel(programLevel)
	log.SetDefault(logger)
}

func main() {
	args := flag.Args()

	var commitFile string

	// If we're operating in GIT_EDITOR="meteor --as-git-editor" mode, the first argument is the path (.git/COMMIT_EDITMSG)
	// where we should write the git commit message, so we shift that from args before constructing the end-user command line
	if util.IsFlagPassed(AsGitEditor) {
		if len(args) == 0 {
			fail("--%s expects the commit message file path as an argument", AsGitEditor)
		}
		// resolve the path now, as we change directory to the git root below
		absCommitFile, err := filepath.Abs(args[0])
		if err != nil {
			fail(ErrorString, err)
		}
		commitFile = absCommitFile
		args = args[1:]

		// git also uses GIT_EDITOR for files that aren't commit messages (e.g. interactive rebase instructions, TAG_EDITMSG),
		// so hand those over to the user's regular editor
		if !isCommitMessageFile(commitFile) {
			if err := runFallbackEditor(commitFile); err != nil {
				fail(ErrorString, err)
			}
			return
		}
	}

	gitPath, err := getGitPath()
	if err != nil {
		fail(ErrorString, err)
	}

	gitRoot, err := findGitDir(gitPath)
	if err != nil {
		fail(ErrorString, err)
	}

	if err := os.Chdir(gitRoot); err != nil {
		fail("Could not change directory: %s", err)
	}

	config, err := loadConfig(AFS)
	if err != nil {
		fail(ErrorString, err)
	}

	var newCommit Commit
	theme := huh.ThemeCatppuccin()

	// When amending, rewording or squashing, git pre-fills the commit message file,
	// so start from that message rather than going through the wizard
	if commitFile != "" {
		newCommit.Message, newCommit.Body, err = readCommitMessageFile(commitFile)
		if err != nil {
			fail(ErrorString, err)
		}
	}
	isNewMessage := newCommit.Message == ""
	if isNewMessage {
		newCommit = runCommitWizard(config, theme)
	}

	doesWantToCommit := true
	messageForm := huh.NewForm(
		huh.NewGroup(
			huh.NewInput().
				Value(&newCommit.Message).
				Title("Message").
				CharLimit(config.CommitTitleCharLimit),
			huh.NewText().
				Value(&newCommit.Body).
				Title("Body").
				CharLimit(config.CommitBodyCharLimit).
				Lines(8),
		),
		huh.NewGroup(
			huh.NewConfirm().
				Title("Ready to commit?").
				Affirmative("Yes!").
				Negative("No.").
				Value(&doesWantToCommit),
		),
	).WithKeyMap(&huh.KeyMap{
		Quit: key.NewBinding(key.WithKeys("ctrl+c"), key.WithHelp("ctrl+c", "quit")),
		Text: huh.TextKeyMap{
			Next:    key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "next")),
			NewLine: key.NewBinding(key.WithKeys("alt+enter", "ctrl+j"), key.WithHelp("alt+enter / ctrl+j", "new line")),
			Editor:  key.NewBinding(key.WithKeys("ctrl+e"), key.WithHelp("ctrl+e", "open editor")),
			Prev:    key.NewBinding(key.WithKeys(ShiftTab), key.WithHelp(ShiftTab, "back")),
		},
		Input: huh.InputKeyMap{
			Next: key.NewBinding(key.WithKeys("enter", "tab"), key.WithHelp("enter / tab", "next")),
		},
		Confirm: huh.ConfirmKeyMap{
			Toggle: key.NewBinding(key.WithKeys("left", "right", "h", "l"), key.WithHelp("left / right", "toggle")),
			Prev:   key.NewBinding(key.WithKeys(ShiftTab), key.WithHelp(ShiftTab, "back")),
			Submit: key.NewBinding(key.WithKeys("enter", "tab"), key.WithHelp("enter / tab", "submit")),
		},
	}).WithTheme(theme)

	err = messageForm.Run()
	if err != nil {
		fail(ErrorString, err)
	}

	// wrapping joins lines together, so only wrap new bodies to avoid mangling paragraphs and trailers in existing ones
	if isNewMessage && config.CommitBodyLineLength >= minimumCommitBodyLineLength {
		newCommit.Body = wordWrap(newCommit.Body, config.CommitBodyLineLength)
	}

	if len(newCommit.Coauthors) > 0 {
		newCommit.Body = newCommit.Body + cfg.BuildCoAuthorString(newCommit.Coauthors)
	}

	rawCommitCommand, printableCommitCommand := buildCommitCommand(newCommit.Message, newCommit.Body, args)

	if util.IsFlagPassed(AsGitEditor) {
		// We intent to do the commit
		if doesWantToCommit {
			// Write the commit message file (.git/COMMIT_EDITMSG) in same format as git would have
			if err := os.WriteFile(commitFile, buildCommitFileContents(newCommit.Message, newCommit.Body), 0o600); err != nil {
				// In case of failure, give the regular error-ish output to the end-user so no inputs are lost
				writeToClipboard(printableCommitCommand)

				fail(
					"\n%s\n%s\n\n%s\n\n",
					color.RedString(fmt.Sprintf("It looks like the commit failed.\nError: %s", err)),
					color.YellowString("To run it again without going through meteor's wizard, simply run the following command (I've copied it to your clipboard!):"),
					color.BlueString(printableCommitCommand),
				)

				return
			}

			// we wrote the commit message file, nothing left for us to do, success!

			return
		}

		// end-user decided to abort the commit, which mean we don't write the git commit message file (.git/COMMIT_EDITMSG)
		// which will make git abort the operation

		writeToClipboard(printableCommitCommand)
		fmt.Printf(
			"\n%s\n\n%s\n%s\n\n",
			color.RedString("Commit aborted."),
			color.YellowString("I've copied the following command to your clipboard, so you can run it again later:"),
			color.BlueString(printableCommitCommand))

		return
	}

	if doesWantToCommit {
		err := commit(rawCommitCommand)
		if err != nil {
			writeToClipboard(printableCommitCommand)
			fail(
				"\n%s\n%s\n\n%s\n\n",
				color.RedString(fmt.Sprintf("It looks like the commit failed.\nError: %s", err)),
				color.YellowString("To run it again without going through meteor's wizard, simply run the following command (I've copied it to your clipboard!):"),
				color.BlueString(printableCommitCommand),
			)
		}
	} else {
		writeToClipboard(printableCommitCommand)
		fmt.Printf(
			"\n%s\n\n%s\n%s\n\n",
			color.RedString("Commit aborted."),
			color.YellowString("I've copied the following command to your clipboard, so you can run it again later:"),
			color.BlueString(printableCommitCommand))
	}
}

// runCommitWizard asks the user for the parts of the commit and builds the commit message from the template
func runCommitWizard(config LoadConfigReturn, theme *huh.Theme) Commit {
	var newCommit Commit
	var err error
	if config.ShowIntro && !skipIntro {
		introForm := huh.NewForm(
			huh.NewGroup(
				splashScreen(),
			),
		)
		if err := introForm.Run(); err != nil {
			fail(ErrorString, err)
		}
	}
	if len(config.Boards) > 0 {
		boardForm := huh.NewForm(
			huh.NewGroup(
				huh.NewSelect[string]().
					Title("Board").
					Description("Select the board for this commit").
					Options(config.Boards...).
					Value(&newCommit.Board),
			).WithHideFunc(func() bool {
				return len(config.Boards) < 1
			}),
		).WithTheme(theme)

		err = boardForm.Run()
		if err != nil {
			fail(ErrorString, err)
		}
	}

	if len(newCommit.Board) > 0 && newCommit.Board != "NONE" {
		ticketNumber := getGitTicketNumber(newCommit.Board)

		if ticketNumber == "" {
			newCommit.TicketNumber = fmt.Sprintf("%s-", newCommit.Board)
		} else {
			newCommit.TicketNumber = ticketNumber
		}

		ticketNumberForm := huh.NewForm(
			huh.NewGroup(
				huh.NewInput().
					Title("Ticket number").
					Description("The ticket number associated with this commit").
					CharLimit(24).
					Value(&newCommit.TicketNumber),
			).WithHideFunc(func() bool {
				return len(config.Boards) < 1
			}),
		).WithTheme(theme)

		err = ticketNumberForm.Run()
		if err != nil {
			fail(ErrorString, err)
		}
	}

	var typeInput huh.Field
	if config.AllowCustomPrefixes {
		typeInput = huh.NewInput().
			Title("Type").
			Description("Select the type of change that you're committing").
			CharLimit(16).
			Suggestions(config.Prefixes).
			Value(&newCommit.Type)
	} else {
		typeInput = huh.NewSelect[string]().
			Title("Type").
			Description("Select the type of change that you're committing").
			Options(config.SelectablePrefixes...).
			Value(&newCommit.Type)
	}

	// if the user has specified scopes in their config and allowCustomScopes is true, use a text input with suggestions
	// if the user has specified scopes in their config and allowCustomScopes is false, use a select input
	// otherwise use a text input
	var scopeInput huh.Field
	if config.AllowCustomScopes && len(config.ScopeStrings) > 0 {
		scopeInput = huh.NewInput().
			Title("Scope").
			Description("Specify a scope of the changes").
			CharLimit(16).
			Suggestions(config.ScopeStrings).
			Value(&newCommit.Scope)
	} else if len(config.Scopes) > 0 {
		scopeInput = huh.NewSelect[string]().
			Title("Scope").
			Description("Choose a scope for the changes").
			Options(config.Scopes...).
			Value(&newCommit.Scope)
	} else {
		scopeInput = huh.NewInput().
			Title("Scope").
			Description("Specify a scope of the changes").
			CharLimit(16).
			Value(&newCommit.Scope)
	}

	// if the user has specified for asking breaking change, add a confirm input to the main group
	var mainGroup *huh.Group
	if skipBreakingChange {
		mainGroup = huh.NewGroup(typeInput, scopeInput)
	} else {
		mainGroup = huh.NewGroup(
			typeInput,
			huh.NewConfirm().
				Title("Breaking Change").
				Description("Is this a breaking change?").
				Affirmative("Yes!").
				Negative("Nope.").
				Value(&newCommit.IsBreakingChange),
			scopeInput,
		)
	}
	coAuthors := config.Coauthors
	if config.ReadContributorsFromGit {
		additional, err := getComitters([]string{})
		if err != nil {
			fail(ErrorString, err)
		} else {
			for _, s := range additional {
				coAuthors = append(coAuthors, huh.NewOption(s, s))
			}
		}
	}
	if len(coAuthors) > 0 {
		coAuthors = util.PrependItem(coAuthors, huh.NewOption("no coauthors", "none"))
	}
	mainForm := huh.NewForm(
		mainGroup,
		huh.NewGroup(
			huh.NewMultiSelect[string]().
				Title("Coauthors").
				Description("Select any coauthors for this commit").
				Options(coAuthors...).
				Value(&newCommit.Coauthors),
		).WithHideFunc(func() bool {
			return len(coAuthors) < 1
		}),
	).WithTheme(theme)

	err = mainForm.Run()
	if err != nil {
		fail(ErrorString, err)
	}

	var tmpl *template.Template
	if len(newCommit.Board) > 0 && newCommit.Board != "NONE" {
		tmpl = template.Must(template.New("message").Parse(config.MessageWithTicketTemplate))
	} else {
		tmpl = template.Must(template.New("message").Parse(config.MessageTemplate))
	}
	buf := new(bytes.Buffer)
	err = tmpl.Execute(buf, newCommit)
	if err != nil {
		fail(ErrorString, err)
	}
	newCommit.Message = buf.String()

	return newCommit
}

// writeToClipboard writes a string to the clipboard
func writeToClipboard(s string) {
	if err := clipboard.WriteAll(s); err != nil {
		fail("Failed to copy to clipboard: %s", err)
	}
}

// splashScreen returns a note with a splash screen
func splashScreen() *huh.Note {
	return huh.NewNote().
		Title("meteor").
		Description("A highly customisable command line tool\nfor writing conventional commit messages")
}

// fail prints an error message and exits with a non-zero exit code
func fail(format string, args ...interface{}) {
	_, _ = fmt.Fprintf(os.Stderr, format+"\n", args...)
	os.Exit(1)
}
