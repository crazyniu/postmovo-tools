// Package schedule parses CLI schedule input in the workspace or profile timezone.
package schedule

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/markusmobius/go-dateparser"
)

type Options struct {
	Now               time.Time      // when the user typed it (for "2pm")
	DefaultLocation   *time.Location // flag or profile timezone
	WorkspaceTimezone string         // IANA name; takes precedence over DefaultLocation if non-empty
	AllowPast         bool           // permit times in the past (for testing/back-dating)
}

type Result struct {
	Time   time.Time
	Source string // "absolute" | "natural" | "alias"
}

var rfc3339 = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}(:\d{2})?(Z|[+-]\d{2}:?\d{2})$`)

var elapsedDelay = regexp.MustCompile(`(?i)^in\s+\d+(?:[.,]\d+)?\s*(?:hours?|hrs?|h|minutes?|mins?|m|seconds?|secs?|s)\b`)

// StartOfDay returns the first instant of the requested calendar date in loc.
func StartOfDay(day time.Time, loc *time.Location) time.Time {
	year, month, date := day.Date()
	start := time.Date(year, month, date, 0, 0, 0, 0, loc)
	// When the clock skips midnight, Go can pick the previous evening.
	if start.Format(time.DateOnly) < day.Format(time.DateOnly) {
		_, start = start.ZoneBounds()
	}
	// A backward change can give the day two midnights. If the previous
	// second already belongs to this day, use the earlier offset.
	before := start.Add(-time.Second)
	if before.Day() == start.Day() {
		_, earlier := before.Zone()
		_, later := start.Zone()
		start = start.Add(time.Duration(later-earlier) * time.Second)
	}
	return start
}

// Parse resolves schedule input in the workspace or profile time zone.
func Parse(input string, opts Options) (Result, error) {
	input = strings.TrimSpace(input)
	if input == "" {
		return Result{}, errors.New("empty schedule string")
	}

	if strings.EqualFold(input, "draft") {
		return Result{Source: "alias"}, nil
	}

	now := opts.Now
	if now.IsZero() {
		now = time.Now()
	}
	if strings.EqualFold(input, "now") {
		return Result{Time: now.Truncate(time.Minute).Add(time.Minute), Source: "alias"}, nil
	}

	result := func(t time.Time, source string) (Result, error) {
		if !opts.AllowPast && !opts.Now.IsZero() && t.Before(opts.Now) {
			return Result{}, fmt.Errorf("scheduled time %s is in the past", t.Format(time.RFC3339))
		}
		return Result{Time: t, Source: source}, nil
	}

	if rfc3339.MatchString(input) {
		t, err := time.Parse(time.RFC3339, input)
		if err != nil {
			return Result{}, fmt.Errorf("invalid RFC3339 timestamp: %w", err)
		}
		return result(t, "absolute")
	}

	loc := pickLocation(opts)
	localResult := func(wall time.Time, source string) (Result, error) {
		year, month, day := wall.Date()
		h, m, s := wall.Clock()
		at := time.Date(year, month, day, h, m, s, wall.Nanosecond(), loc)
		if at.Day() != day || at.Hour() != h || at.Minute() != m || at.Second() != s {
			return Result{}, fmt.Errorf("%s does not exist in %s. Choose another time or give an explicit offset", wall.Format(time.DateTime), loc)
		}
		return result(at, source)
	}

	for _, layout := range []string{time.DateOnly, "02-01-2006", "02/01/2006"} {
		if day, err := time.Parse(layout, input); err == nil {
			start := StartOfDay(day, loc)
			if start.Day() != day.Day() {
				return Result{}, fmt.Errorf("%s does not exist in %s", input, loc)
			}
			return result(start, "absolute")
		}
	}
	for _, layout := range []string{"2006-01-02 15:04", time.DateTime, "02-01-2006 15:04", "02/01/2006 15:04"} {
		if wall, err := time.Parse(layout, input); err == nil {
			return localResult(wall, "absolute")
		}
	}

	// Resolve calendar words before applying any clock change. A fixed offset
	// keeps the current local date and lets the parser add days without skipping one.
	_, offset := now.In(loc).Zone()
	clock := time.FixedZone("workspace", offset)
	if wall, ok := parseNextWeekday(input, now, clock); ok {
		return localResult(wall, "natural")
	}

	cfg := &dateparser.Configuration{
		CurrentTime:         now.In(clock),
		DefaultTimezone:     clock,
		PreferredDateSource: dateparser.Future,
	}
	parsed, err := dateparser.Parse(cfg, input)
	if err != nil {
		return Result{}, fmt.Errorf("could not parse %q: %w", input, err)
	}
	if lower := strings.ToLower(input); lower == "tomorrow" || lower == "today" {
		return Result{}, fmt.Errorf("%q has no time; use something like --schedule \"%s 2pm\"", input, lower)
	}

	// The parser can copy the default zone. An explicit zone takes precedence.
	if parsed.Time.Location().String() != clock.String() {
		return result(parsed.Time, "natural")
	}
	if elapsedDelay.MatchString(input) {
		return result(parsed.Time.In(loc), "natural")
	}
	return localResult(parsed.Time, "natural")
}

func pickLocation(opts Options) *time.Location {
	if opts.WorkspaceTimezone != "" {
		if loc, err := time.LoadLocation(opts.WorkspaceTimezone); err == nil {
			return loc
		}
	}
	if opts.DefaultLocation != nil {
		return opts.DefaultLocation
	}
	return time.Local
}

var nextWeekday = regexp.MustCompile(`(?i)^next\s+(monday|tuesday|wednesday|thursday|friday|saturday|sunday)\s+(\d{1,2})(?::(\d{2}))?\s*(am|pm)?$`)

func parseNextWeekday(input string, now time.Time, loc *time.Location) (time.Time, bool) {
	m := nextWeekday.FindStringSubmatch(input)
	if m == nil {
		return time.Time{}, false
	}
	weekdays := map[string]time.Weekday{
		"sunday":    time.Sunday,
		"monday":    time.Monday,
		"tuesday":   time.Tuesday,
		"wednesday": time.Wednesday,
		"thursday":  time.Thursday,
		"friday":    time.Friday,
		"saturday":  time.Saturday,
	}
	hour, err := strconv.Atoi(m[2])
	if err != nil {
		return time.Time{}, false
	}
	minute := 0
	if m[3] != "" {
		minute, err = strconv.Atoi(m[3])
		if err != nil {
			return time.Time{}, false
		}
	}
	ampm := strings.ToLower(m[4])
	if ampm == "pm" && hour < 12 {
		hour += 12
	}
	if ampm == "am" && hour == 12 {
		hour = 0
	}
	if hour > 23 || minute > 59 {
		return time.Time{}, false
	}
	base := now.In(loc)
	want := weekdays[strings.ToLower(m[1])]
	days := (int(want) - int(base.Weekday()) + 7) % 7
	if days == 0 {
		days = 7
	}
	day := base.AddDate(0, 0, days)
	return time.Date(day.Year(), day.Month(), day.Day(), hour, minute, 0, 0, loc), true
}

// MustLoadLocation wraps time.LoadLocation with a sensible fallback.
func MustLoadLocation(name string) *time.Location {
	if name == "" {
		return time.Local
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		return time.Local
	}
	return loc
}
