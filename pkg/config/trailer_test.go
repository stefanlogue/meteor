package config_test

import (
	"reflect"
	"testing"

	"github.com/stefanlogue/meteor/pkg/config"
)

func TestCoAuthorTrailers(t *testing.T) {
	tests := []struct {
		name      string
		coauthors []string
		want      []config.Trailer
	}{
		{
			name:      "empty slice returns no trailers",
			coauthors: []string{},
			want:      nil,
		},
		{
			name:      "none option returns no trailers",
			coauthors: []string{"none"},
			want:      nil,
		},
		{
			name:      "single coauthor",
			coauthors: []string{"John Doe <john@example.com>"},
			want: []config.Trailer{
				{Key: "Co-authored-by", Value: "John Doe <john@example.com>"},
			},
		},
		{
			name: "multiple coauthors",
			coauthors: []string{
				"John Doe <john@example.com>",
				"Jane Smith <jane@example.com>",
			},
			want: []config.Trailer{
				{Key: "Co-authored-by", Value: "John Doe <john@example.com>"},
				{Key: "Co-authored-by", Value: "Jane Smith <jane@example.com>"},
			},
		},
		{
			name: "none in middle of list short circuits",
			coauthors: []string{
				"John Doe <john@example.com>",
				"none",
				"Jane Smith <jane@example.com>",
			},
			want: nil,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := config.CoAuthorTrailers(tt.coauthors)
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("CoAuthorTrailers() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestAppendTrailers(t *testing.T) {
	trailers := []config.Trailer{
		{Key: "BREAKING-CHANGE", Value: "drops support for v1"},
		{Key: "Co-authored-by", Value: "John Doe <john@example.com>"},
	}
	tests := []struct {
		name     string
		body     string
		trailers []config.Trailer
		want     string
	}{
		{
			name:     "no trailers returns the body unchanged",
			body:     "some body\n",
			trailers: nil,
			want:     "some body\n",
		},
		{
			name:     "empty body returns only the trailers",
			body:     "",
			trailers: trailers,
			want:     "BREAKING-CHANGE: drops support for v1\nCo-authored-by: John Doe <john@example.com>",
		},
		{
			name:     "trailers are separated from the body by a blank line",
			body:     "some body",
			trailers: trailers,
			want:     "some body\n\nBREAKING-CHANGE: drops support for v1\nCo-authored-by: John Doe <john@example.com>",
		},
		{
			name:     "trailing whitespace on the body is trimmed",
			body:     "some body\n\n  ",
			trailers: trailers[1:],
			want:     "some body\n\nCo-authored-by: John Doe <john@example.com>",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := config.AppendTrailers(tt.body, tt.trailers)
			if got != tt.want {
				t.Errorf("AppendTrailers() = %q, want %q", got, tt.want)
			}
		})
	}
}
