// Package schedule reads the times people write on the command line.
package schedule

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata" // Windows has no list of zones: a workspace's zone would be unknown there

	dateparser "github.com/markusmobius/go-dateparser"
)

// Source tells how a time was written.
type Source string

const (
	// Absolute is a date or a timestamp in digits.
	Absolute Source = "absolute"
	// Natural is a time in words, which can be understood in another way than meant.
	Natural Source = "natural"
	// Alias is a word with one fixed meaning: draft or now.
	Alias Source = "alias"
)

// Options say when and where the words are read.
type Options struct {
	Now  time.Time
	Zone *time.Location
}

const (
	numericDate = `(\d{4}-\d{1,2}-\d{1,2}|\d{1,2}[-/.]\d{1,2}[-/.]\d{4})`
	clock       = `(\d{1,2})(?::(\d{2})(?::(\d{2}))?)?\s*(am|pm|a\.m\.|p\.m\.)?`
)

var (
	timestamp     = regexp.MustCompile(`^(\d{4}-\d{2}-\d{2})[t ](\d{2}:\d{2})(:\d{2}(?:\.\d{1,9})?)?\s?(z|[+-]\d{2}:?\d{2})$`)
	dateFirst     = regexp.MustCompile(`^` + numericDate + `(?:(?:t|\s+at\s+|\s+)(.+))?$`)
	comingWeekday = regexp.MustCompile(`^next\s+([a-z]+)(?:(?:\s+at)?\s+(.+))?$`)
	clockOnly     = regexp.MustCompile(`^` + clock + `$`)
	isoDate       = regexp.MustCompile(`\d{4}-\d{1,2}-\d{1,2}`)
)

var weekdays = map[string]time.Weekday{
	"sunday": time.Sunday, "sun": time.Sunday, "monday": time.Monday, "mon": time.Monday,
	"tuesday": time.Tuesday, "tue": time.Tuesday, "tues": time.Tuesday, "wednesday": time.Wednesday, "wed": time.Wednesday,
	"thursday": time.Thursday, "thu": time.Thursday, "thur": time.Thursday, "thurs": time.Thursday,
	"friday": time.Friday, "fri": time.Friday, "saturday": time.Saturday, "sat": time.Saturday,
}

// Parse reads a time. It returns nil for a draft, which has none.
func Parse(text string, options Options) (*time.Time, Source, error) {
	text = strings.TrimSpace(text)
	now := options.Now.In(options.Zone)
	words := strings.ToLower(text)
	switch words {
	case "", "draft":
		return nil, Alias, nil
	case "now":
		next := now.Truncate(time.Minute).Add(time.Minute)
		return &next, Alias, nil
	case "today", "tomorrow":
		return nil, Natural, fmt.Errorf("%q needs a time as well, for example %q", text, text+" 2pm")
	}
	at, source, err := read(words, text, now)
	if err != nil {
		return nil, source, err
	}
	if at.Before(now) {
		return nil, source, fmt.Errorf("%s is in the past", at.Format("Mon, 2 Jan 2006 15:04 MST"))
	}
	return &at, source, nil
}

func read(words, text string, now time.Time) (time.Time, Source, error) {
	if match := timestamp.FindStringSubmatch(words); match != nil {
		at, err := readTimestamp(match)
		if err != nil {
			err = fmt.Errorf("%q is no time of the calendar", text)
		}
		return at, Absolute, err
	}
	// With more than a time behind it, such as a zone, the date goes to the library.
	if match := dateFirst.FindStringSubmatch(words); match != nil && (match[2] == "" || clockOnly.MatchString(match[2])) {
		at, err := readDate(match[1], match[2], text, now.Location())
		return at, Absolute, err
	}
	if match := comingWeekday.FindStringSubmatch(words); match != nil {
		if weekday, known := weekdays[match[1]]; known {
			ahead := (int(weekday)-int(now.Weekday())+6)%7 + 1 // 1 to 7: never today
			at, err := onDay(wall(now).AddDate(0, 0, ahead), match[2], text, now.Location())
			return at, Natural, err
		}
	}
	at, err := readWords(text, now)
	return at, Natural, err
}

func readTimestamp(match []string) (time.Time, error) {
	seconds, zone := match[3], strings.ToUpper(match[4])
	if seconds == "" {
		seconds = ":00"
	}
	if zone != "Z" && !strings.Contains(zone, ":") {
		zone = zone[:3] + ":" + zone[3:]
	}
	return time.Parse(time.RFC3339Nano, match[1]+"T"+match[2]+seconds+zone)
}

// readDate reads a date in digits, the day before the month unless the year
// comes first.
func readDate(date, clock, text string, zone *time.Location) (time.Time, error) {
	parts := strings.FieldsFunc(date, func(r rune) bool { return r < '0' || r > '9' })
	if len(parts[0]) == 4 {
		parts[0], parts[2] = parts[2], parts[0]
	}
	day, _ := strconv.Atoi(parts[0])
	month, _ := strconv.Atoi(parts[1])
	year, _ := strconv.Atoi(parts[2])
	date0 := time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.UTC)
	if date0.Day() != day || int(date0.Month()) != month {
		return time.Time{}, fmt.Errorf("%q is no day of the calendar; write the year first, or the day before the month", text)
	}
	return onDay(date0, clock, text, zone)
}

// onDay is a time of day on the date of a wall clock, or its first moment.
func onDay(day time.Time, clock, text string, zone *time.Location) (time.Time, error) {
	if clock == "" {
		return StartOfDay(day, zone)
	}
	match := clockOnly.FindStringSubmatch(clock)
	if match == nil || match[2] == "" && match[4] == "" {
		return time.Time{}, cannotRead(text)
	}
	hour, _ := strconv.Atoi(match[1])
	minute, _ := strconv.Atoi("0" + match[2])
	second, _ := strconv.Atoi("0" + match[3])
	if half := match[4]; half != "" {
		if hour < 1 || hour > 12 {
			return time.Time{}, cannotRead(text)
		}
		hour %= 12
		if half[0] == 'p' {
			hour += 12
		}
	}
	if hour > 23 || minute > 59 || second > 59 {
		return time.Time{}, cannotRead(text)
	}
	year, month, date := day.Date()
	return inZone(time.Date(year, month, date, hour, minute, second, 0, time.UTC), zone)
}

func cannotRead(text string) error {
	return fmt.Errorf("the time %q cannot be read; write it like 2027-01-09 15:04, \"tomorrow 2pm\" or 2027-01-09T15:04:00Z", text)
}

// readWords gives everything else to the date library. It reckons on a wall
// clock without a zone, because it knows nothing of clock changes.
func readWords(text string, now time.Time) (time.Time, error) {
	wallNow := wall(now).In(wallZone)
	order := dateparser.DMY
	if isoDate.MatchString(text) { // with DMY the library takes the month of such a date for the day
		order = dateparser.YMD
	}
	ask := func(now time.Time, zone *time.Location) (time.Time, string, error) {
		found, err := dateparser.Parse(&dateparser.Configuration{
			CurrentTime: now, DefaultTimezone: zone, PreferredDateSource: dateparser.Future, DateOrder: order, ReturnTimeAsPeriod: true,
		}, text)
		return found.Time, fmt.Sprint(found.Period), err
	}
	found, period, err := ask(wallNow, wallZone)
	if err != nil {
		return time.Time{}, cannotRead(text)
	}
	if found.Location() != wallZone { // the words name a zone
		found, _, err = ask(now, now.Location())
		return found, err
	}
	// "in 3 hours" moves when the present moves, "tomorrow 2pm" does not. Hours
	// and less are time that passes; "in 2 days" is the same time of the clock.
	if later, _, err := ask(wallNow.Add(7*time.Minute), wallZone); err == nil && later.Sub(found) == 7*time.Minute {
		if period == "Hour" || period == "Minute" || period == "Second" {
			return now.Add(found.Sub(wallNow)), nil
		}
	}
	if hour, minute, second := found.Clock(); hour+minute+second == 0 && period == "Day" {
		return StartOfDay(found, now.Location())
	}
	return inZone(found, now.Location())
}

var wallZone = time.FixedZone("wall clock", 0)

// wall is what the clock on the wall shows, as if it were in UTC.
func wall(at time.Time) time.Time {
	_, offset := at.Zone()
	return at.UTC().Add(time.Duration(offset) * time.Second)
}

// inZone finds the moment when the clock of a zone shows this time, the first
// one when it shows it twice.
func inZone(shown time.Time, zone *time.Location) (time.Time, error) {
	shown = shown.UTC()
	before, after := offsetsAround(shown, zone)
	for _, offset := range []int{max(before, after), min(before, after)} { // the larger offset is earlier
		if at := shown.Add(-time.Duration(offset) * time.Second).In(zone); wall(at).Equal(shown) {
			return at, nil
		}
	}
	instead := shown.Add(-time.Duration(before) * time.Second).In(zone)
	return time.Time{}, fmt.Errorf("%s does not exist in %s: the clocks jump over it. Choose another time, such as %s, or add an offset like +02:00",
		shown.Format("2006-01-02 15:04"), zone, instead.Format("2006-01-02 15:04"))
}

// offsetsAround are the offsets of a zone a day before and after a time of its
// clock. No zone changes twice in between.
func offsetsAround(shown time.Time, zone *time.Location) (before, after int) {
	_, before = shown.Add(-26 * time.Hour).In(zone).Zone()
	_, after = shown.Add(26 * time.Hour).In(zone).Zone()
	return before, after
}

var errNoSuchDay = errors.New("this day does not exist there: the calendar jumps over it")

// StartOfDay is the first moment of a date in a zone. Where the clocks jump at
// midnight that is later than 0:00.
func StartOfDay(day time.Time, zone *time.Location) (time.Time, error) {
	year, month, date := day.Date()
	midnight := time.Date(year, month, date, 0, 0, 0, 0, time.UTC)
	if at, err := inZone(midnight, zone); err == nil {
		return at, nil
	}
	// The clocks jump from the day before to somewhere after midnight.
	early, late := midnight.Add(-26*time.Hour), midnight.Add(26*time.Hour)
	for late.Sub(early) > time.Second {
		middle := early.Add(late.Sub(early) / 2).Truncate(time.Second)
		if wall(middle.In(zone)).Before(midnight) {
			early = middle
		} else {
			late = middle
		}
	}
	first := late.In(zone)
	if first.Day() != date {
		return time.Time{}, fmt.Errorf("%s in %s: %w", midnight.Format(time.DateOnly), zone, errNoSuchDay)
	}
	return first, nil
}

// Location is a zone by its name, or nil for one nobody knows.
func Location(name string) *time.Location {
	if name = strings.TrimSpace(name); name == "" {
		return nil
	}
	zone, err := time.LoadLocation(name)
	if err != nil {
		return nil
	}
	return zone
}

// MustZone is a zone by its name, or the one of this computer.
func MustZone(name string) *time.Location {
	if zone := Location(name); zone != nil {
		return zone
	}
	return time.Local
}
