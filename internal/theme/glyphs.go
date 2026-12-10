package theme

import "fmt"

type Glyph uint8

const (
	Open Glyph = iota
	Done
	Cancelled
	Running
	Blocked
	Waiting
	Seq
	Group
	PriH
	PriM
	PriL
	DueLate
	DueToday
	Due
	Tag
	Time
	Notes
	ProjectGlyph
	Inbox
	Slice0
	Slice1
	Slice2
	Slice3
	Slice4
	Overdue
	Today
	Week
	Later
	Now
	Sigma
	Note
	Azure
	glyphCount
)

// glyphs holds the Nerd Font (nf-md-*) and plain form of each icon.
var glyphs = [glyphCount]struct{ nerd, plain string }{
	Open:         {"\U000F0130", "○"}, // checkbox_blank_circle_outline
	Done:         {"\U000F05E0", "✔"}, // check_circle
	Cancelled:    {"\U000F0159", "✖"}, // close_circle
	Running:      {"\U000F040C", "▶"}, // play_circle
	Blocked:      {"\U000F0029", "⊘"}, // alert_octagon
	Waiting:      {"\U000F051F", "⧗"}, // timer_sand
	Seq:          {"\U000F027B", "≡"}, // format_list_numbered
	Group:        {"\U000F0279", "☰"}, // format_list_bulleted
	PriH:         {"\U000F0DBC", "⇈"}, // chevron_triple_up
	PriM:         {"\U000F0143", "↑"}, // chevron_up
	PriL:         {"\U000F0140", "↓"}, // chevron_down
	DueLate:      {"\U000F0A31", "◉"}, // calendar_alert
	DueToday:     {"\U000F00F6", "◎"}, // calendar_today
	Due:          {"\U000F00ED", "◌"}, // calendar
	Tag:          {"\U000F04F9", "#"}, // tag
	Time:         {"\U000F13AB", "◷"}, // timer
	Notes:        {"\U000F039E", "≣"}, // note_text
	ProjectGlyph: {"\U000F024B", "◆"}, // folder
	Inbox:        {"\U000F0687", "◇"}, // inbox
	Slice0:       {"\U000F0130", "○"}, // checkbox_blank_circle_outline
	Slice1:       {"\U000F0A9F", "◔"}, // circle_slice_2
	Slice2:       {"\U000F0AA1", "◑"}, // circle_slice_4
	Slice3:       {"\U000F0AA3", "◕"}, // circle_slice_6
	Slice4:       {"\U000F0AA5", "●"}, // circle_slice_8
	Overdue:      {"\U000F0D59", "!"}, // bell_alert
	Today:        {"\U000F05A8", "☼"}, // white_balance_sunny
	Week:         {"\U000F0A33", "▦"}, // calendar_week
	Later:        {"\U000F1296", "▤"}, // tray_full
	Now:          {"\U000F140B", "»"}, // lightning_bolt
	Sigma:        {"\U000F04A0", "Σ"}, // sigma
	Note:         {"\U000F082E", "✎"}, // note_edit
	Azure:        {"\U000F0FD5", "◈"}, // microsoft_azure_devops
}

func (t Theme) I(g Glyph) string {
	if t.Nerd {
		return glyphs[g].nerd
	}
	return glyphs[g].plain
}

// Step is the circled number of a sequence step, counted from 1.
func (t Theme) Step(n int) string {
	switch {
	case n < 1:
		return ""
	case n <= 9 && t.Nerd:
		return string(rune(0xF0CA0 + 2*(n-1))) // numeric_N_circle
	case n <= 20 && !t.Nerd:
		return string(rune(0x2460 + n - 1)) // ① to ⑳
	}
	return fmt.Sprintf("(%d)", n)
}

// Slice is a progress pie in quarters.
func (t Theme) Slice(done, total int) string {
	if total == 0 {
		return t.I(Slice0)
	}
	return t.I(Slice0 + Glyph(done*4/total))
}

// Bar is a 10-cell progress bar.
func (t Theme) Bar(done, total, w int, hue Color) string {
	f := 0
	if total > 0 {
		f = done * w / total
	}
	return t.Fg(hue).Render(repeat("━", f)) + t.Fg(t.Faint).Render(repeat("━", w-f))
}

func repeat(s string, n int) string {
	if n <= 0 {
		return ""
	}
	b := make([]byte, 0, len(s)*n)
	for range n {
		b = append(b, s...)
	}
	return string(b)
}
