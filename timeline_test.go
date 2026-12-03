package main

import (
	"strings"
	"testing"
	"time"
)

func TestTimelineKeepsNotesWithTheirExecutionInterval(t *testing.T) {
	start := time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC)
	pause := start.Add(15 * time.Minute)
	resume := start.Add(time.Hour)
	m := terminal{day: start.Format(dateLayout), now: resume.Add(time.Minute), data: &state{Tasks: []*task{
		{Title: "Read", Sessions: []session{{Start: start, End: &pause}, {Start: resume}}, Notes: []note{
			{At: start.Add(time.Minute), Text: "first note"},
			{At: resume, Text: "second note"},
		}},
		{Title: "Break", Sessions: []session{{Start: pause, End: &resume}}},
		{Title: "Pending"},
	}}}
	lines := strings.Join(m.timelineLines(80), "\n")
	first := strings.Index(lines, "[09:01] first note")
	gap := strings.Index(lines, "Break")
	last := strings.Index(lines, "[10:00] second note")
	if first < 0 || gap <= first || last <= gap || strings.Contains(lines, "Pending") {
		t.Fatalf("unexpected timeline:\n%s", lines)
	}
}

func TestTimelineSharesBordersAndScalesGaps(t *testing.T) {
	start := time.Date(2026, 11, 20, 9, 40, 0, 0, time.UTC)
	firstEnd := start.Add(5 * time.Minute)
	secondStart := firstEnd.Add(35 * time.Second)
	secondEnd := firstEnd.Add(10 * time.Minute)
	resume := secondEnd.Add(10 * time.Minute)
	m := terminal{day: start.Format(dateLayout), now: resume, data: &state{Tasks: []*task{
		{Sessions: []session{{Start: start, End: &firstEnd}, {Start: secondStart, End: &secondEnd}, {Start: resume}}},
	}}}
	lines := m.timelineLines(80)
	var borders []string
	var gap []string
	afterBottom := false
	for _, line := range lines {
		row := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(row, "┌"), strings.HasPrefix(row, "├"), strings.HasPrefix(row, "└"):
			borders = append(borders, string([]rune(row)[0]))
			afterBottom = strings.HasPrefix(row, "└")
		case afterBottom:
			gap = append(gap, row)
		}
	}
	if strings.Join(borders, "") != "┌├└┌└" || len(gap) != 1 || gap[0] != "10:00" {
		t.Fatalf("unexpected timeline:\n%s", strings.Join(lines, "\n"))
	}
}

func TestTimelineRendersContainedSessionsAsNestedBoxes(t *testing.T) {
	start := time.Date(2026, 12, 3, 8, 28, 0, 0, time.UTC)
	ankiStart := start.Add(18*time.Minute + 39*time.Second)
	ankiEnd := start.Add(33 * time.Minute)
	secondEnd := start.Add(40 * time.Minute)
	end := start.Add(49 * time.Minute)
	m := terminal{day: start.Format(dateLayout), now: end, data: &state{Tasks: []*task{
		{Title: "Commute", Sessions: []session{{Start: start, End: &end}}},
		{Title: "Anki", Sessions: []session{{Start: ankiStart, End: &ankiEnd}}, Notes: []note{
			{At: ankiStart.Add(time.Minute), Text: "Review vocabulary"},
		}},
		{Title: "Reading", Sessions: []session{{Start: ankiEnd, End: &secondEnd}}},
	}}}
	lines := strings.Join(m.timelineLines(80), "\n")
	for _, part := range []string{"08:28–09:17  00:49:00", "│   ┌ 08:46–09:01  00:14:21", "│   │ Anki", "09:00 ──│   │", "│   │ [08:47] Review vocabulary", "│   ┌ 09:01–09:08", "│   │ Reading"} {
		if !strings.Contains(lines, part) {
			t.Errorf("missing %q in:\n%s", part, lines)
		}
	}

	narrow := strings.Join(m.timelineLines(24), "\n")
	if strings.Contains(narrow, "│   ┌") || !strings.Contains(narrow, "08:46–09:01") || !strings.Contains(narrow, "Anki") {
		t.Fatalf("unexpected narrow timeline:\n%s", narrow)
	}
}

func TestTimelineUsesOneBoxForChainedOverlaps(t *testing.T) {
	start := time.Date(2026, 12, 3, 8, 0, 0, 0, time.UTC)
	firstEnd := start.Add(15 * time.Minute)
	secondEnd := start.Add(25 * time.Minute)
	end := start.Add(35 * time.Minute)
	m := terminal{day: start.Format(dateLayout), now: end, data: &state{Tasks: []*task{
		{Title: "First", Sessions: []session{{Start: start, End: &firstEnd}}},
		{Title: "Second", Sessions: []session{{Start: start.Add(10 * time.Minute), End: &secondEnd}}},
		{Title: "Third", Sessions: []session{{Start: start.Add(20 * time.Minute)}}},
	}}}
	lines := strings.Join(m.timelineLines(80), "\n")
	if strings.Count(lines, "┌") != 1 || !strings.Contains(lines, "08:00–08:35  Overlap") {
		t.Fatalf("expected one box covering the three sessions:\n%s", lines)
	}
	for _, part := range []string{"08:00–08:15  00:15:00  First", "08:10–08:25  00:15:00  Second", "08:20–now  00:15:00  Third"} {
		if !strings.Contains(lines, part) {
			t.Errorf("missing %q in:\n%s", part, lines)
		}
	}
}
