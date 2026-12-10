package store

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

var (
	ErrNotFound = errors.New("not found")
	ErrExists   = errors.New("already exists")
)

// ID is the 4-char [0-9a-z] key shared by projects, tasks and notes.
type ID string

func ParseID(s string) (ID, bool) {
	if len(s) != 4 {
		return "", false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'z') {
			return "", false
		}
	}
	return ID(s), true
}

type Status string

const (
	StatusOpen      Status = "open"
	StatusDone      Status = "done"
	StatusCancelled Status = "cancelled"
	StatusBlocked   Status = "blocked"
)

// Active reports whether the task still has work left: open or blocked.
func (s Status) Active() bool { return s == StatusOpen || s == StatusBlocked }

type Priority string

const (
	NoPriority Priority = ""
	High       Priority = "h"
	Medium     Priority = "m"
	Low        Priority = "l"
)

func ParsePriority(s string) (Priority, bool) {
	switch p := Priority(s); p {
	case High, Medium, Low:
		return p, true
	}
	return "", false
}

type EventKind string

const (
	EvCreated   EventKind = "created"
	EvRenamed   EventKind = "renamed"
	EvMoved     EventKind = "moved"
	EvStart     EventKind = "start"
	EvStop      EventKind = "stop"
	EvBlock     EventKind = "block"
	EvUnblock   EventKind = "unblock"
	EvDone      EventKind = "done"
	EvCancelled EventKind = "cancelled"
	EvReopened  EventKind = "reopened"
)

type Date struct {
	Year  int
	Month time.Month
	Day   int
}

func DateOf(t time.Time) Date {
	y, m, d := t.Date()
	return Date{y, m, d}
}

func (d Date) String() string {
	return fmt.Sprintf("%04d-%02d-%02d", d.Year, d.Month, d.Day)
}

func (d Date) time() time.Time { return time.Date(d.Year, d.Month, d.Day, 0, 0, 0, 0, time.UTC) }

func (d Date) AddDays(n int) Date { return DateOf(d.time().AddDate(0, 0, n)) }

func (d Date) Before(o Date) bool { return d.time().Before(o.time()) }

// DaysSince counts whole calendar days from o to d.
func (d Date) DaysSince(o Date) int { return int(d.time().Sub(o.time()).Hours() / 24) }

var weekdays = []string{"sunday", "monday", "tuesday", "wednesday", "thursday", "friday", "saturday"}

// ParseDate reads YYYY-MM-DD, today, tomorrow, a weekday name or its first
// three letters (the next one, never today), or +Nd. The CLI and the form share it.
func ParseDate(s string, today Date) (Date, bool) {
	s = strings.ToLower(s)
	switch s {
	case "":
		return Date{}, false
	case "today":
		return today, true
	case "tomorrow":
		return today.AddDays(1), true
	}
	if n, ok := strings.CutPrefix(s, "+"); ok {
		if days, ok := strings.CutSuffix(n, "d"); ok {
			if k, err := strconv.Atoi(days); err == nil && k >= 0 && days[0] != '+' {
				return today.AddDays(k), true
			}
		}
		return Date{}, false
	}
	if len(s) >= 3 {
		for i, name := range weekdays {
			if strings.HasPrefix(name, s) {
				ahead := (i - int(today.time().Weekday()) + 6) % 7
				return today.AddDays(ahead + 1), true
			}
		}
	}
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		return Date{}, false
	}
	return DateOf(t), true
}

type Project struct {
	ID       ID
	Name     string
	Position int
}

type Task struct {
	ID         ID
	Project    ID
	Parent     ID // "" for a top-level task
	Position   int
	Sequential bool
	Title      string
	Status     Status
	Priority   Priority
	Due        *Date
	Planned    *Date
	Estimate   *int // minutes
	Tags       []string
	Created    time.Time
}

type Event struct {
	Seq    int64
	Task   ID
	At     time.Time
	Kind   EventKind
	Detail string
}

// ValidProjectName rejects names that would not survive a shell or a config key.
func ValidProjectName(s string) bool {
	return s != "" && !strings.ContainsAny(s, " \t\r\n") && s[0] != '-'
}

// Weekday is the short day name, like "Fri".
func (d Date) Weekday() string { return d.time().Weekday().String()[:3] }

// ParseEstimate reads a duration in minutes: 90m, 90, 2h, 1h30, 1h30m or 1:30.
func ParseEstimate(s string) (int, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	if h, m, ok := strings.Cut(s, ":"); ok {
		hn, err1 := strconv.Atoi(h)
		mn, err2 := strconv.Atoi(m)
		if err1 != nil || err2 != nil || hn < 0 || mn < 0 || mn > 59 || len(m) != 2 {
			return 0, false
		}
		return hn*60 + mn, hn*60+mn > 0
	}
	var mins int
	if h, rest, ok := strings.Cut(s, "h"); ok {
		hn, err := strconv.Atoi(h)
		if err != nil || hn < 0 {
			return 0, false
		}
		mins, s = hn*60, strings.TrimSuffix(rest, "m")
		if s == "" {
			return mins, mins > 0
		}
	} else {
		s = strings.TrimSuffix(s, "m")
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < 0 || s[0] == '+' {
		return 0, false
	}
	return mins + n, mins+n > 0
}

// HM formats a duration as h:mm.
func HM(d time.Duration) string {
	m := int(d / time.Minute)
	return fmt.Sprintf("%d:%02d", m/60, m%60)
}

// Opt is a field a Patch may set; Set false leaves it alone.
type Opt[T any] struct {
	Set bool
	V   T
}

func Some[T any](v T) Opt[T] { return Opt[T]{true, v} }

// Patch names the task fields an edit changes. A nil pointer value clears the field.
type Patch struct {
	Title      Opt[string]
	Priority   Opt[Priority]
	Due        Opt[*Date]
	Planned    Opt[*Date]
	Estimate   Opt[*int]
	Tags       Opt[[]string]
	Sequential Opt[bool]
}
