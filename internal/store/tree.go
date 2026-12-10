package store

import (
	"sort"
	"time"
)

// State is what a list shows for a task, derived from status and the tree.
type State uint8

const (
	StateOpen State = iota
	StateDone
	StateCancelled
	StateBlocked // status blocked: waiting on someone outside
	StateRed     // a group whose work has stopped
	StateWaiting // after the current step of a sequence
)

// Stopped reports whether the task shows red with a `blocked Nd` label.
func (s State) Stopped() bool { return s == StateBlocked || s == StateRed }

type Node struct {
	Task
	Children []*Node
	State    State
	Since    time.Time // when it stopped, for Stopped states
}

type ProjectTree struct {
	Project
	Roots []*Node
	Red   bool
	Since time.Time
}

// BuildTree arranges one project's tasks into a tree and derives every display
// state. blockedAt holds the time of each task's latest block event. It is the
// only place display state is computed.
func BuildTree(p Project, tasks []Task, blockedAt map[ID]time.Time) *ProjectTree {
	nodes := map[ID]*Node{}
	for _, t := range tasks {
		nodes[t.ID] = &Node{Task: t}
	}
	pt := &ProjectTree{Project: p}
	for _, t := range tasks {
		n := nodes[t.ID]
		if parent := nodes[t.Parent]; parent != nil {
			parent.Children = append(parent.Children, n)
		} else {
			pt.Roots = append(pt.Roots, n)
		}
	}
	byPos := func(ns []*Node) {
		sort.SliceStable(ns, func(i, j int) bool { return ns[i].Position < ns[j].Position })
	}
	byPos(pt.Roots)
	for _, n := range nodes {
		byPos(n.Children)
	}
	for _, n := range pt.Roots {
		derive(n, false, blockedAt)
	}
	pt.Red, pt.Since = groupStopped(pt.Roots, false)
	return pt
}

func derive(n *Node, waiting bool, blockedAt map[ID]time.Time) {
	current := CurrentStep(n)
	for _, c := range n.Children {
		derive(c, waiting || n.Sequential && c.Status.Active() && c != current, blockedAt)
	}
	switch {
	case n.Status == StatusDone:
		n.State = StateDone
	case n.Status == StatusCancelled:
		n.State = StateCancelled
	case waiting:
		n.State = StateWaiting
	case n.Status == StatusBlocked:
		n.State, n.Since = StateBlocked, blockedAt[n.ID]
	default:
		if red, since := groupStopped(n.Children, n.Sequential); red {
			n.State, n.Since = StateRed, since
		}
	}
}

// groupStopped applies the red rule to a set of siblings: a sequence stops
// when its current step stops, an unordered group when every active child stops.
func groupStopped(children []*Node, sequential bool) (bool, time.Time) {
	var since time.Time
	active := 0
	for _, c := range children {
		if !c.Status.Active() {
			continue
		}
		active++
		if !c.State.Stopped() {
			return false, time.Time{}
		}
		if c.Since.After(since) {
			since = c.Since
		}
		if sequential {
			break
		}
	}
	return active > 0, since
}

// CurrentStep is a sequence group's first active child, or nil.
func CurrentStep(n *Node) *Node {
	if !n.Sequential {
		return nil
	}
	for _, c := range n.Children {
		if c.Status.Active() {
			return c
		}
	}
	return nil
}

// Walk visits nodes depth first; fn returns false to skip a node's children.
func Walk(ns []*Node, fn func(n *Node, depth int) bool) {
	var visit func(ns []*Node, depth int)
	visit = func(ns []*Node, depth int) {
		for _, n := range ns {
			if fn(n, depth) {
				visit(n.Children, depth+1)
			}
		}
	}
	visit(ns, 0)
}

// ActiveChildren counts open and blocked children.
func (n *Node) ActiveChildren() []*Node {
	var out []*Node
	for _, c := range n.Children {
		if c.Status.Active() {
			out = append(out, c)
		}
	}
	return out
}
