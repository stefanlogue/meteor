package main

import (
	"reflect"
	"testing"

	cfg "github.com/stefanlogue/meteor/pkg/config"
)

func TestBuildTrailers(t *testing.T) {
	cases := []struct {
		Desc   string
		config LoadConfigReturn
		commit Commit
		want   []cfg.Trailer
	}{
		{
			"it should return no trailers for a plain commit",
			LoadConfigReturn{},
			Commit{},
			nil,
		},
		{
			"it should add a breaking change trailer with a description",
			LoadConfigReturn{},
			Commit{IsBreakingChange: true, BreakingChangeDescription: " drops support for v1 "},
			[]cfg.Trailer{{Key: "BREAKING-CHANGE", Value: "drops support for v1"}},
		},
		{
			"it should skip the breaking change trailer without a description",
			LoadConfigReturn{},
			Commit{IsBreakingChange: true, BreakingChangeDescription: "  "},
			nil,
		},
		{
			"it should skip the breaking change trailer when it isn't a breaking change",
			LoadConfigReturn{},
			Commit{BreakingChangeDescription: "drops support for v1"},
			nil,
		},
		{
			"it should add a ticket trailer when configured",
			LoadConfigReturn{TicketTrailer: "Issue"},
			Commit{Board: "ABC", TicketNumber: "ABC-123"},
			[]cfg.Trailer{{Key: "Issue", Value: "ABC-123"}},
		},
		{
			"it should skip the ticket trailer when not configured",
			LoadConfigReturn{},
			Commit{Board: "ABC", TicketNumber: "ABC-123"},
			nil,
		},
		{
			"it should skip the ticket trailer without a board",
			LoadConfigReturn{TicketTrailer: "Issue"},
			Commit{Board: "NONE", TicketNumber: "ABC-123"},
			nil,
		},
		{
			"it should order breaking change, ticket, then coauthors",
			LoadConfigReturn{TicketTrailer: "Refs"},
			Commit{
				Board:                     "ABC",
				TicketNumber:              "ABC-123",
				IsBreakingChange:          true,
				BreakingChangeDescription: "drops support for v1",
				Coauthors:                 []string{"Jane <jane@example.com>"},
			},
			[]cfg.Trailer{
				{Key: "BREAKING-CHANGE", Value: "drops support for v1"},
				{Key: "Refs", Value: "ABC-123"},
				{Key: "Co-authored-by", Value: "Jane <jane@example.com>"},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.Desc, func(t *testing.T) {
			got := buildTrailers(tc.config, tc.commit)
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("expected %v, got %v", tc.want, got)
			}
		})
	}
}
