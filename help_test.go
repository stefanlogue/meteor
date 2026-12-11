package main

import (
	"slices"
	"strings"
	"testing"

	flag "github.com/spf13/pflag"
)

func TestHelpListsEveryFlag(t *testing.T) {
	var help strings.Builder
	printHelp(&help)

	flag.CommandLine.VisitAll(func(f *flag.Flag) {
		inGroup := slices.ContainsFunc(helpFlagGroups, func(group struct {
			title string
			names []string
		},
		) bool {
			return slices.Contains(group.names, f.Name)
		})
		if !inGroup {
			t.Errorf("flag --%s isn't in any of the help's flag groups", f.Name)
		}
		if !strings.Contains(help.String(), "--"+f.Name) {
			t.Errorf("expected the help to show --%s", f.Name)
		}
	})
}

func TestWriteFlags(t *testing.T) {
	var s strings.Builder
	writeFlags(&s, []string{TypeFlag, CoauthorFlag, DryRunFlag, AsGitEditor})

	for _, want := range []string{
		"      --type string ",
		"      --coauthor string ",
		"      --dry-run ",
		"  -e, --as-git-editor ",
	} {
		if !strings.Contains(s.String(), want) {
			t.Errorf("expected %q in:\n%s", want, s.String())
		}
	}
	if strings.Contains(s.String(), "true|false") {
		t.Errorf("expected bool flags without a value, got:\n%s", s.String())
	}
}
