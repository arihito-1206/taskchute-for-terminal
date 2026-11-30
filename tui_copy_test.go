package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
)

func TestYankCopiesTaskDetailsAcrossDays(t *testing.T) {
	now := time.Now()
	from, to := now.AddDate(0, 0, -1).Format(dateLayout), now.Format(dateLayout)
	repo := repository{path: filepath.Join(t.TempDir(), "tasks.json")}
	end := now.AddDate(0, 0, -1)
	minutes := 12.5
	s := &state{Schema: 1, Tasks: []*task{
		{ID: "source", Day: from, SectionID: "day", Title: "Study with a plan", State: "done",
			Category: "learning", WorkCode: "PJ 42", Minutes: &minutes, RoutineID: "routine",
			ScheduledStart: "0930", Sessions: []session{{Start: end.Add(-time.Minute), End: &end}},
			Notes: []note{{Text: "Private log", At: end}}},
		{ID: "second", Day: from, SectionID: "day", Title: "No estimate", State: "pending"},
		{ID: "anchor", Day: to, SectionID: "day", Title: "Destination", State: "pending"},
	}}
	if err := repo.save(s); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(repo.path)
	if err != nil {
		t.Fatal(err)
	}
	app := application{store: repo, sections: []section{
		{ID: "day", Name: "Day", Start: "00:00", End: "24:00"},
	}}
	m := terminal{app: app, data: s, now: now, day: from, list: true, pinned: true}
	m = sectionPress(m, '2', 'y', 'y', 'p')
	after, err := os.ReadFile(repo.path)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatalf("copy or rejected paste changed persistent state: %v", err)
	}
	if !strings.Contains(m.notice, "destination section has already ended") {
		t.Fatalf("past section should reject paste: %s", m.notice)
	}
	if !m.execute("rename", "source", "Edited after copy") || !m.execute("estimate", "source", "20") {
		t.Fatalf("editing the original: %s", m.notice)
	}
	next, _ := m.Update(tea.KeyPressMsg{Code: 'l', Mod: tea.ModAlt})
	m = sectionPress(next.(terminal), 'p', 'p')
	rows := m.visibleRows()
	if m.day != to || len(rows) != 5 || rows[0].ID != "anchor" {
		t.Fatalf("paste did not insert twice after destination: day=%s rows=%d, %s", m.day, len(rows), m.notice)
	}
	ids := map[string]bool{"source": true, "second": true, "anchor": true}
	for i, row := range rows[1:] {
		if ids[row.ID] || row.Day != to || row.SectionID != "day" || row.State != "pending" ||
			len(row.Sessions) != 0 || len(row.Notes) != 0 || row.RoutineID != "" || row.ScheduledStart != "" {
			t.Fatalf("pasted unwanted fields or reused ID: %+v", row)
		}
		ids[row.ID] = true
		if i%2 == 0 {
			if row.Title != "Study with a plan" || row.Category != "learning" || row.WorkCode != "PJ 42" ||
				row.Minutes == nil || *row.Minutes != minutes {
				t.Fatalf("copy lost original task details: %+v", row)
			}
		} else if row.Title != "No estimate" || row.Minutes != nil {
			t.Fatalf("copy lost source order or changed unset estimate: %+v", row)
		}
	}
	saved, err := repo.load(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	original, err := findTask(saved.rows(from), "source")
	if err != nil || original.Title != "Edited after copy" || original.State != "done" ||
		len(original.Sessions) != 1 || len(original.Notes) != 1 || original.RoutineID != "routine" {
		t.Fatalf("copy modified the original: %+v, %v", original, err)
	}
}

func TestYankAndCutClipboardPrecedence(t *testing.T) {
	now := time.Now()
	day := now.Format(dateLayout)
	repo := repository{path: filepath.Join(t.TempDir(), "tasks.json")}
	s := &state{
		Schema: 1,
		Tasks: []*task{
			{ID: "running", Day: day, State: "running", Sessions: []session{{Start: now}}},
			{ID: "source", Day: day, Title: "Copy me", State: "pending"},
			{ID: "older", Day: day, Title: "Previously cut", State: "pending", Deleted: true},
		},
		Deletions: []deletion{{Day: day, IDs: []string{"older"}, Cut: true}},
	}
	if err := repo.save(s); err != nil {
		t.Fatal(err)
	}
	m := terminal{app: application{store: repo}, data: s, now: now, day: day, list: true, selected: 1}
	m = sectionPress(m, 'y', 'y', 'g', 'd', 'd')
	if !strings.Contains(m.notice, "includes a running task") {
		t.Fatalf("expected rejection when cutting running task: %s", m.notice)
	}
	m = sectionPress(m, 'j', 'p')
	rows := m.visibleRows()
	if len(rows) != 3 || rows[2].ID == "older" || rows[2].Title != "Copy me" ||
		len(m.data.Deletions) != 1 || !m.data.Deletions[0].Cut {
		t.Fatalf("copy should take precedence and preserve the earlier cut: %+v", m.data.Deletions)
	}
	copyID := rows[2].ID
	m = sectionPress(m, 'd', 'd', 'p', 'p')
	rows = m.visibleRows()
	if len(rows) != 3 || rows[1].ID != copyID || rows[2].ID != "source" ||
		m.notice != "no tasks to paste" {
		t.Fatalf("new cut did not replace copy or was pasted more than once: %s", m.notice)
	}
	m = sectionPress(m, 'U')
	if _, err := findTask(m.visibleRows(), "older"); err != nil {
		t.Fatal("undo did not restore the earlier deletion", err)
	}
}
