// Command gen writes a synthetic data folder for the tk perf check: a tk.jsonl
// with projects, nested tasks and timer events, rebuilt into tk.db by restore.
package main

import (
	"flag"
	"fmt"
	"log"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Chase-Horton/tick/internal/store"
)

func main() {
	dir := flag.String("dir", "", "data folder to create")
	projects := flag.Int("projects", 50, "projects")
	tasks := flag.Int("tasks", 2000, "tasks across all projects")
	flag.Parse()
	if *dir == "" {
		log.Fatal("usage: gen -dir DIR [-projects N] [-tasks M]")
	}
	if err := os.MkdirAll(filepath.Join(*dir, "tasks"), 0o755); err != nil {
		log.Fatal(err)
	}
	r := rand.New(rand.NewPCG(1, 1))
	created := time.Date(2026, 11, 1, 9, 0, 0, 0, time.Local).Format(time.RFC3339)
	var sb strings.Builder
	for p := range *projects {
		fmt.Fprintf(&sb, `{"table":"projects","id":"p%03d","name":"project-%02d","position":%d}`+"\n", p, p, p)
	}
	// Each task id is t plus its index, so file order is creation order.
	var ids []string
	perProject := map[int]int{}
	parentOf := map[int]int{}
	for i := range *tasks {
		p := i % *projects
		id := fmt.Sprintf("t%03d", i)
		if i >= 1000 {
			id = fmt.Sprintf("u%03d", i-1000)
		}
		ids = append(ids, id)
		line := fmt.Sprintf(`{"table":"tasks","id":"%s","project":"p%03d"`, id, p)
		parent := -1
		if prev := i - *projects; prev >= 0 && r.IntN(3) == 0 && parentOf[prev] < 0 {
			parent = prev // one level of subtasks under a top-level task of the same project
		}
		parentOf[i] = parent
		key := p*100000 + parent
		if parent >= 0 {
			line += fmt.Sprintf(`,"parent":"%s"`, ids[parent])
		}
		line += fmt.Sprintf(`,"position":%d,"sequential":%d,"title":"Task number %d in project %d"`, perProject[key], r.IntN(4)/3, i, p)
		perProject[key]++
		line += `,"status":"` + []string{"open", "open", "open", "done", "cancelled", "blocked"}[r.IntN(6)] + `"`
		if r.IntN(3) == 0 {
			line += `,"priority":"` + []string{"h", "m", "l"}[r.IntN(3)] + `"`
		}
		if r.IntN(4) == 0 {
			line += fmt.Sprintf(`,"due":"2026-12-%02d"`, 1+r.IntN(28))
		}
		tags := ""
		if r.IntN(3) == 0 {
			tags = fmt.Sprint("tag", r.IntN(10))
		}
		sb.WriteString(line + `,"tags":"` + tags + `","created":"` + created + "\"}\n")
		if err := os.WriteFile(filepath.Join(*dir, "tasks", id+".md"), fmt.Appendf(nil, "# Task number %d in project %d\n", i, p), 0o644); err != nil {
			log.Fatal(err)
		}
	}
	at := time.Date(2026, 12, 1, 9, 0, 0, 0, time.Local)
	seq := 0
	event := func(task, kind string) {
		seq++
		fmt.Fprintf(&sb, `{"table":"events","seq":%d,"task":"%s","at":"%s","kind":"%s","detail":""}`+"\n", seq, task, at.Format(time.RFC3339), kind)
	}
	for _, id := range ids {
		event(id, "created")
	}
	for range 400 {
		id := ids[r.IntN(len(ids))]
		event(id, "start")
		at = at.Add(time.Duration(5+r.IntN(90)) * time.Minute)
		event(id, "stop")
		at = at.Add(time.Duration(r.IntN(30)) * time.Minute)
	}
	if err := os.WriteFile(filepath.Join(*dir, "tk.jsonl"), []byte(sb.String()), 0o644); err != nil {
		log.Fatal(err)
	}
	if err := store.Restore(*dir); err != nil {
		log.Fatal(err)
	}
}
