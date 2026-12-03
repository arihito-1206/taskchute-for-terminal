package main

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/charmbracelet/x/ansi"
)

type timelineEntry struct {
	session
	task  *task
	notes []note
}

func (m terminal) timelineEntries() []timelineEntry {
	var entries []timelineEntry
	location := m.now.Location()
	day, err := time.Parse(dateLayout, m.day)
	if err != nil {
		return nil
	}
	year, month, date := day.Date()
	onDay := func(interval session) bool {
		y, m, d := interval.Start.In(location).Date()
		return y == year && m == month && d == date
	}
	for _, task := range m.data.Tasks {
		if task.Deleted || !slices.ContainsFunc(task.Sessions, onDay) {
			continue
		}
		segments := make([]timelineEntry, len(task.Sessions))
		for i, interval := range task.Sessions {
			segments[i] = timelineEntry{session: interval, task: task}
		}
		slices.SortStableFunc(segments, func(a, b timelineEntry) int { return a.Start.Compare(b.Start) })
		for _, note := range task.Notes {
			index := 0
			for i := 1; i < len(segments); i++ {
				if note.At.Before(segments[i].Start) {
					break
				}
				index = i
			}
			segments[index].notes = append(segments[index].notes, note)
		}
		for _, entry := range segments {
			if onDay(entry.session) {
				entries = append(entries, entry)
			}
		}
	}
	slices.SortStableFunc(entries, func(a, b timelineEntry) int {
		if order := a.Start.Compare(b.Start); order != 0 {
			return order
		}
		// Show a point recorded at the start of a span inside that span.
		switch {
		case a.elapsed(m.now) == 0 && b.elapsed(m.now) > 0:
			return 1
		case b.elapsed(m.now) == 0 && a.elapsed(m.now) > 0:
			return -1
		default:
			return 0
		}
	})
	return entries
}

func (entry timelineEntry) elapsed(now time.Time) time.Duration {
	return entry.effectiveEnd(now).Sub(entry.Start)
}

type timelineGroup struct {
	entries []timelineEntry
	end     time.Time
}

func groupTimelineEntries(entries []timelineEntry, now time.Time) []timelineGroup {
	var groups []timelineGroup
	for i := 0; i < len(entries); {
		end := entries[i].effectiveEnd(now)
		j := i + 1
		for j < len(entries) && entries[j].Start.Before(end) {
			if nextEnd := entries[j].effectiveEnd(now); nextEnd.After(end) {
				end = nextEnd
			}
			j++
		}
		groups = append(groups, timelineGroup{entries[i:j], end})
		i = j
	}
	return groups
}

func (entry timelineEntry) effectiveEnd(now time.Time) time.Time {
	if entry.End != nil {
		now = *entry.End
	}
	if now.Before(entry.Start) {
		return entry.Start
	}
	return now
}

func (g timelineGroup) nestedEntries(now time.Time) (timelineEntry, []timelineEntry, bool) {
	// Only entries tied for the earliest start can contain the whole group.
	outer := -1
	for i, entry := range g.entries {
		if !entry.Start.Equal(g.entries[0].Start) {
			break
		}
		if entry.effectiveEnd(now).Equal(g.end) {
			if outer >= 0 {
				return timelineEntry{}, nil, false
			}
			outer = i
		}
	}
	if outer < 0 {
		return timelineEntry{}, nil, false
	}
	var children []timelineEntry
	for i, entry := range g.entries {
		if i == outer {
			continue
		}
		if len(children) > 0 && entry.Start.Before(children[len(children)-1].effectiveEnd(now)) {
			return timelineEntry{}, nil, false
		}
		children = append(children, entry)
	}
	return g.entries[outer], children, true
}

func (m terminal) timelineEntryRange(entry timelineEntry) string {
	location := m.now.Location()
	end := "now"
	if entry.End != nil {
		end = timeLabel(*entry.End, m.day, location)
	}
	return timeLabel(entry.Start, m.day, location) + "–" + end
}

func (m terminal) timelineEntryHeader(entry timelineEntry) string {
	return m.timelineEntryRange(entry) + "  " + duration(entry.elapsed(m.now))
}

func (m terminal) timelineContent(entry timelineEntry, width int) []string {
	content := []string{title(entry.task)}
	for _, note := range entry.notes {
		stamp := "[--:--]"
		if !note.At.IsZero() {
			stamp = "[" + timeLabel(note.At, m.day, m.now.Location()) + "]"
		}
		text := stamp + " " + terminalText(note.Text, true)
		content = append(content, strings.Split(ansi.Hardwrap(text, width, true), "\n")...)
	}
	return content
}

type timelineBox int

func (b timelineBox) top(text, left, right string) string {
	heading := " " + ansi.Truncate(text, int(b)-4, "…") + " "
	return left + heading + strings.Repeat("─", int(b)-2-ansi.StringWidth(heading)) + right
}

func (b timelineBox) row(text string) string {
	inner := int(b) - 4
	text = ansi.Truncate(text, inner, "…")
	return "│ " + text + strings.Repeat(" ", inner-ansi.StringWidth(text)) + " │"
}

func (b timelineBox) bottom() string {
	return "└" + strings.Repeat("─", int(b)-2) + "┘"
}

func (m terminal) timelineLines(width int) []string {
	width = max(1, width)
	entries := m.timelineEntries()
	if len(entries) == 0 {
		return []string{ansi.Truncate("No recorded sessions.", width, "")}
	}
	const unit = 10 * time.Minute
	const gutter = 8
	if width < 24 {
		return []string{ansi.Truncate("Widen terminal", width, "")}
	}
	width -= gutter
	lines := []string{ansi.Truncate(fmt.Sprintf("~%d min per row · extra rows for overlaps and comments", unit/time.Minute), width+gutter, ""), ""}
	box := timelineBox(width)
	inner := width - 4
	location := m.now.Location()
	indent := strings.Repeat(" ", gutter)
	bottom := indent + box.bottom()
	var lastHour time.Time
	appendBody := func(from, to time.Time, content []string, row func(string) string) {
		for cursor := from; cursor.Before(to); {
			cursor = cursor.Add(min(unit, to.Sub(cursor)))
			prefix := indent
			tick := lastHour.Add(time.Hour)
			if !tick.After(cursor) {
				prefix = tick.In(location).Format("15:04") + " ──"
				lastHour = tick
			}
			var text string
			if len(content) > 0 {
				text, content = content[0], content[1:]
			}
			lines = append(lines, prefix+row(text))
		}
		for _, text := range content {
			lines = append(lines, indent+row(text))
		}
	}
	groups := groupTimelineEntries(entries, m.now)
	for i, group := range groups {
		first := group.entries[0]
		start := first.Start.In(location)
		end := clampTimelineEnd(start, group.end)
		hour := start.Add(-time.Duration(start.Minute())*time.Minute - time.Duration(start.Second())*time.Second - time.Duration(start.Nanosecond()))
		left, right := "┌", "┐"
		if i > 0 {
			prev := groups[i-1]
			if (len(prev.entries) > 1 || prev.entries[0].End != nil) && start.Truncate(time.Minute).Equal(prev.end.Truncate(time.Minute)) {
				left, right = "├", "┤"
			} else {
				lines = append(lines, bottom)
				for cursor := prev.end; cursor.Before(start); cursor = cursor.Add(unit) {
					gapLine := ""
					tick := lastHour.Add(time.Hour)
					if !tick.After(cursor.Add(unit)) && !tick.After(start) {
						gapLine = tick.In(location).Format("15:04")
						lastHour = tick
					}
					lines = append(lines, gapLine)
				}
			}
		}
		if lastHour.IsZero() {
			lastHour = hour.Add(-time.Hour)
		}
		for tick := lastHour.Add(time.Hour); !tick.After(hour); tick = lastHour.Add(time.Hour) {
			lines = append(lines, tick.In(location).Format("15:04")+" "+strings.Repeat("─", width+gutter-6))
			lastHour = tick
		}
		if len(group.entries) == 1 {
			lines = append(lines, indent+box.top(strings.Replace(m.timelineEntryHeader(first), "–", " – ", 1), left, right))
			appendBody(start, end, m.timelineContent(first, inner), box.row)
			continue
		}

		const inset = "  "
		childBox := timelineBox(inner - len(inset))
		outer, children, nested := group.nestedEntries(m.now)
		if nested {
			for _, child := range children {
				if ansi.StringWidth(m.timelineEntryHeader(child)) > int(childBox)-4 {
					nested = false
					break
				}
			}
		}
		if nested {
			lines = append(lines, indent+box.top(m.timelineEntryHeader(outer), left, right))
			cursor := start
			content := m.timelineContent(outer, inner)
			for _, child := range children {
				childStart := clampTimelineEnd(start, child.Start)
				childEnd := clampTimelineEnd(start, child.effectiveEnd(m.now))
				appendBody(cursor, childStart, content, box.row)
				content = nil
				lines = append(lines, indent+box.row(inset+childBox.top(m.timelineEntryHeader(child), "┌", "┐")))
				appendBody(childStart, childEnd, m.timelineContent(child, int(childBox)-4), func(text string) string {
					return box.row(inset + childBox.row(text))
				})
				lines = append(lines, indent+box.row(inset+childBox.bottom()))
				cursor = childEnd
			}
			appendBody(cursor, end, nil, box.row)
			continue
		}

		header := fmt.Sprintf("%s–%s  Overlap", timeLabel(start, m.day, location), timeLabel(group.end, m.day, location))
		lines = append(lines, indent+box.top(header, left, right))
		var content []string
		for _, entry := range group.entries {
			details := m.timelineContent(entry, inner)
			header := m.timelineEntryHeader(entry)
			if summary := header + "  " + details[0]; ansi.StringWidth(summary) <= inner {
				content = append(content, summary)
				details = details[1:]
			} else if ansi.StringWidth(header) <= inner {
				content = append(content, header)
			} else {
				content = append(content, m.timelineEntryRange(entry), duration(entry.elapsed(m.now)))
			}
			content = append(content, details...)
		}
		appendBody(start, end, content, box.row)
	}
	return append(lines, bottom)
}

func clampTimelineEnd(start, end time.Time) time.Time {
	return start.Add(min(max(0, end.Sub(start)), 24*time.Hour))
}

func (m terminal) timelineView(width int) string {
	lines := m.timelineLines(width)
	rows := max(1, m.helpRows()-1)
	first := min(m.timelineOffset, max(0, len(lines)-rows))
	header := ansi.Truncate("TIMELINE  "+dateWithWeekday(m.day), width, "")
	footer := ansi.Truncate("j/k line  Ctrl+d/u half page  Alt+h/l day  Alt+t today  Esc close", width, "")
	body := strings.Join(lines[first:min(len(lines), first+rows)], "\n")
	return header + "\n\n" + body + "\n" + footer
}

func (m *terminal) timelineKey(key string) {
	switch key {
	case "esc", "t", "q":
		m.mode = ""
	case "j", "down", "ctrl+d", "pgdown":
		width := m.width
		if width == 0 {
			width = 80
		}
		rows := max(1, m.helpRows()-1)
		step := 1
		if key == "ctrl+d" || key == "pgdown" {
			step = max(1, rows/2)
		}
		m.timelineOffset = min(m.timelineOffset+step, max(0, len(m.timelineLines(width))-rows))
	case "k", "up":
		m.timelineOffset = max(0, m.timelineOffset-1)
	case "ctrl+u", "pgup":
		m.timelineOffset = max(0, m.timelineOffset-max(1, (m.helpRows()-1)/2))
	case "alt+t", "†":
		m.showDay(m.now.Format(dateLayout), false)
		m.timelineOffset = 0
	case "alt+h", "˙", "alt+l", "¬":
		step := 1
		if key == "alt+h" || key == "˙" {
			step = -1
		}
		m.changeDay(step)
		m.timelineOffset = 0
	}
}
