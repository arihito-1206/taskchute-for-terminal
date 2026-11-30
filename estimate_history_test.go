package main

import (
	"testing"
	"time"
)

func TestEstimateFromHistoryUsesLatestTenCompletedTasks(t *testing.T) {
	now := time.Date(2026, time.November, 30, 12, 0, 0, 0, time.UTC)
	s := &state{}
	for i := range 12 {
		end := now.AddDate(0, 0, i-12)
		minutes := 10
		if i < 2 {
			minutes = 100
		}
		s.Tasks = append(s.Tasks, &task{
			Title: "  Read a book", State: "done",
			Sessions: []session{{Start: end.Add(-time.Duration(minutes) * time.Minute), End: &end}},
		})
	}
	// The newest row includes two valid closed intervals worth 15 minutes
	// together. The other intervals must not alter its duration or recency.
	end := now.Add(-time.Minute)
	start := end.Add(-10 * time.Minute)
	future := now.Add(time.Hour)
	s.Tasks = append(s.Tasks,
		&task{Title: "READ A BOOK", State: "done", Sessions: []session{
			{Start: end.Add(-5 * time.Minute), End: &end},
			{Start: start.Add(-10 * time.Minute), End: &start},
			{Start: now.Add(-100 * time.Minute)},
			{Start: now, End: &start},
			{Start: start, End: &future},
			{End: &end},
		}},
		&task{Title: "Read a book", State: "done", Deleted: true, Sessions: []session{{Start: start, End: &end}}},
		&task{Title: "Read a book", State: "pending", Sessions: []session{{Start: start, End: &end}}},
		&task{Title: "Read a book", State: "done", Sessions: []session{{Start: start, End: &future}}},
	)
	if minutes, count := s.estimateFromHistory(" read a book ", "", now); minutes != 11 || count != 10 {
		t.Fatalf("history estimate = %d minutes from %d tasks, want 11 from 10", minutes, count)
	}
}

func TestEstimateFromHistoryMatchesRoutineIdentity(t *testing.T) {
	now := time.Date(2026, time.November, 30, 12, 0, 0, 0, time.UTC)
	s := &state{Tasks: []*task{
		{Title: "Old title", State: "done", RoutineID: "original", Sessions: []session{{Start: now.Add(-15 * time.Minute), End: &now}}},
		{Title: "New title", State: "done", RoutineID: "other", Sessions: []session{{Start: now.Add(-90 * time.Minute), End: &now}}},
	}}
	if minutes, count := s.estimateFromHistory("New title", "original", now); minutes != 15 || count != 1 {
		t.Fatalf("history estimate = %d minutes from %d tasks, want 15 from 1", minutes, count)
	}
	if minutes, count := s.estimateFromHistory("New title", "missing", now); minutes != 0 || count != 0 {
		t.Fatalf("missing routine matched another routine by name: %d minutes from %d tasks", minutes, count)
	}
}
