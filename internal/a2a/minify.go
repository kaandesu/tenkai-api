package a2a

import (
	"regexp"
	"strings"
)

var whitespaceRe = regexp.MustCompile(`\s+`)

func MinifyHTML(html string) string {
	return strings.TrimSpace(whitespaceRe.ReplaceAllString(html, " "))
}
