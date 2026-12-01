package main

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/charmbracelet/x/ansi"
)

type routineEstimateChange struct {
	id, title, before string
	after, count      int
}

func (s *state) routineEstimateChanges(now time.Time) []routineEstimateChange {
	var changes []routineEstimateChange
	for _, id := range s.Order {
		r, ok := s.Routines[id]
		if !ok {
			continue
		}
		average, count := s.estimateFromHistory(r.Title, id, now)
		if count == 0 || average > 1440 || (r.Minutes != nil && *r.Minutes == float64(average)) {
			continue
		}
		before := "-"
		if r.Minutes != nil {
			before = fmt.Sprintf("%gm", *r.Minutes)
		}
		changes = append(changes, routineEstimateChange{id, r.Title, before, average, count})
	}
	return changes
}

func (m *terminal) openEstimateReview() {
	m.mode, m.commandReturn, m.input, m.inputCursor = modeRoutines, "", "", 0
	m.estimateReview = m.data.routineEstimateChanges(m.now)
	m.estimateReviewOffset = 0
	if len(m.estimateReview) == 0 {
		m.notice = "No routine estimates to update."
		return
	}
	m.mode = modeEstimateReview
}

func (m *terminal) estimateReviewKey(key string) {
	switch key {
	case "j", "down":
		m.estimateReviewOffset = min(m.estimateReviewOffset+1, max(0, len(m.estimateReview)-m.helpRows()))
	case "k", "up":
		m.estimateReviewOffset = max(0, m.estimateReviewOffset-1)
	case "n", "esc":
		m.notice = "Routine estimate update canceled."
	case "y":
		changes := m.estimateReview
		now := time.Now()
		s, err := m.app.store.update(context.Background(), func(s *state) error {
			if !slices.Equal(changes, s.routineEstimateChanges(now)) {
				return errors.New("routine estimates or history changed; reopen the preview")
			}
			for _, change := range changes {
				r := s.Routines[change.id]
				value := float64(change.after)
				r.Minutes = &value
				s.Routines[change.id] = r
			}
			return nil
		})
		if err != nil {
			m.notice = err.Error()
		} else {
			s.fill(m.day)
			m.data = s
			m.notice = fmt.Sprintf("Updated %d routine estimates.", len(changes))
		}
	default:
		return
	}
	if key == "y" || key == "n" || key == "esc" {
		m.mode, m.estimateReview = modeRoutines, nil
	}
}

func (m terminal) renderEstimateReview(width int) string {
	start := min(m.estimateReviewOffset, max(0, len(m.estimateReview)-m.helpRows()))
	end := min(len(m.estimateReview), start+m.helpRows())
	lines := []string{fmt.Sprintf("ROUTINE ESTIMATES  %d–%d / %d", start+1, end, len(m.estimateReview))}
	for _, change := range m.estimateReview[start:end] {
		lines = append(lines, fmt.Sprintf("%s → %dm (%d logs)  %s", change.before, change.after, change.count, terminalText(change.title, false)))
	}
	lines = append(lines, "y apply · n cancel · j/k scroll")
	for i, line := range lines {
		lines[i] = ansi.Truncate(line, width, "…")
	}
	return strings.Join(lines, "\n")
}
