package main

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

var repeatWeek = []string{"mon", "tue", "wed", "thu", "fri", "sat", "sun"}

type repeatRule struct {
	interval     int
	daily        bool
	days         []string
	monthDay     int
	monthOrdinal int
	monthWeekday string
}

type routineSettings struct {
	repeat      repeatRule
	firstDay    string
	estimate    *float64
	setEstimate bool
}

func parseRoutineSettings(args []string) (routineSettings, error) {
	var settings routineSettings
	if len(args) >= 3 && args[len(args)-2] == "from" {
		settings.firstDay = args[len(args)-1]
		date, err := time.Parse(dateLayout, settings.firstDay)
		if err != nil || date.Format(dateLayout) != settings.firstDay {
			return routineSettings{}, errors.New("routine start date must use YYYY-MM-DD")
		}
		args = args[:len(args)-2]
	}
	if len(args) < 1 || len(args) > 2 {
		return routineSettings{}, errInvalidCommand
	}
	var err error
	settings.repeat, err = parseRepeat(args[0])
	if err != nil {
		return routineSettings{}, err
	}
	if len(args) == 2 {
		settings.setEstimate = true
		settings.estimate, err = minutes(args[1])
		if err != nil {
			return routineSettings{}, err
		}
	}
	return settings, nil
}

func (settings routineSettings) applyTo(r *routine, taskDay string) {
	r.setRepeat(settings.repeat)
	if settings.firstDay != "" {
		r.FirstDay = settings.firstDay
	} else if r.Repeat != "" {
		if _, err := time.Parse(dateLayout, r.FirstDay); err != nil {
			r.FirstDay = taskDay
		}
	}
	if settings.setEstimate {
		r.Minutes = settings.estimate
	}
}

func parseRepeat(value string) (repeatRule, error) {
	invalid := func() (repeatRule, error) {
		return repeatRule{}, fmt.Errorf("invalid repeat %q: use daily, weekday, holiday, mon,wed, weekly:1:tue, monthly:1 or monthly:2:tue with optional /N", value)
	}
	pattern, interval, hasInterval := strings.Cut(strings.ToLower(value), "/")
	if weekly, ok := strings.CutPrefix(pattern, "weekly:"); ok {
		count, weekday, found := strings.Cut(weekly, ":")
		n := repeatNumber(count)
		if hasInterval || !found || !slices.Contains(repeatWeek, weekday) || n < 1 {
			return invalid()
		}
		return repeatRule{interval: n, days: []string{weekday}}, nil
	}
	rule := repeatRule{interval: 1}
	if hasInterval {
		rule.interval = repeatNumber(interval)
		if rule.interval < 1 {
			return invalid()
		}
	}
	switch pattern {
	case "daily":
		rule.daily = true
		rule.days = repeatWeek
	case "weekday":
		rule.days = repeatWeek[:5]
	case "holiday":
		rule.days = repeatWeek[5:]
	default:
		if monthly, ok := strings.CutPrefix(pattern, "monthly:"); ok {
			number, weekday, ordinal := strings.Cut(monthly, ":")
			n := repeatNumber(number)
			if ordinal {
				if n < 1 || n > 5 || !slices.Contains(repeatWeek, weekday) {
					return invalid()
				}
				rule.monthOrdinal, rule.monthWeekday = n, weekday
			} else {
				if n < 1 || n > 31 {
					return invalid()
				}
				rule.monthDay = n
			}
		} else {
			days := strings.Split(pattern, ",")
			for _, day := range days {
				if !slices.Contains(repeatWeek, day) {
					return invalid()
				}
			}
			for _, day := range repeatWeek {
				if slices.Contains(days, day) {
					rule.days = append(rule.days, day)
				}
			}
		}
	}
	return rule, nil
}

func repeatNumber(value string) int {
	if strings.ContainsFunc(value, func(r rune) bool { return r < '0' || r > '9' }) {
		return 0
	}
	n, err := strconv.Atoi(value)
	if err != nil {
		return 0
	}
	return n
}

func daysLabel(days []string, allowDaily bool) string {
	if allowDaily && slices.Equal(days, repeatWeek) {
		return "daily"
	}
	if slices.Equal(days, repeatWeek[:5]) {
		return "weekday"
	}
	if slices.Equal(days, repeatWeek[5:]) {
		return "holiday"
	}
	return strings.Join(days, ",")
}

func (r repeatRule) label() string {
	var label string
	switch {
	case r.daily:
		label = "daily"
	case r.monthDay != 0:
		label = fmt.Sprintf("monthly:%d", r.monthDay)
	case r.monthOrdinal != 0:
		label = fmt.Sprintf("monthly:%d:%s", r.monthOrdinal, r.monthWeekday)
	default:
		label = daysLabel(r.days, r.interval == 1)
	}
	if r.interval > 1 {
		label += "/" + strconv.Itoa(r.interval)
	}
	return label
}

func (r repeatRule) description() string {
	switch {
	case r.daily:
		if r.interval == 1 {
			return "Every day"
		}
		return fmt.Sprintf("Every %d days", r.interval)
	case r.monthDay != 0:
		day := ordinal(r.monthDay)
		if r.interval == 1 {
			return day + " of each month"
		}
		return fmt.Sprintf("Every %d months on the %s", r.interval, day)
	case r.monthOrdinal != 0:
		weekday := ordinal(r.monthOrdinal) + " " + repeatWeekdayName(r.monthWeekday)
		if r.interval == 1 {
			return weekday + " of each month"
		}
		return fmt.Sprintf("Every %d months on the %s", r.interval, weekday)
	}

	var days string
	switch daysLabel(r.days, r.interval == 1) {
	case "daily":
		return "Every day"
	case "weekday":
		if r.interval == 1 {
			return "Weekdays"
		}
		days = "weekdays"
	case "holiday":
		if r.interval == 1 {
			return "Weekends"
		}
		days = "weekends"
	default:
		names := make([]string, 0, len(r.days))
		for _, day := range r.days {
			names = append(names, repeatWeekdayName(day))
		}
		switch len(names) {
		case 0:
			return ""
		case 1:
			days = names[0]
		case 2:
			days = strings.Join(names, " and ")
		default:
			days = strings.Join(names[:len(names)-1], ", ") + ", and " + names[len(names)-1]
		}
	}
	if r.interval == 1 {
		return "Every " + days
	}
	return fmt.Sprintf("Every %d weeks on %s", r.interval, days)
}

func repeatWeekdayName(day string) string {
	return time.Weekday((slices.Index(repeatWeek, day) + 1) % 7).String()
}

func ordinal(n int) string {
	suffix := "th"
	if n%100 < 11 || n%100 > 13 {
		switch n % 10 {
		case 1:
			suffix = "st"
		case 2:
			suffix = "nd"
		case 3:
			suffix = "rd"
		}
	}
	return strconv.Itoa(n) + suffix
}

func (r *routine) setRepeat(rule repeatRule) {
	r.Days, r.Repeat = nil, ""
	if len(rule.days) != 0 && rule.interval == 1 {
		r.Days = slices.Clone(rule.days)
	} else {
		r.Repeat = rule.label()
	}
}

func (r routine) repeatLabel() string {
	if r.Repeat != "" {
		return r.Repeat
	}
	return daysLabel(r.Days, true)
}

func (r routine) occursOn(day time.Time) bool {
	if day.Format(dateLayout) < r.FirstDay {
		return false
	}
	weekday := (int(day.Weekday()) + 6) % 7
	if r.Repeat == "" {
		return slices.Contains(r.Days, repeatWeek[weekday])
	}
	start, err := time.Parse(dateLayout, r.FirstDay)
	if err != nil {
		return false
	}
	rule, err := parseRepeat(r.Repeat)
	if err != nil {
		return false
	}
	if rule.monthDay != 0 || rule.monthOrdinal != 0 {
		months := (day.Year()-start.Year())*12 + int(day.Month()-start.Month())
		if months%rule.interval != 0 {
			return false
		}
		if rule.monthDay != 0 {
			return day.Day() == rule.monthDay
		}
		return repeatWeek[weekday] == rule.monthWeekday && 1+(day.Day()-1)/7 == rule.monthOrdinal
	}
	// Both inputs come from date-only parsing in UTC. Unix-day differences
	// remain exact over the full date range, independent of local clock changes.
	days := (day.Unix() - start.Unix()) / 86400
	if rule.daily {
		return days%int64(rule.interval) == 0
	}
	startWeekday := (int(start.Weekday()) + 6) % 7
	weeks := (days + int64(startWeekday)) / 7
	return weeks%int64(rule.interval) == 0 && slices.Contains(rule.days, repeatWeek[weekday])
}
