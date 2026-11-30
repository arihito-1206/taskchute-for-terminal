package main

import (
	"math"
	"slices"
	"strings"
	"time"
)

const estimateHistoryLimit = 10

func (s *state) estimateFromHistory(title, routineID string, now time.Time) (minutes, count int) {
	title = strings.TrimSpace(title)
	if routineID == "" && title == "" {
		return 0, 0
	}
	type sample struct {
		completedAt time.Time
		minutes     float64
	}
	var samples []sample
	for _, task := range s.Tasks {
		if task.Deleted || task.State != "done" {
			continue
		}
		if routineID != "" {
			if task.RoutineID != routineID {
				continue
			}
		} else if !strings.EqualFold(title, strings.TrimSpace(task.Title)) {
			continue
		}

		var history sample
		for _, interval := range task.Sessions {
			if interval.Start.IsZero() || interval.End == nil || interval.End.IsZero() ||
				interval.End.Before(interval.Start) || interval.End.After(now) {
				continue
			}
			history.minutes += interval.End.Sub(interval.Start).Minutes()
			if interval.End.After(history.completedAt) {
				history.completedAt = *interval.End
			}
		}
		if !history.completedAt.IsZero() {
			samples = append(samples, history)
		}
	}
	slices.SortStableFunc(samples, func(a, b sample) int {
		return b.completedAt.Compare(a.completedAt)
	})
	count = min(len(samples), estimateHistoryLimit)
	if count == 0 {
		return 0, 0
	}
	var total float64
	for _, sample := range samples[:count] {
		total += sample.minutes
	}
	return int(math.Round(total / float64(count))), count
}
