// Package theme holds tk's palettes and glyphs. The board, reports, the form
// and `tk ui` take every colour and icon from here.
package theme

import (
	"fmt"
	"strconv"
	"strings"
	"sync"

	"github.com/charmbracelet/lipgloss"
)

// Color is "" for the terminal default, "#rrggbb", or an ANSI index "0" to "15".
type Color string

type Palette struct {
	Hues                                                    []Color // project colours, by position
	Neutral                                                 Color   // the inbox's colour
	HueFg                                                   Color   // text on a hue background
	Text, Sub, Dim, Faint                                   Color
	Red, RedDim, Peach, Yellow, Green, DoneGreen, Blue, Sky Color
	AccentBg, AccentFg, ChipBg                              Color
	Tags                                                    []Color
}

// Rich is Catppuccin Mocha in truecolor.
var Rich = Palette{
	Hues:    []Color{"#94e2d5", "#cba6f7", "#89b4fa", "#a6e3a1", "#f5c2e7", "#74c7ec", "#b4befe", "#f9e2af", "#f2cdcd", "#eba0ac"},
	Neutral: "#a6adc8", HueFg: "#11111b",
	Text: "#cdd6f4", Sub: "#a6adc8", Dim: "#6c7086", Faint: "#45475a",
	Red: "#f38ba8", RedDim: "#9a5d72", Peach: "#fab387", Yellow: "#f9e2af",
	Green: "#a6e3a1", DoneGreen: "#5e8a5e", Blue: "#89b4fa", Sky: "#89dceb",
	AccentBg: "#fab387", AccentFg: "#11111b", ChipBg: "#313244",
	Tags: []Color{"#f5c2e7", "#89dceb", "#b4befe", "#f2cdcd", "#74c7ec"},
}

// ANSI uses the terminal's 16 colours.
var ANSI = Palette{
	Hues:    []Color{"6", "5", "4", "2", "13", "14", "12", "3"},
	Neutral: "7", HueFg: "0",
	Text: "", Sub: "7", Dim: "8", Faint: "8",
	Red: "9", RedDim: "1", Peach: "11", Yellow: "3",
	Green: "10", DoneGreen: "2", Blue: "12", Sky: "14",
	AccentBg: "11", AccentFg: "0", ChipBg: "",
	Tags: []Color{"13", "14", "12", "5", "6"},
}

type Profile uint8

const (
	NoColor Profile = iota
	ANSI16
	TrueColor
)

type Theme struct {
	Palette
	Profile Profile
	Nerd    bool
}

// New builds a theme from the [ui] theme and icons keys. color false drops
// every colour and attribute but keeps glyphs and layout.
func New(name, icons string, color bool) Theme {
	t := Theme{Palette: Rich, Profile: TrueColor, Nerd: icons != "plain"}
	if name == "ansi" {
		t.Palette, t.Profile = ANSI, ANSI16
	}
	if !color {
		t.Profile = NoColor
	}
	return t
}

// Style is a set of SGR attributes. It renders with plain string building,
// which keeps a 2,000-row board cheap.
type Style struct {
	prof                        Profile
	fg, bg                      Color
	bold, faint, italic, strike bool
	reverse                     bool
}

func (t Theme) Fg(c Color) Style { return Style{prof: t.Profile, fg: c} }
func (t Theme) Plain() Style     { return Style{prof: t.Profile} }
func (s Style) Bg(c Color) Style { s.bg = c; return s }
func (s Style) Bold() Style      { s.bold = true; return s }
func (s Style) Faint() Style     { s.faint = true; return s }
func (s Style) Italic() Style    { s.italic = true; return s }
func (s Style) Strike() Style    { s.strike = true; return s }
func (s Style) Reverse() Style   { s.reverse = true; return s }
func (s Style) Render(x string) string {
	if s.prof == NoColor || x == "" {
		return x
	}
	codes := s.codes()
	if codes == "" {
		return x
	}
	return "\x1b[" + codes + "m" + x + "\x1b[0m"
}

func (s Style) codes() string {
	var c []string
	for _, a := range []struct {
		on   bool
		code string
	}{{s.bold, "1"}, {s.faint, "2"}, {s.italic, "3"}, {s.reverse, "7"}, {s.strike, "9"}} {
		if a.on {
			c = append(c, a.code)
		}
	}
	if f := colorCode(s.fg, s.prof, false); f != "" {
		c = append(c, f)
	}
	if b := colorCode(s.bg, s.prof, true); b != "" {
		c = append(c, b)
	}
	return strings.Join(c, ";")
}

// codeCache memoizes colorCode; a board renders a few dozen colours thousands of times.
var codeCache sync.Map // codeKey -> string

type codeKey struct {
	c    Color
	prof Profile
	bg   bool
}

func colorCode(c Color, prof Profile, bg bool) string {
	if c == "" {
		return ""
	}
	k := codeKey{c, prof, bg}
	if v, ok := codeCache.Load(k); ok {
		return v.(string)
	}
	code := computeCode(c, prof, bg)
	codeCache.Store(k, code)
	return code
}

func computeCode(c Color, prof Profile, bg bool) string {
	if c[0] == '#' && len(c) == 7 {
		if prof != TrueColor {
			return ""
		}
		v, err := strconv.ParseUint(string(c[1:]), 16, 32)
		if err != nil {
			return ""
		}
		kind := "38"
		if bg {
			kind = "48"
		}
		return fmt.Sprintf("%s;2;%d;%d;%d", kind, v>>16, v>>8&0xff, v&0xff)
	}
	n, err := strconv.Atoi(string(c))
	if err != nil || n < 0 || n > 15 {
		return ""
	}
	base := 30
	if bg {
		base = 40
	}
	if n >= 8 {
		base += 60
		n -= 8
	}
	return strconv.Itoa(base + n)
}

// Lip converts a palette colour for lipgloss-based widgets such as text inputs.
func (t Theme) Lip(c Color) lipgloss.TerminalColor {
	if c == "" || t.Profile == NoColor {
		return lipgloss.NoColor{}
	}
	return lipgloss.Color(string(c))
}

// ProjectHue is a project's stable colour, by its position. The inbox is neutral.
func (t Theme) ProjectHue(name string, position int) Color {
	if name == "inbox" {
		return t.Neutral
	}
	return t.Hues[position%len(t.Hues)]
}

// ProjectIcon is the inbox tray for the inbox and a diamond for any other project.
func (t Theme) ProjectIcon(name string) string {
	if name == "inbox" {
		return t.I(Inbox)
	}
	return t.I(ProjectGlyph)
}

// TagColor hashes a tag onto the tag colours.
func (t Theme) TagColor(tag string) Color {
	h := 0
	for _, r := range tag {
		h = h*31 + int(r)
	}
	if h < 0 {
		h = -h
	}
	return t.Tags[h%len(t.Tags)]
}
