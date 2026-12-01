package main

import (
	"testing"
	"time"
)

func TestRoutineRecurrence(t *testing.T) {
	tests := []struct {
		pattern, first string
		matches, skips []string
	}{
		{"weekday", "2026-11-20", []string{"2026-11-20", "2026-11-23"}, []string{"2026-11-19", "2026-11-21"}},
		{"holiday", "2026-11-20", []string{"2026-11-21", "2026-11-22"}, []string{"2026-11-20", "2026-11-23"}},
		{"daily/2", "2026-12-31", []string{"2026-12-31", "2027-01-02"}, []string{"2026-12-30", "2027-01-01"}},
		{"daily/2", "2026-03-07", []string{"2026-03-09"}, []string{"2026-03-08", "2026-03-10"}},
		{"mon,wed/2", "2026-12-30", []string{"2026-12-30", "2027-01-11", "2027-01-13"}, []string{"2026-12-28", "2027-01-04", "2027-01-06"}},
		{"weekday/2", "2026-12-30", []string{"2026-12-31", "2027-01-11"}, []string{"2027-01-04", "2027-01-10"}},
		{"holiday/2", "2027-01-03", []string{"2027-01-03", "2027-01-16"}, []string{"2027-01-02", "2027-01-09"}},
		{"monthly:1", "2026-12-31", []string{"2027-01-01", "2027-02-01"}, []string{"2026-12-01", "2027-01-02"}},
		{"monthly:31", "2026-01-30", []string{"2026-01-31", "2026-03-31"}, []string{"2026-02-28", "2026-04-30"}},
		{"monthly:2:tue/2", "2026-12-01", []string{"2026-12-08", "2027-02-09"}, []string{"2026-12-01", "2027-01-12"}},
		{"monthly:5:tue", "2026-12-01", []string{"2026-12-29", "2027-03-30"}, []string{"2027-01-26", "2027-02-23"}},
	}
	for _, tt := range tests {
		t.Run(tt.pattern+"/"+tt.first, func(t *testing.T) {
			r := routine{FirstDay: tt.first}
			rule, err := parseRepeat(tt.pattern)
			if err != nil {
				t.Fatal(err)
			}
			r.setRepeat(rule)
			if label := r.repeatLabel(); label != tt.pattern {
				t.Fatalf("repeat label = %q, want %q", label, tt.pattern)
			}
			for _, date := range tt.matches {
				if !r.occursOn(routineDate(t, date)) {
					t.Errorf("did not match %s", date)
				}
			}
			for _, date := range tt.skips {
				if r.occursOn(routineDate(t, date)) {
					t.Errorf("unexpectedly matched %s", date)
				}
			}
		})
	}
}

func TestRoutineRecurrencePersistsLegacyDays(t *testing.T) {
	r := routine{Days: []string{"wed", "mon"}}
	if !r.occursOn(routineDate(t, "2026-11-23")) || r.occursOn(routineDate(t, "2026-11-24")) {
		t.Fatal("legacy days with no anchor must continue to repeat every week")
	}
	daily, err := parseRepeat("daily/2")
	if err != nil {
		t.Fatal(err)
	}
	r.setRepeat(daily)
	if r.Repeat != "daily/2" || len(r.Days) != 0 {
		t.Fatalf("extended rule left legacy weekdays: %+v", r)
	}
	weekday, err := parseRepeat("weekday")
	if err != nil {
		t.Fatal(err)
	}
	r.setRepeat(weekday)
	if r.Repeat != "" || len(r.Days) != 5 {
		t.Fatalf("alias failed to restore legacy weekdays: %+v", r)
	}
}

func TestRepeatDescriptions(t *testing.T) {
	for _, tc := range []struct{ pattern, want string }{
		{"daily", "Every day"},
		{"daily/2", "Every 2 days"},
		{"weekday", "Weekdays"},
		{"holiday", "Weekends"},
		{"weekly:1:tue", "Every Tuesday"},
		{"mon,wed/2", "Every 2 weeks on Monday and Wednesday"},
		{"mon,wed,fri", "Every Monday, Wednesday, and Friday"},
		{"weekday/3", "Every 3 weeks on weekdays"},
		{"monthly:1", "1st of each month"},
		{"monthly:11", "11th of each month"},
		{"monthly:31/2", "Every 2 months on the 31st"},
		{"monthly:2:tue", "2nd Tuesday of each month"},
		{"monthly:3:fri/2", "Every 2 months on the 3rd Friday"},
	} {
		t.Run(tc.pattern, func(t *testing.T) {
			rule, err := parseRepeat(tc.pattern)
			if err != nil {
				t.Fatal(err)
			}
			if got := rule.description(); got != tc.want {
				t.Fatalf("description = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestRoutineSettingsPreserveOrOverrideExistingDefaults(t *testing.T) {
	minutes := 15.0
	r := routine{FirstDay: "2026-11-30", Minutes: &minutes}
	settings, err := parseRoutineSettings([]string{"daily/2"})
	if err != nil {
		t.Fatal(err)
	}
	settings.applyTo(&r, "2026-12-01")
	if r.FirstDay != "2026-11-30" || r.Minutes != &minutes || r.Repeat != "daily/2" {
		t.Fatalf("omitted settings did not preserve defaults: %+v", r)
	}
	settings, err = parseRoutineSettings([]string{"weekday", "-", "from", "2026-12-15"})
	if err != nil {
		t.Fatal(err)
	}
	settings.applyTo(&r, "2026-12-01")
	if r.FirstDay != "2026-12-15" || r.Minutes != nil || r.repeatLabel() != "weekday" {
		t.Fatalf("explicit settings did not override defaults: %+v", r)
	}
}

func TestRoutineRecurrenceRejectsInvalidPatterns(t *testing.T) {
	for _, value := range []string{"", "tues", "mon,", "daily/0", "daily/-1", "daily/+2", "daily//2", "mon/", "monthly:0", "monthly:32", "monthly:6:tue", "monthly:1:day", "monthly:2:tue:extra"} {
		if _, err := parseRepeat(value); err == nil {
			t.Errorf("accepted invalid repeat %q", value)
		}
	}
}

func TestEditingLegacyRoutineEstablishesMissingRecurrenceAnchor(t *testing.T) {
	const day = "2026-11-20"
	now := routineDate(t, day)
	selected := &task{ID: "existing", Day: day, RoutineID: "r1", State: "pending", SectionID: "morning"}
	s := &state{Tasks: []*task{selected}, Order: []string{"r1"}, Routines: map[string]routine{
		"r1": {ID: "r1", Days: []string{"fri"}, Project: "PJ1", SectionID: "evening"},
	}}
	if err := s.apply(day, "routine", []string{selected.ID, "daily/2"}, now, nil); err != nil {
		t.Fatal(err)
	}
	if s.Routines["r1"].FirstDay != day || s.Routines["r1"].repeatLabel() != "daily/2" {
		t.Fatalf("routine has the wrong recurrence: %+v", s.Routines["r1"])
	}
	s.fill(day)
	s.fill("2026-11-21")
	s.fill("2026-11-22")
	if len(s.Tasks) != 2 || selected.SectionID != "morning" {
		t.Fatal("recurrence edit replaced an existing task or filled a skipped day")
	}
	generated := s.Tasks[1]
	if generated.Day != "2026-11-22" || generated.SectionID != "evening" || generated.Project != "PJ1" {
		t.Fatalf("generated task did not inherit routine defaults: %+v", generated)
	}
}

func routineDate(t *testing.T, value string) time.Time {
	t.Helper()
	d, err := time.Parse(dateLayout, value)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestFillPreservesDeletedOccurrence(t *testing.T) {
	const day = "2026-11-20"
	s := &state{
		Routines: map[string]routine{"repeat": {Days: []string{"fri"}}},
		Order:    []string{"repeat"},
		Tasks:    []*task{{Day: day, RoutineID: "repeat", Deleted: true}},
	}
	s.fill(day)
	s.fill("2026-11-27")
	s.fill("2026-11-27")
	if len(s.Tasks) != 2 || !s.Tasks[0].Deleted || s.Tasks[1].Day != "2026-11-27" {
		t.Fatalf("unexpected routine occurrences: %+v", s.Tasks)
	}
}

func TestRoutineStartDateControlsGenerationWithoutRemovingSavedTasks(t *testing.T) {
	const sourceDay = "2026-12-01"
	now := routineDate(t, sourceDay).Add(time.Hour)
	source := &task{ID: "source", Title: "Read", State: "done", Day: sourceDay,
		Sessions: []session{{Start: now.Add(-time.Minute), End: &now}}}
	s := state{Tasks: []*task{source}, Routines: map[string]routine{}}
	run := func(args ...string) error {
		return s.apply(sourceDay, "routine", append([]string{source.ID}, args...), now, nil)
	}
	if err := run("daily", "from", "2026-12-15"); err != nil {
		t.Fatal(err)
	}
	s.fill("2026-12-14")
	s.fill("2026-12-15")
	s.fill("2026-12-16")
	if len(s.Tasks) != 3 || len(s.rows("2026-12-14")) != 0 ||
		len(s.rows("2026-12-15")) != 1 || len(s.rows("2026-12-16")) != 1 {
		t.Fatalf("daily occurrence did not start on December 15: %+v", s.Tasks)
	}
	if err := run("daily/2", "25", "from", "2026-12-18"); err != nil {
		t.Fatal(err)
	}
	for _, date := range []string{"2026-02-29", "12-18", "2026-12-8"} {
		if err := run("daily", "from", date); err == nil {
			t.Fatalf("accepted invalid date %q", date)
		}
	}
	r := s.Routines[source.RoutineID]
	if r.FirstDay != "2026-12-18" || r.Repeat != "daily/2" || r.Minutes == nil || *r.Minutes != 25 {
		t.Fatalf("incorrect saved routine: %+v", r)
	}
	for _, date := range []string{"2026-12-17", "2026-12-18", "2026-12-19", "2026-12-20"} {
		s.fill(date)
	}
	if len(s.Tasks) != 5 || len(s.rows("2026-12-17")) != 0 || len(s.rows("2026-12-19")) != 0 ||
		len(s.rows("2026-12-18")) != 1 || len(s.rows("2026-12-20")) != 1 {
		t.Fatalf("the new date did not anchor alternate days: %+v", s.Tasks)
	}
	if source.State != "done" || len(source.Sessions) != 1 || len(s.rows("2026-12-15")) != 1 ||
		len(s.rows("2026-12-16")) != 1 {
		t.Fatal("changing the start date removed previously saved tasks or their logs")
	}
	if err := run("daily"); err != nil || s.Routines[source.RoutineID].FirstDay != "2026-12-18" {
		t.Fatalf("editing the repeat without from should preserve the start date: %v", err)
	}
}
