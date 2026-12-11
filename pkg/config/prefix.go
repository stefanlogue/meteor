package config

import (
	"fmt"

	"github.com/charmbracelet/huh"
)

type Prefix struct {
	T string `json:"type"`
	D string `json:"description"`
}

type Prefixes []Prefix

// DefaultPrefixList is the prefixes used when none are configured
var DefaultPrefixList = Prefixes{
	{T: "feat", D: "a new feature"},
	{T: "fix", D: "a bug fix"},
	{T: "build", D: "changes that affect the build system or external dependencies"},
	{T: "chore", D: "changes to the build process or auxiliary tools and libraries"},
	{T: "ci", D: "changes to our CI configuration files and scripts"},
	{T: "docs", D: "documentation only changes"},
	{T: "perf", D: "a code change that improves performance"},
	{T: "refactor", D: "a code change that neither fixes a bug nor adds a feature"},
	{T: "revert", D: "reverts a previous commit"},
	{T: "style", D: "changes that do not affect the meaning of the code"},
	{T: "test", D: "adding missing tests or correcting existing tests"},
}

var (
	DefaultPrefixes           = prefixStrings(DefaultPrefixList)
	DefaultSelectablePrefixes = prefixOptions(DefaultPrefixList)
)

func (p *Prefixes) Options() []huh.Option[string] {
	if len(*p) == 0 {
		return DefaultSelectablePrefixes
	}
	return prefixOptions(*p)
}

func (p *Prefixes) Strings() []string {
	if len(*p) == 0 {
		return DefaultPrefixes
	}
	return prefixStrings(*p)
}

// List returns the configured prefixes, or the defaults if none are configured
func (p *Prefixes) List() Prefixes {
	if len(*p) == 0 {
		return DefaultPrefixList
	}
	return *p
}

func prefixOptions(prefixes Prefixes) []huh.Option[string] {
	var items []huh.Option[string]
	for _, prefix := range prefixes {
		desc := fmt.Sprintf("%s - %s", prefix.T, prefix.D)
		items = append(items, huh.NewOption(desc, prefix.T))
	}
	return items
}

func prefixStrings(prefixes Prefixes) []string {
	var items []string
	for _, prefix := range prefixes {
		items = append(items, prefix.T)
	}
	return items
}
