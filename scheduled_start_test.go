package main

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	tea "charm.land/bubbletea/v2"
)

func TestScheduledStartCommandSetsAndClearsOnSelectedTask(t *testing.T) {
	now := time.Now()
	day := now.AddDate(0, 0, 1).Format(dateLayout)
	repo := repository{path: filepath.Join(t.TempDir(), "tasks.json")}
	s := &state{Schema: 1, Tasks: []*task{
		{ID: "meeting", Day: day, State: "pending", Title: "Design review", WorkCode: "Design"},
	}}
	if err := repo.save(s); err != nil {
		t.Fatal(err)
	}
	m := terminal{now: now, day: day, pinned: true, list: true, data: s, app: application{store: repo}}
	for _, step := range []struct {
		input, want string
	}{
		{"at @ 1500", "15:00"},
		{"at @ 2400", "15:00"},
		{"at @ 0000", "00:00"},
		{"at @ -", ""},
	} {
		m = sectionPress(m, tea.KeyEsc, ':')
		m = typeText(m, step.input)
		m = sectionPress(m, tea.KeyEnter)
		saved, err := repo.load(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		if got := saved.Tasks[0]; got.ScheduledStart != step.want || len(got.Sessions) != 0 || got.Title != "Design review" {
			t.Fatalf("%s saved %+v, want scheduled start %q", step.input, got, step.want)
		}
		if step.want != "" {
			line := row(saved.Tasks[0], day, now, 8, "Design review", "🔖", "")
			if !strings.Contains(line, "@"+step.want) {
				t.Fatalf("scheduled time missing from narrow row: %s", line)
			}
		}
	}
}

func TestScheduledTaskStartsNowAndKeepsAppointmentOnOriginal(t *testing.T) {
	now := time.Date(2026, 11, 30, 15, 3, 0, 0, time.UTC)
	day := now.Format(dateLayout)
	previousEnd := now.Add(-13 * time.Minute)
	meeting := &task{ID: "meeting", Day: day, State: "pending", ScheduledStart: "15:00"}
	next := &task{ID: "next", Day: day, State: "pending"}
	s := &state{Tasks: []*task{
		{ID: "previous", Day: day, State: "done", Sessions: []session{{Start: previousEnd.Add(-time.Minute), End: &previousEnd}}},
		meeting, next,
	}}
	if err := s.apply(day, "start-contiguous", []string{meeting.ID}, now, nil); err != nil {
		t.Fatal(err)
	}
	if !meeting.Sessions[0].Start.Equal(now) {
		t.Fatalf("scheduled task started at %v instead of %v", meeting.Sessions[0].Start, now)
	}
	if err := s.apply(day, "start", []string{next.ID}, now.Add(time.Minute), nil); err != nil {
		t.Fatal(err)
	}
	remainder := firstPending(s.rows(day))
	if remainder == nil || remainder.ScheduledStart != "" || meeting.ScheduledStart != "15:00" {
		t.Fatal("appointment should stay on the interrupted original")
	}
	if err := s.apply(day, "start", []string{meeting.ID}, now.Add(2*time.Minute), nil); err != nil {
		t.Fatal(err)
	}
	if s.running().ScheduledStart != "" || meeting.ScheduledStart != "15:00" {
		t.Fatal("appointment should stay on the completed original")
	}
}

func TestScheduledStartForecastShowsOverrunWithoutChangingForecastOrder(t *testing.T) {
	now := time.Date(2026, 11, 30, 14, 40, 0, 0, time.UTC)
	day := now.Format(dateLayout)
	estimate := 30.0
	first := &task{ID: "first", Day: day, State: "pending", Title: "Prepare", Minutes: &estimate}
	meeting := &task{ID: "meeting", Day: day, State: "pending", Title: "Design review", ScheduledStart: "15:00", Minutes: &estimate}
	next := &task{ID: "next", Day: day, State: "pending", Title: "Next"}
	m := terminal{now: now, day: day, list: true, data: &state{Tasks: []*task{first, meeting, next}}}
	for _, want := range []string{"@15:00 Design review", "~15:10 +10m", "~15:40"} {
		if output := ansi.Strip(m.render(100)); !strings.Contains(output, want) {
			t.Fatalf("missing %q in output:\n%s", want, output)
		}
	}
	m.filter = "Design"
	onTimeEstimate := 20.0
	first.Minutes = &onTimeEstimate
	if output := ansi.Strip(m.render(100)); !strings.Contains(output, "~15:00") ||
		strings.Contains(output, "+0m") {
		t.Fatalf("start at appointment time should not show an overrun:\n%s", output)
	}
	first.Minutes = nil
	if output := ansi.Strip(m.render(100)); !strings.Contains(output, "@15:00 Design review") ||
		!strings.Contains(output, "~14:40?") || strings.Contains(output, "+10m") {
		t.Fatalf("fixed time should remain visible with a partial forecast:\n%s", output)
	}
	m.now = now.Add(30 * time.Minute)
	if output := ansi.Strip(m.render(100)); !strings.Contains(output, "~15:10? +10m") {
		t.Fatalf("partial forecast should still show the appointment overrun:\n%s", output)
	}
}
