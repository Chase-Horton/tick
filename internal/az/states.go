// Package az links tk tasks to Azure Boards cards: a REST client that signs
// in through the az CLI, the mapping between tk statuses and each work item
// type's states, and Plan, the pure reconcile that tk az status prints and
// tk az sync applies.
package az

import (
	"strings"

	"github.com/Chase-Horton/tick/internal/store"
)

// Level is where a task stands, in the terms both sides share.
type Level uint8

const (
	Open      Level = iota // never started
	Started                // has a start event, or Azure has it in progress
	Blocked                // waiting on someone outside
	Done                   // finished
	Cancelled              // will not be done
	levelCount
)

// String is the level's name, as the [az.states."<type>"] keys spell it.
func (l Level) String() string { return store.AzLevels[l] }

// Azure's fixed state categories.
const (
	Proposed   = "Proposed"
	InProgress = "InProgress"
	Resolved   = "Resolved"
	Completed  = "Completed"
	Removed    = "Removed"
)

// State is one entry of a work item type's states response.
type State struct {
	Name     string `json:"name"`
	Category string `json:"category"`
}

// States is one work item type's workflow mapped to levels.
type States struct {
	Type            string
	List            []State
	Target          [levelCount]string // the state a task at each level pushes
	BlockedFallback bool               // no blocked state: Blocked pushes the started state
	override        map[string]Level   // state names the config pins to a level
	blocked         string
}

// MapStates maps a type's states by category. Never started is the first
// Proposed state; started the first In Progress state that is not the blocked
// state; blocked the state named cfg.BlockedState; done the first Completed;
// cancelled the first Removed, else the done state. [az.states."<type>"]
// names win over all of these.
func MapStates(typ string, list []State, cfg store.Az) States {
	s := States{Type: typ, List: list, blocked: cfg.BlockedState, override: map[string]Level{}}
	first := func(category string, skip string) string {
		for _, st := range list {
			if st.Category == category && !strings.EqualFold(st.Name, skip) {
				return st.Name
			}
		}
		return ""
	}
	s.Target[Open] = first(Proposed, "")
	s.Target[Started] = first(InProgress, cfg.BlockedState)
	if s.Target[Started] == "" {
		s.Target[Started] = first(Resolved, "")
	}
	for _, st := range list {
		if strings.EqualFold(st.Name, cfg.BlockedState) {
			s.Target[Blocked] = st.Name
		}
	}
	s.Target[Done] = first(Completed, "")
	s.Target[Cancelled] = first(Removed, "")
	if s.Target[Cancelled] == "" {
		s.Target[Cancelled] = s.Target[Done]
	}
	for i, key := range store.AzLevels {
		if name := cfg.States[typ][key]; name != "" {
			s.Target[i] = name
			s.override[name] = Level(i)
		}
	}
	if s.Target[Blocked] == "" {
		s.Target[Blocked], s.BlockedFallback = s.Target[Started], true
	}
	return s
}

// Level reads a state name as a level, and false for a state the type lacks.
func (s States) Level(name string) (Level, bool) {
	if l, ok := s.override[name]; ok {
		return l, true
	}
	if strings.EqualFold(name, s.blocked) {
		return Blocked, true
	}
	for _, st := range s.List {
		if st.Name != name {
			continue
		}
		switch st.Category {
		case Proposed:
			return Open, true
		case InProgress:
			return Started, true
		case Resolved, Completed:
			return Done, true
		case Removed:
			return Cancelled, true
		}
	}
	return Open, false
}

// Closed reports whether a state is in the Completed or Removed category.
func (s States) Closed(name string) bool {
	for _, st := range s.List {
		if st.Name == name {
			return st.Category == Completed || st.Category == Removed
		}
	}
	return false
}

// compatible reports whether a task at level tk agrees with a card at level
// card. A task never started agrees with a card in progress: tk has no way to
// record "not started any more", so it never pushes one.
func compatible(tk, card Level) bool { return tk == card || tk == Open && card == Started }
