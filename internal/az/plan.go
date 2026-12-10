package az

import (
	"fmt"
	"strings"
	"time"

	"github.com/Chase-Horton/tick/internal/store"
)

// Local is a linked task as Plan sees it.
type Local struct {
	Title        string
	Status       store.Status
	LastStart    time.Time // the latest start event of the task or a subtask; zero when never started
	Reason       string    // the block reason, for a blocked task
	Body         string    // the task file below its heading, markdown
	OpenSubtasks int       // subtasks still open or blocked
}

// Level is where the task stands.
func (l Local) Level() Level {
	switch l.Status {
	case store.StatusDone:
		return Done
	case store.StatusCancelled:
		return Cancelled
	case store.StatusBlocked:
		return Blocked
	}
	if !l.LastStart.IsZero() {
		return Started
	}
	return Open
}

// Card is a work item as the batch call returns it.
type Card struct {
	ID          int
	Rev         int
	Type        string
	Title       string
	State       string
	Description string // HTML
}

// Remote is what Azure holds: every linked card that still exists, plus the
// open cards assigned to you.
type Remote struct {
	Cards map[int]Card
	Mine  []int // open cards assigned to you, in query order
}

// Field is one part of a card that syncs both ways.
type Field uint8

const (
	FieldTitle Field = iota
	FieldState
	FieldDesc // the card's description and the task file's body
	fieldCount
)

var fieldNames = [fieldCount]string{"title", "state", "desc"}

// String is the field's name, as --ours=<field> spells it.
func (f Field) String() string { return fieldNames[f] }

// ParseField reads a field name; "description" is desc.
func ParseField(s string) (Field, bool) {
	if s == "description" {
		return FieldDesc, true
	}
	for f, name := range fieldNames {
		if s == name {
			return Field(f), true
		}
	}
	return 0, false
}

// Kind names what sync does with a change.
type Kind uint8

const (
	Push       Kind = iota // only tk changed the field: write it to the card
	Pull                   // only Azure changed it: write it to the task
	Conflict               // both changed it, to different values: write neither
	Deleted                // the card is gone from Azure: report only
	Reassigned             // the card is assigned to someone else: report only
	Untracked              // an open card assigned to you with no task
)

// Change is one field of one card in tk az status, and one step of tk az sync.
type Change struct {
	Kind  Kind
	Field Field    // Push, Pull and Conflict
	Task  store.ID // "" for Untracked
	Card  int
	Title string // the card's title; the task's when the title is pushed
	// From and To are the value before and after the write. State: Azure
	// state names. Conflict: To is tk's value and From is Azure's.
	From, To string
	Tk       Level // the task's level
	Theirs   Level // State, Pull: the card's level, which the task takes
	// Desc: the lines the write adds to and removes from the other side.
	Added, Removed int
	Note           string // Untracked: the work item type; otherwise a remark
}

// Writes reports whether sync acts on the change. The rest are reported only.
func (c Change) Writes() bool { return c.Kind == Push || c.Kind == Pull }

// Side settles a conflict: Ours pushes tk's value, Theirs takes Azure's.
type Side uint8

const (
	Unresolved Side = iota
	Ours
	Theirs
)

// Resolution is the side each field's conflicts settle to.
type Resolution [fieldCount]Side

// All settles every field to s.
func All(s Side) Resolution { return Resolution{s, s, s} }

// Plan compares each link's base with both sides, field by field, and lists
// what changed. It does no I/O. links is every link in the configured
// project, local holds their tasks, and states holds the workflow of every
// type in remote.
//
// A field that changed on one side only is pushed or pulled. A field that
// changed on both sides to the same value needs no write; sync only moves its
// base. A field that changed on both sides to different values is a Conflict
// unless res settles it, and the card's other fields still sync. A card
// deleted or assigned to someone else is reported and left alone.
func Plan(links []store.AzLink, local map[store.ID]Local, remote Remote, states map[string]States, res Resolution) []Change {
	mine := map[int]bool{}
	for _, id := range remote.Mine {
		mine[id] = true
	}
	linked := map[int]bool{}
	var out []Change
	for _, l := range links {
		linked[l.Card] = true
		loc := local[l.Task]
		c, ok := remote.Cards[l.Card]
		ch := Change{Task: l.Task, Card: l.Card, Title: l.BaseTitle, Tk: loc.Level()}
		if !ok {
			ch.Kind, ch.From = Deleted, l.BaseState
			out = append(out, ch)
			continue
		}
		ch.Title = c.Title
		st := states[c.Type]
		if !mine[c.ID] && !st.Closed(c.State) {
			ch.Kind = Reassigned
			out = append(out, ch)
			continue
		}
		var cs []Change
		add := func(f Field, k Kind, ok bool, set func(*Change)) {
			if !ok {
				return
			}
			x := ch
			x.Field, x.Kind = f, k
			set(&x)
			cs = append(cs, x)
		}

		// Title.
		k, ok := decide(loc.Title != l.BaseTitle, c.Title != l.BaseTitle, loc.Title == c.Title, res[FieldTitle])
		if ok && k == Push {
			ch.Title = loc.Title
		}
		add(FieldTitle, k, ok, func(x *Change) {
			x.From, x.To = c.Title, loc.Title
			if k == Pull {
				x.From, x.To = loc.Title, c.Title
			}
		})

		// State. A start before the base was already there when the card was
		// last synced, so it does not move the task off a card that is not
		// started. A task never started agrees with a card in progress.
		tk := loc.Level()
		want := st.Target[tk]
		baseLevel, known := st.Level(l.BaseState)
		cardLevel, _ := st.Level(c.State)
		startedBefore := tk == Started && known && baseLevel == Open && !loc.LastStart.After(l.SyncedAt)
		tkMoved := want != "" && want != l.BaseState && !(known && compatible(tk, baseLevel)) && !startedBefore
		azMoved := c.State != l.BaseState
		k, ok = decide(tkMoved, azMoved, tkMoved && azMoved && (want == c.State || compatible(tk, cardLevel)), res[FieldState])
		add(FieldState, k, ok, func(x *Change) {
			x.From, x.To = c.State, want
			switch {
			case k == Push && tk == Blocked && st.BlockedFallback:
				x.Note = "no " + st.blocked + " state"
			case k == Pull:
				x.From, x.To, x.Theirs = l.BaseState, c.State, cardLevel
				if n := loc.OpenSubtasks; n == 1 && cardLevel >= Done {
					x.Note = "1 subtask still open"
				} else if n > 1 && cardLevel >= Done {
					x.Note = fmt.Sprintf("%d subtasks still open", n)
				}
			}
		})

		// Description.
		theirs := Markdown(c.Description)
		ours := Normalize(loc.Body)
		k, ok = decide(Hash(ours) != l.BaseBody, Hash(c.Description) != l.BaseDesc, ours == theirs, res[FieldDesc])
		add(FieldDesc, k, ok, func(x *Change) {
			if k == Pull {
				x.Added, x.Removed = lineDiff(ours, theirs)
			} else {
				x.Added, x.Removed = lineDiff(theirs, ours)
			}
		})

		out = append(out, cs...)
	}
	for _, id := range remote.Mine {
		if c, ok := remote.Cards[id]; ok && !linked[id] {
			out = append(out, Change{Kind: Untracked, Card: id, Title: c.Title, To: c.State, Note: c.Type})
		}
	}
	return out
}

// decide settles one field from whether each side moved off the base and
// whether the two sides now agree. ok is false when there is nothing to do.
func decide(tk, az, same bool, s Side) (k Kind, ok bool) {
	switch {
	case !tk && !az, same:
		return 0, false
	case tk && !az, tk && az && s == Ours:
		return Push, true
	case az && !tk, tk && az && s == Theirs:
		return Pull, true
	}
	return Conflict, true
}

// Next is a link's base after sync: after is the card as Azure returned it
// and body the task file's body as it now stands. A field whose conflict
// sync left alone keeps its base. moved reports whether the base changed,
// apart from the revision.
func Next(l store.AzLink, after Card, body string, cs []Change, now time.Time) (next store.AzLink, moved bool) {
	keep := [fieldCount]bool{}
	for _, c := range cs {
		if c.Kind == Conflict && c.Card == l.Card {
			keep[c.Field] = true
		}
	}
	next = l
	if !keep[FieldTitle] {
		next.BaseTitle = after.Title
	}
	if !keep[FieldState] {
		next.BaseState = after.State
	}
	if !keep[FieldDesc] {
		next.BaseDesc, next.BaseBody = Hash(after.Description), Hash(body)
	}
	moved = next != l
	next.BaseRev, next.SyncedAt = after.Rev, now
	return next, moved
}

// lineDiff counts the lines b adds to a and the lines it drops from a, by
// their longest common subsequence.
func lineDiff(a, b string) (added, removed int) {
	x, y := lines(a), lines(b)
	prev, cur := make([]int, len(y)+1), make([]int, len(y)+1)
	for i := range x {
		for j := range y {
			if x[i] == y[j] {
				cur[j+1] = prev[j] + 1
			} else {
				cur[j+1] = max(prev[j+1], cur[j])
			}
		}
		prev, cur = cur, prev
	}
	common := prev[len(y)]
	return len(y) - common, len(x) - common
}

func lines(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}
