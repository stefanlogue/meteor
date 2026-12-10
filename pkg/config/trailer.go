package config

import (
	"fmt"
	"strings"
)

// Trailer is a "Key: Value" line in the final paragraph of a commit message
type Trailer struct {
	Key   string
	Value string
}

// CoAuthorTrailers returns a Co-authored-by trailer, which GitHub recognises, for each coauthor,
// or nil if "none" was selected
func CoAuthorTrailers(coauthors []string) []Trailer {
	var trailers []Trailer
	for _, coauthor := range coauthors {
		if coauthor == "none" {
			return nil
		}
		trailers = append(trailers, Trailer{Key: "Co-authored-by", Value: coauthor})
	}
	return trailers
}

// AppendTrailers appends the trailers to the body as its final paragraph, one "Key: Value" per line
func AppendTrailers(body string, trailers []Trailer) string {
	if len(trailers) == 0 {
		return body
	}

	lines := make([]string, 0, len(trailers))
	for _, trailer := range trailers {
		lines = append(lines, fmt.Sprintf("%s: %s", trailer.Key, trailer.Value))
	}
	trailerBlock := strings.Join(lines, "\n")

	body = strings.TrimRight(body, " \t\r\n")
	if body == "" {
		return trailerBlock
	}
	return body + "\n\n" + trailerBlock
}
