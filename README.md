<div align="center">
  <h1>️☄ meteor ☄</h1>
  <img alt="GitHub Release" src="https://img.shields.io/github/v/release/stefanlogue/meteor">
  <h5>Meteor is a simple, highly customisable CLI tool that helps you to write <a href="https://www.conventionalcommits.org/">conventional commits</a> with git.</h5>
</div>

You can call `meteor` where you'd normally type `git commit`. All flags
supported in `git commit` will still work.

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
the trailer.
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
