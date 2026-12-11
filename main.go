package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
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
	Board                     string
	TicketNumber              string
	Type                      string
	Scope                     string
	Message                   string
	Body                      string
	Coauthors                 []string
	IsBreakingChange          bool
	BreakingChangeDescription string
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
	flag.BoolP("version", "v", false, "show the version")
	flag.BoolP(HelpFlag, "h", false, "show this help")
	flag.BoolP(AsGitEditor, "e", false, `write the message as git's editor, e.g. GIT_EDITOR="meteor -e" git commit`)
	flag.BoolVarP(&skipIntro, "skip-intro", "s", false, "skip the intro splash")
	flag.BoolVarP(&debugMode, "debug", "D", false, "enable debug logging")
	flag.BoolVarP(&skipBreakingChange, "skip-breaking-change", "b", false, "skip the breaking change question")
	flag.StringVar(&flags.Type, TypeFlag, "", "the type of change, e.g. feat (required)")
	flag.StringVar(&flags.Message, MessageFlag, "", "what the change does, the @message part of the template (required)")
	flag.StringVar(&flags.Scope, ScopeFlag, "", "the scope of the change, e.g. api")
	flag.StringVar(&flags.Body, BodyFlag, "", "the commit body")
	flag.BoolVar(&flags.IsBreaking, BreakingFlag, false, "mark the commit as a breaking change")
	flag.StringVar(&flags.BreakingDescription, BreakingDescriptionFlag, "", "describe the breaking change in a BREAKING-CHANGE trailer, implies --breaking")
	flag.StringVar(&flags.Ticket, TicketFlag, "", "the ticket number, e.g. COMP-123, or NONE for no ticket")
	flag.StringArrayVar(&flags.Coauthors, CoauthorFlag, nil, `a coauthor as "Name <email>", can be repeated`)
	flag.BoolVar(&flags.DryRun, DryRunFlag, false, "print the commit message instead of committing")
	flag.BoolVar(&jsonOutput, JSONFlag, false, `print the output of "meteor rules" as JSON`)
	flag.CommandLine.Init("meteor", flag.ContinueOnError)
	if err := flag.CommandLine.Parse(os.Args[1:]); err != nil {
		fail("Error: %s\nRun \"meteor --help\" for usage", err)
	}
	if util.IsFlagPassed(HelpFlag) || isSubcommand(flag.Args(), HelpCommand) {
		printHelp(os.Stdout)
		os.Exit(0)
	}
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
	var lintFile string

	// "meteor lint <file>" checks a commit message against the config, e.g. from a commit-msg hook.
	// resolve the path now, as we change directory to the git root below
	if isSubcommand(args, LintCommand) {
		path, err := lintFilePath(args)
		if err != nil {
			fail(ErrorString, err)
		}
		lintFile = path
	}

	// If we're operating in GIT_EDITOR="meteor --as-git-editor" mode, the first argument is the path (.git/COMMIT_EDITMSG)
	// where we should write the git commit message, so we shift that from args before constructing the end-user command line
	if util.IsFlagPassed(AsGitEditor) {
		commitFile, args = splitCommitFileArg(args)

		// git also uses GIT_EDITOR for files that aren't commit messages (e.g. interactive rebase instructions, TAG_EDITMSG),
		// so hand those over to the user's regular editor
		if !isCommitMessageFile(commitFile) {
			if err := runFallbackEditor(commitFile); err != nil {
				fail(ErrorString, err)
			}
			return
		}
	}

	changeToGitRoot()

	config, err := loadConfig(AFS)
	if err != nil {
		fail(ErrorString, err)
	}

	if lintFile != "" {
		runLint(config, lintFile)
		return
	}

	// "meteor rules" prints the commit conventions from the config, e.g. for an agent to follow
	if isSubcommand(args, RulesCommand) {
		if len(args) != 1 {
			fail("usage: meteor %s [--%s]", RulesCommand, JSONFlag)
		}
		runRules(config, os.Stdout)
		return
	}

	if hasCommitFlags() {
		runNonInteractive(config, args, commitFile)
		return
	}

	if !isTerminal() {
		leaveExistingMessage(commitFile)
		return
	}

	theme := huh.ThemeCatppuccin()
	newCommit, isNewMessage := startCommit(config, theme, commitFile)
	doesWantToCommit := runMessageForm(config, theme, &newCommit)

	// wrapping joins lines together, so only wrap new bodies to avoid mangling paragraphs and trailers in existing ones
	if isNewMessage && config.CommitBodyLineLength >= minimumCommitBodyLineLength {
		newCommit.Body = wordWrap(newCommit.Body, config.CommitBodyLineLength)
	}

	newCommit.Body = cfg.AppendTrailers(newCommit.Body, buildTrailers(config, newCommit))

	finishCommit(newCommit, args, commitFile, doesWantToCommit)
}

// splitCommitFileArg returns the commit message file path git passes to its editor, and the remaining args
func splitCommitFileArg(args []string) (string, []string) {
	if len(args) == 0 {
		fail("--%s expects the commit message file path as an argument", AsGitEditor)
	}
	// resolve the path now, as we change directory to the git root later
	commitFile, err := filepath.Abs(args[0])
	if err != nil {
		fail(ErrorString, err)
	}
	return commitFile, args[1:]
}

// changeToGitRoot changes the working directory to the root of the git repository
func changeToGitRoot() {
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
}

// leaveExistingMessage is for when there's no terminal to run the wizard in. If git already has a message for the
// commit (amending, rewording or squashing), the file is left as it is for git to use, otherwise meteor exits with an error
func leaveExistingMessage(commitFile string) {
	if commitFile != "" {
		message, _, err := readCommitMessageFile(commitFile)
		if err != nil {
			fail(ErrorString, err)
		}
		if message != "" {
			return
		}
	}
	fail("meteor needs a terminal to run the wizard; pass --%s and --%s to commit without it (see meteor --help)", TypeFlag, MessageFlag)
}

// startCommit returns the commit to edit, and whether it's a new message from the wizard
// rather than one git pre-filled in the commit message file
func startCommit(config LoadConfigReturn, theme *huh.Theme, commitFile string) (Commit, bool) {
	var newCommit Commit

	// When amending, rewording or squashing, git pre-fills the commit message file,
	// so start from that message rather than going through the wizard
	if commitFile != "" {
		var err error
		newCommit.Message, newCommit.Body, err = readCommitMessageFile(commitFile)
		if err != nil {
			fail(ErrorString, err)
		}
	}
	if newCommit.Message != "" {
		return newCommit, false
	}
	return runCommitWizard(config, theme), true
}

// runMessageForm lets the user edit the message and body, and returns whether they want to commit
func runMessageForm(config LoadConfigReturn, theme *huh.Theme, newCommit *Commit) bool {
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

	if err := messageForm.Run(); err != nil {
		fail(ErrorString, err)
	}
	return doesWantToCommit
}

// finishCommit commits, or in GIT_EDITOR mode writes the commit message file for git to commit,
// unless the user aborted, in which case it copies the commit command to the clipboard for later
func finishCommit(newCommit Commit, args []string, commitFile string, doesWantToCommit bool) {
	rawCommitCommand, printableCommitCommand := buildCommitCommand(newCommit.Message, newCommit.Body, args)

	switch {
	case !doesWantToCommit:
		// in GIT_EDITOR mode, not writing the commit message file (.git/COMMIT_EDITMSG) makes git abort the commit
		abortCommit(printableCommitCommand)
	case commitFile != "":
		// Write the commit message file (.git/COMMIT_EDITMSG) in same format as git would have
		if err := os.WriteFile(commitFile, buildCommitFileContents(newCommit.Message, newCommit.Body), 0o600); err != nil {
			failCommit(printableCommitCommand, err)
		}
	default:
		if err := commit(rawCommitCommand); err != nil {
			failCommit(printableCommitCommand, err)
		}
	}
}

// failCommit copies the commit command to the clipboard so no inputs are lost, then exits with the error
func failCommit(printableCommitCommand string, err error) {
	writeToClipboard(printableCommitCommand)
	fail(
		"\n%s\n%s\n\n%s\n\n",
		color.RedString(fmt.Sprintf("It looks like the commit failed.\nError: %s", err)),
		color.YellowString("To run it again without going through meteor's wizard, simply run the following command (I've copied it to your clipboard!):"),
		color.BlueString(printableCommitCommand),
	)
}

// abortCommit copies the commit command to the clipboard so the user can run it again later
func abortCommit(printableCommitCommand string) {
	writeToClipboard(printableCommitCommand)
	fmt.Printf(
		"\n%s\n\n%s\n%s\n\n",
		color.RedString("Commit aborted."),
		color.YellowString("I've copied the following command to your clipboard, so you can run it again later:"),
		color.BlueString(printableCommitCommand))
}

// runCommitWizard asks the user for the parts of the commit and builds the commit message from the template
func runCommitWizard(config LoadConfigReturn, theme *huh.Theme) Commit {
	var newCommit Commit
	if config.ShowIntro && !skipIntro {
		runIntroForm()
	}
	if len(config.Boards) > 0 {
		runBoardForm(config, theme, &newCommit)
	}
	if hasBoard(newCommit.Board) {
		runTicketNumberForm(config, theme, &newCommit)
	}
	runMainForm(config, theme, &newCommit)
	newCommit.Message = buildMessage(config, newCommit)

	return newCommit
}

// hasBoard reports whether a board was chosen for the commit
func hasBoard(board string) bool {
	return len(board) > 0 && board != "NONE"
}

// runIntroForm shows the splash screen
func runIntroForm() {
	introForm := huh.NewForm(
		huh.NewGroup(
			splashScreen(),
		),
	)
	if err := introForm.Run(); err != nil {
		fail(ErrorString, err)
	}
}

// runBoardForm asks the user which board the commit is for
func runBoardForm(config LoadConfigReturn, theme *huh.Theme, newCommit *Commit) {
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

	if err := boardForm.Run(); err != nil {
		fail(ErrorString, err)
	}
}

// runTicketNumberForm asks the user for the ticket number, suggesting one from the current branch or recent commits
func runTicketNumberForm(config LoadConfigReturn, theme *huh.Theme, newCommit *Commit) {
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

	if err := ticketNumberForm.Run(); err != nil {
		fail(ErrorString, err)
	}
}

// buildTypeInput returns a text input with suggestions if custom prefixes are allowed, otherwise a select input
func buildTypeInput(config LoadConfigReturn, newCommit *Commit) huh.Field {
	if config.AllowCustomPrefixes {
		return huh.NewInput().
			Title("Type").
			Description("Select the type of change that you're committing").
			CharLimit(16).
			Suggestions(config.Prefixes).
			Value(&newCommit.Type)
	}
	return huh.NewSelect[string]().
		Title("Type").
		Description("Select the type of change that you're committing").
		Options(config.SelectablePrefixes...).
		Value(&newCommit.Type)
}

// buildScopeInput returns the input for the commit scope:
// if the user has specified scopes in their config and allowCustomScopes is true, use a text input with suggestions
// if the user has specified scopes in their config and allowCustomScopes is false, use a select input
// otherwise use a text input
func buildScopeInput(config LoadConfigReturn, newCommit *Commit) huh.Field {
	if config.AllowCustomScopes && len(config.ScopeStrings) > 0 {
		return huh.NewInput().
			Title("Scope").
			Description("Specify a scope of the changes").
			CharLimit(16).
			Suggestions(config.ScopeStrings).
			Value(&newCommit.Scope)
	}
	if len(config.Scopes) > 0 {
		return huh.NewSelect[string]().
			Title("Scope").
			Description("Choose a scope for the changes").
			Options(config.Scopes...).
			Value(&newCommit.Scope)
	}
	return huh.NewInput().
		Title("Scope").
		Description("Specify a scope of the changes").
		CharLimit(16).
		Value(&newCommit.Scope)
}

// buildCoAuthorOptions returns the coauthors from the config, plus contributors from git if enabled
func buildCoAuthorOptions(config LoadConfigReturn) []huh.Option[string] {
	coAuthors := config.Coauthors
	if config.ReadContributorsFromGit {
		additional, err := getComitters([]string{})
		if err != nil {
			fail(ErrorString, err)
		}
		for _, s := range additional {
			coAuthors = append(coAuthors, huh.NewOption(s, s))
		}
	}
	if len(coAuthors) > 0 {
		coAuthors = util.PrependItem(coAuthors, huh.NewOption("no coauthors", "none"))
	}
	return coAuthors
}

// runMainForm asks the user for the type, scope, breaking change and coauthors of the commit
func runMainForm(config LoadConfigReturn, theme *huh.Theme, newCommit *Commit) {
	typeInput := buildTypeInput(config, newCommit)
	scopeInput := buildScopeInput(config, newCommit)

	// if the user has specified for asking breaking change, add a confirm input to the main group,
	// followed by a group asking for a description of the breaking change if it is one
	groups := []*huh.Group{huh.NewGroup(typeInput, scopeInput)}
	if !skipBreakingChange {
		groups = []*huh.Group{
			huh.NewGroup(
				typeInput,
				huh.NewConfirm().
					Title("Breaking Change").
					Description("Is this a breaking change?").
					Affirmative("Yes!").
					Negative("Nope.").
					Value(&newCommit.IsBreakingChange),
				scopeInput,
			),
			huh.NewGroup(
				huh.NewInput().
					Title("Breaking change description").
					Description("Describe the breaking change (leave blank to skip)").
					Value(&newCommit.BreakingChangeDescription),
			).WithHideFunc(func() bool {
				return !newCommit.IsBreakingChange
			}),
		}
	}
	coAuthors := buildCoAuthorOptions(config)
	groups = append(groups, huh.NewGroup(
		huh.NewMultiSelect[string]().
			Title("Coauthors").
			Description("Select any coauthors for this commit").
			Options(coAuthors...).
			Value(&newCommit.Coauthors),
	).WithHideFunc(func() bool {
		return len(coAuthors) < 1
	}))
	mainForm := huh.NewForm(groups...).WithTheme(theme)

	if err := mainForm.Run(); err != nil {
		fail(ErrorString, err)
	}
}

// buildTrailers returns the trailers for the commit: the breaking change description,
// the ticket number if a ticket trailer is configured, and any coauthors
func buildTrailers(config LoadConfigReturn, newCommit Commit) []cfg.Trailer {
	var trailers []cfg.Trailer
	breakingChangeDescription := strings.TrimSpace(newCommit.BreakingChangeDescription)
	if newCommit.IsBreakingChange && breakingChangeDescription != "" {
		trailers = append(trailers, cfg.Trailer{Key: "BREAKING-CHANGE", Value: breakingChangeDescription})
	}
	ticketNumber := strings.TrimSpace(newCommit.TicketNumber)
	if config.TicketTrailer != "" && hasBoard(newCommit.Board) && ticketNumber != "" {
		trailers = append(trailers, cfg.Trailer{Key: config.TicketTrailer, Value: ticketNumber})
	}
	return append(trailers, cfg.CoAuthorTrailers(newCommit.Coauthors)...)
}

// buildMessage builds the commit message from the configured template
func buildMessage(config LoadConfigReturn, newCommit Commit) string {
	message, err := renderMessage(config, newCommit)
	if err != nil {
		fail(ErrorString, err)
	}
	return message
}

// renderMessage renders the configured template for the commit, using the ticket template if the commit has a board
func renderMessage(config LoadConfigReturn, newCommit Commit) (string, error) {
	var tmpl *template.Template
	if hasBoard(newCommit.Board) {
		tmpl = template.Must(template.New("message").Parse(config.MessageWithTicketTemplate))
	} else {
		tmpl = template.Must(template.New("message").Parse(config.MessageTemplate))
	}
	buf := new(bytes.Buffer)
	if err := tmpl.Execute(buf, newCommit); err != nil {
		return "", err
	}
	return buf.String(), nil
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
