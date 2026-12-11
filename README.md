<div align="center">
  <h1>️☄ meteor ☄</h1>
  <img alt="GitHub Release" src="https://img.shields.io/github/v/release/stefanlogue/meteor">
  <h5>Meteor is a simple, highly customisable CLI tool that helps you to write <a href="https://www.conventionalcommits.org/">conventional commits</a> with git.</h5>
</div>

You can call `meteor` where you'd normally type `git commit`. Any `git commit`
flags can still be passed after `--`, e.g. `meteor -- --amend`. Run
`meteor --help` to see everything meteor can do.

![Demo](demos/demo-without-boards.gif)

## Installation

### Homebrew

```console
brew tap stefanlogue/tools
brew install --cask meteor
```

> [!IMPORTANT]
> If you previously installed `meteor` from the formula, you'll need to
> uninstall it before installing it from the cask

### Scoop

```console
scoop bucket add stefanlogue https://github.com/stefanlogue/scoops
scoop install stefanlogue/meteor
```

### Go

Install with Go (1.21+):

```console
go install github.com/stefanlogue/meteor@latest
```

Or grab a binary from [the latest release](https://github.com/stefanlogue/meteor/releases/latest).

## Using meteor as your git editor

Instead of calling `meteor` directly, you can have `git commit` launch meteor
to write the commit message by passing the `--as-git-editor` (`-e`) flag:

```console
GIT_EDITOR="meteor -e" git commit
```

or set it as your editor for every commit:

```console
git config --global core.editor "meteor -e"
```

meteor writes the message to the file git gives it, and git finishes the
commit as normal. Answering "No." at "Ready to commit?" leaves the message
empty, which aborts the commit.

When git already has a message for the commit, such as with `git commit
--amend`, or rewording or squashing during `git rebase -i`, meteor skips
straight to editing that message.

git also uses its editor for things that aren't commit messages, like the
`git rebase -i` todo list and `git tag -a` messages. meteor hands those over to
your regular editor (`$VISUAL`, then `$EDITOR`, then `vi`).

## Non-interactive use (scripts and AI agents)

Pass the parts of the commit as flags to skip the wizard entirely, for use in
scripts or by AI coding agents that can't drive an interactive prompt:

```console
meteor --type feat --scope api --message "add login" \
       --body "Adds the login endpoint" \
       --coauthor "Jane Doe <jane@example.com>"
```

| Flag | Description |
| --- | --- |
| `--type` | The commit type, e.g. `feat` (required) |
| `--message` | The commit message, the `@message` part of the template (required) |
| `--scope` | The scope of the changes |
| `--body` | The commit body |
| `--breaking` | Mark the commit as a breaking change |
| `--breaking-description` | Describe the breaking change in a `BREAKING-CHANGE` trailer, implies `--breaking` |
| `--ticket` | The ticket number, e.g. `COMP-123`, or `NONE` for no ticket |
| `--coauthor` | A coauthor as `"Name <email>"`, can be repeated |
| `--dry-run` | Print the commit message instead of committing |

The flags are checked against your config: the type and scope must be ones
you've configured (unless `allowCustomPrefixes` or `allowCustomScopes` are
set), the ticket must belong to one of your boards, and the title and body
must fit within your character limits. If something isn't valid, meteor exits
with an error listing the valid options. The message is built from your
message templates and the body is wrapped to `commitBodyLineLength`, just like
in the wizard.

When you have boards configured and don't pass `--ticket`, meteor uses the
ticket in the current branch name (e.g. `COMP-123-add-login`), if there is one.
Unlike the wizard, it doesn't look through previous commits for one.

To pass flags to `git commit`, put them after `--`:

```console
meteor --type fix --message "handle empty input" -- --signoff
```

If meteor isn't running in a terminal and none of these flags are passed, it
exits with an error instead of starting the wizard. When used as your git
editor without a terminal, it keeps any message git already has (for example
when amending, or during `git rebase -i`), and otherwise aborts the commit.

## Showing the commit conventions

`meteor rules` prints the commit conventions from your config for the current
repo: the message format, types, scopes, boards, the ticket in the current
branch name, character limits and coauthors. Pass `--json` to get them in a
form that scripts and AI agents can read before committing with the flags
above:

```console
$ meteor rules --json
{
  "messageFormat": "TYPE(SCOPE): MESSAGE",
  "messageWithTicketFormat": "TICKET(SCOPE): <TYPE> MESSAGE",
  "types": [
    { "type": "feat", "description": "a new feature" },
    { "type": "fix", "description": "a bug fix" }
  ],
  "allowCustomTypes": false,
  "scopes": ["api", "ui"],
  "allowCustomScopes": false,
  "boards": ["COMP"],
  "branchTicket": "COMP-123",
  "ticketTrailer": "Issue",
  "commitTitleCharLimit": 48,
  "commitBodyCharLimit": 0,
  "commitBodyLineLength": 72,
  "coauthors": ["Jane Doe <jane@example.com>"]
}
```

`messageWithTicketFormat` is only included when you have boards configured,
`branchTicket` when the branch name has a ticket in it, and `ticketTrailer`
when you have boards and a [ticket trailer](#trailers) configured. A
`commitBodyCharLimit` or `commitBodyLineLength` of `0` means there's no limit.
`allowCustomScopes` is `true` when you haven't configured any scopes, as any
scope can be used.

## Checking commit messages

`meteor lint <file>` checks a commit message against your config, so you can
enforce your conventions on commits that weren't made with meteor, including
ones made by AI agents running `git commit -m`. Pass `-` to read the message
from stdin.

It checks that the title matches one of your message templates, that the type,
scope and ticket are ones you've configured, and that the title and body fit
within your character limits. Trailers like `Co-authored-by` don't count
towards the body limit. Messages that git writes itself, such as merges,
reverts and `fixup!` commits, are skipped.

To check every commit, call it from a `commit-msg` hook, e.g. in
`.git/hooks/commit-msg` (make sure the file is executable):

```sh
#!/bin/sh
exec meteor lint "$1"
```

If the message doesn't follow your conventions, the commit is aborted with an
error listing everything that needs fixing:

```console
$ git commit -m "feature(db): add login"
The commit message doesn't follow this repo's commit conventions:
  - type "feature" is not allowed; valid types: feat, fix, build, chore, ci, docs, perf, refactor, revert, style, test
  - scope "db" is not allowed; valid scopes: api, ui
```

## Using meteor with AI agents

AI coding agents can't use the wizard, but they can use everything above.
To get an agent committing in line with your conventions:

1. Tell it to use meteor by adding something like this to your `AGENTS.md`,
   `CLAUDE.md` or other agent instructions:

   ```markdown
   ## Committing

   Commit with `meteor` rather than `git commit -m`:

   1. Run `meteor rules --json` to see the allowed types, scopes, boards and
      limits for this repo.
   2. Check the message with `--dry-run`, e.g.
      `meteor --type feat --scope api --message "add login" --dry-run`,
      adding `--body`, `--breaking` (or `--breaking-description` to say what
      breaks), `--ticket` and `--coauthor` as needed.
   3. Run the same command without `--dry-run` to commit. Put any
      `git commit` flags after `--`.
   4. If meteor exits with an error, fix the values it lists and try again.

   Run `meteor --help` for all the options.
   ```

2. Set up the [`commit-msg` hook](#checking-commit-messages), so that commits
   the agent makes with `git commit` anyway still have to follow your
   conventions.

Agents that look at `meteor --help` before using it will find the same steps
there.

## Customisation

You can customise the options available by creating a `.meteor.json` file
anywhere in the directory tree (at or above the current working directory). The
config file closest to the current working directory will be preferred. This
enables you to have different configs for different parent directories, such as
one for your personal work, one for your actual work, one for open source work
etc. For global configurations you can create a `config.json` file in the
`~/.config/meteor/` directory.

The content should be in the following format:

```json
{
  "boards": [
    { "name": "COMP" },
    { "name": "PERS" }
  ],
  "coauthors": [
    { "name": "John Doe", "email": "john.doe@email.com" }
  ],
  "prefixes": [
    { "type":  "feat", "description":  "a new feature"},
    { "type":  "fix", "description":  "a bug fix"},
    { "type":  "bug", "description":  "introducing a bug"}
  ],
  "commitTitleCharLimit": 60,
  "commitBodyCharLimit": 60,
  "commitBodyLineLength": 40,
  "readContributorsFromGit": true,
  "allowCustomPrefixes": true
}
```

### Boards

![Demo with boards](demos/demo-with-boards.gif)

If you use boards (Jira etc) but need a way to have commits without one, add the
following to the `boards` array:

```json
{
  "boards": [
    { "name": "COMP" },
    { "name": "NONE" }
  ]
}
```

If you want to define a set of predefined scopes to select from rather than
typing the scope, a `scopes` array can be added to your config:

> [!WARNING]
> Setting predefined scopes removes the ability to type the scope, unless
> `allowCustomScopes` is set to `true` in your config file

```json
{
  "scopes": [
    { "name": "scope1" },
    { "name": "scope2"}
  ]
}
```

### Line wrapping

To enforce line wrapping on the commit body, set the `commitBodyLineLength`
config option to any integer greater than or equal to 20.

### Message Templates

If the default commit message templates aren't exactly what you're looking for,
you can provide your own! The syntax can be seen in the defaults below:

```json
{
  "messageTemplate": "@type(@scope): @message",
  "messageWithTicketTemplate": "@ticket(@scope): <@type> @message"
}
```

`messageTemplate` needs to have:

- `@type`: the conventional commit type i.e. `feat`, `chore` etc.
- `@message`: the commit message
- `(@scope)`: (optional but recommended) the scope of the commit, must be within
parentheses

`messageWithTicketTemplate` also additionally takes `@ticket`

### Trailers

meteor adds [trailers](https://git-scm.com/docs/git-interpret-trailers) to the
end of the commit message, in this order:

- `BREAKING-CHANGE: <description>`: when you mark a commit as a breaking change,
meteor asks you to describe it. Leave the description blank to skip the
trailer. Passing `--skip-breaking-change` (`-b`) skips both the question and
the trailer. [Without the wizard](#non-interactive-use-scripts-and-ai-agents),
pass the description with `--breaking-description`.
- `<key>: <ticket>`: set `ticketTrailer` to the key you'd like the ticket
number added under. This pairs well with a `messageWithTicketTemplate` that
leaves out `@ticket`, if you'd rather keep the ticket out of the commit title:

  ```json
  {
    "ticketTrailer": "Issue",
    "messageWithTicketTemplate": "@type(@scope): @message"
  }
  ```

- `Co-authored-by: <coauthor>`: one for each coauthor you select.

For example:

```text
feat(api)!: remove the v1 endpoints

BREAKING-CHANGE: the v1 endpoints have been removed, use v2 instead
Issue: ABC-123
Co-authored-by: John Doe <john.doe@email.com>
```

### Intro

If you want to skip the intro screen to save a keypress, add the following to
your config:

```json
{
  "showIntro": false
}
```
