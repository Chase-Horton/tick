package az

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"html"
	"strings"

	htmltomarkdown "github.com/JohannesKaufmann/html-to-markdown/v2/converter"
	"github.com/JohannesKaufmann/html-to-markdown/v2/plugin/base"
	"github.com/JohannesKaufmann/html-to-markdown/v2/plugin/commonmark"
	"github.com/JohannesKaufmann/html-to-markdown/v2/plugin/strikethrough"
	"github.com/JohannesKaufmann/html-to-markdown/v2/plugin/table"
	"github.com/yuin/goldmark"
)

// HTML renders CommonMark. goldmark's extension package, for GitHub tables
// and strikethrough, is left out: its init adds half a millisecond to every
// tk command. Tables and strikethrough in a card still pull as markdown.
var (
	toHTML = goldmark.New()
	toMD   = htmltomarkdown.NewConverter(htmltomarkdown.WithPlugins(
		base.NewBasePlugin(), commonmark.NewCommonmarkPlugin(), table.NewTablePlugin(), strikethrough.NewStrikethroughPlugin()))
)

// HTML is a task file body as the HTML a card's description holds.
func HTML(md string) string {
	var b bytes.Buffer
	if err := toHTML.Convert([]byte(Normalize(md)), &b); err != nil {
		return "<pre>" + html.EscapeString(md) + "</pre>"
	}
	return strings.TrimSpace(b.String())
}

// Markdown is a card's HTML description as a task file body.
func Markdown(h string) string {
	md, err := toMD.ConvertString(h)
	if err != nil {
		return Normalize(h)
	}
	return Normalize(md)
}

// Normalize is text as sync compares it: CRLF read as LF, runs of blank
// lines collapsed to one, and whitespace trimmed from both ends. A save that
// changes nothing else is no change.
func Normalize(s string) string {
	lines := strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n")
	out := lines[:0]
	blank := false
	for _, l := range lines {
		if strings.TrimSpace(l) == "" {
			if blank {
				continue
			}
			l, blank = "", true
		} else {
			blank = false
		}
		out = append(out, l)
	}
	return strings.TrimSpace(strings.Join(out, "\n"))
}

// Hash is the base a link keeps for a description or a body: the SHA-256 of
// the normalized text, and "" for empty text.
func Hash(s string) string {
	s = Normalize(s)
	if s == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}
