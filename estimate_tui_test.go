package main

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
)

func TestEstimateHistoryCompletionUpdatesSelectedScope(t *testing.T) {
	now := time.Now()
	day := now.Format(dateLayout)
	estimate := 14.0
	earlierEnd := now.AddDate(0, 0, -2)
	laterEnd := now.AddDate(0, 0, -1)
	repo := repository{path: filepath.Join(t.TempDir(), "tasks.json")}
	s := &state{
		Schema: 1,
		Tasks: []*task{
			{ID: "earlier", Day: earlierEnd.Format(dateLayout), Title: "Old Scrum Name", State: "done", RoutineID: "scrum",
				Sessions: []session{{Start: earlierEnd.Add(-10 * time.Minute), End: &earlierEnd}}},
			{ID: "later", Day: laterEnd.Format(dateLayout), Title: "Daily Scrum", State: "done", RoutineID: "scrum",
				Sessions: []session{{Start: laterEnd.Add(-16 * time.Minute), End: &laterEnd}}},
			{ID: "today", Day: day, Title: "Daily Scrum", State: "pending", RoutineID: "scrum", Minutes: &estimate},
		},
		Order: []string{"scrum"},
		Routines: map[string]routine{
			"scrum": {ID: "scrum", Title: "Daily Scrum", FirstDay: day, Repeat: "daily", Minutes: &estimate},
		},
	}
	if err := repo.save(s); err != nil {
		t.Fatal(err)
	}
	app := application{store: repo}
	m := terminal{now: now, day: day, height: 40, list: true, data: s, app: app}

	m = sectionPress(m, 'e')
	if !strings.Contains(m.render(100), "13m · Average of 2 completed logs") {
		t.Fatal("missing task estimate suggestion")
	}
	m = sectionPress(m, tea.KeyTab)
	if m.input != "estimate @ 13" {
		t.Fatalf("tab did not complete the task estimate: %q", m.input)
	}
	m = sectionPress(m, tea.KeyEnter)
	if got := m.data.Tasks[2].Minutes; got == nil || *got != 13 {
		t.Fatalf("task estimate was not saved: %v", got)
	}
	if got := m.data.Routines["scrum"].Minutes; got == nil || *got != 14 {
		t.Fatalf("task edit changed the routine estimate: %v", got)
	}

	m = sectionPress(m, 'v', 'e')
	if !strings.Contains(m.render(100), "13m · Average of 2 completed logs") {
		t.Fatal("missing routine estimate suggestion")
	}
	m = sectionPress(m, tea.KeyTab)
	if m.input != "routine-estimate scrum 13" {
		t.Fatalf("tab did not complete the routine estimate: %q", m.input)
	}
	m = sectionPress(m, tea.KeyBackspace, '5', tea.KeyEnter)
	if m.mode != modeRoutines {
		t.Fatalf("did not return to the routine list: %q", m.mode)
	}
	if got := m.data.Tasks[2].Minutes; got == nil || *got != 13 {
		t.Fatalf("routine edit changed the existing task estimate: %v", got)
	}

	tomorrow := now.AddDate(0, 0, 1).Format(dateLayout)
	next, err := app.execute(t.Context(), tomorrow, "status", nil, now)
	if err != nil {
		t.Fatal(err)
	}
	task := firstPending(next.rows(tomorrow))
	if task == nil || task.Minutes == nil || *task.Minutes != 15 {
		t.Fatalf("future occurrence did not inherit the edited estimate: %+v", task)
	}
}
