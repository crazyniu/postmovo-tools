package schedule

import (
	"strings"
	"testing"
	"time"
)

func TestTimesAreReadOnTheClockOfTheZone(t *testing.T) {
	for _, test := range []struct{ name, zone, now, text, want string }{
		// Forms. The second of January 2030 is a Wednesday.
		{"offset without colon", "UTC", "2030-01-02T12:30:20Z", "2030-02-01T14:00:00+0800", "2030-02-01T06:00:00Z"},
		{"timestamp without seconds", "Asia/Taipei", "2030-01-02T12:30:20Z", " 2030-02-01T14:00Z ", "2030-02-01T14:00:00Z"},
		{"the day comes before the month", "UTC", "2030-01-02T12:30:20Z", "01/02/2030", "2030-02-01T00:00:00Z"},
		{"date with half a day", "Europe/Madrid", "2030-01-02T12:30:20Z", "2030-02-01 9:30 pm", "2030-02-01T20:30:00Z"},
		{"date with seconds", "Europe/Madrid", "2030-01-02T12:30:20Z", "2030-02-01 21:30:15", "2030-02-01T20:30:15Z"},
		{"now is the next minute", "UTC", "2030-01-02T12:30:20Z", "now", "2030-01-02T12:31:00Z"},
		{"next weekday is never today", "Europe/Madrid", "2030-01-02T07:00:00Z", "next Wednesday 9am", "2030-01-09T08:00:00Z"},
		{"next weekday tomorrow", "Europe/Madrid", "2030-01-02T07:00:00Z", "next thu 21:15", "2030-01-03T20:15:00Z"},
		{"words", "Europe/Madrid", "2030-01-02T07:00:00Z", "tomorrow 2pm", "2030-01-03T13:00:00Z"},
		// It is the third in Taipei already.
		{"tomorrow is a day of the zone", "Asia/Taipei", "2030-01-02T20:00:00Z", "tomorrow 2pm", "2030-01-04T06:00:00Z"},
		{"a zone in the words wins", "Europe/Madrid", "2030-01-02T07:00:00Z", "2030-02-01 2pm UTC", "2030-02-01T14:00:00Z"},

		// Europe changes its clocks on the 31st of March and the 27th of October 2030.
		{"hours are time that passes", "Europe/Madrid", "2030-03-31T00:30:00Z", "in 3 hours", "2030-03-31T03:30:00Z"},
		{"words cross a change by the clock", "Europe/Madrid", "2030-03-30T13:00:00Z", "tomorrow 2pm", "2030-03-31T12:00:00Z"},
		{"a time that comes twice is the first", "Europe/Madrid", "2030-10-01T00:00:00Z", "2030-10-27 02:30", "2030-10-27T00:30:00Z"},
		// Lord Howe moves by half an hour.
		{"half an hour comes twice", "Australia/Lord_Howe", "2030-04-01T00:00:00Z", "2030-04-07 01:45", "2030-04-06T14:45:00Z"},
		// Chile goes from 24:00 to 1:00, Cuba from 1:00 back to 0:00.
		{"a day without midnight", "America/Santiago", "2030-09-01T00:00:00Z", "2030-09-08", "2030-09-08T04:00:00Z"},
		{"a day with two midnights", "America/Havana", "2030-11-01T00:00:00Z", "2030-11-03", "2030-11-03T04:00:00Z"},
		// Samoa had no 30th of December 2011.
		{"the day after a skipped one", "Pacific/Apia", "2011-12-20T00:00:00Z", "2011-12-31", "2011-12-30T10:00:00Z"},
	} {
		t.Run(test.name, func(t *testing.T) {
			at, _, err := parseAt(t, test.now, test.zone, test.text)
			if err != nil {
				t.Fatal(err)
			}
			if got := at.UTC().Format(time.RFC3339); got != test.want {
				t.Errorf("%q = %s, want %s", test.text, got, test.want)
			}
		})
	}
}

func TestTimesThatCannotBeMeantAreRefused(t *testing.T) {
	for _, test := range []struct{ name, zone, now, text, reason string }{
		{"no time of day", "UTC", "2030-01-02T12:00:00Z", "tomorrow", "needs a time"},
		{"past", "UTC", "2030-01-02T12:00:00Z", "2030-01-01 10:00", "Tue, 1 Jan 2030 10:00 UTC is in the past"},
		{"month before day", "UTC", "2030-01-02T12:00:00Z", "02/28/2030", "no day of the calendar"},
		{"nonsense", "UTC", "2030-01-02T12:00:00Z", "soonish", "cannot be read"},
		{"no such hour", "UTC", "2030-01-02T12:00:00Z", "2030-02-01 25:00", "cannot be read"},
		{"skipped hour", "Europe/Madrid", "2030-01-02T12:00:00Z", "2030-03-31 02:30", "such as 2030-03-31 03:30"},
		{"skipped half hour", "Australia/Lord_Howe", "2030-01-02T12:00:00Z", "2030-10-06 02:15", "such as 2030-10-06 02:45"},
		{"skipped day", "Pacific/Apia", "2011-12-20T00:00:00Z", "2011-12-30", "does not exist"},
		{"time on a skipped day", "Pacific/Apia", "2011-12-20T00:00:00Z", "2011-12-30 09:00", "does not exist"},
	} {
		t.Run(test.name, func(t *testing.T) {
			at, _, err := parseAt(t, test.now, test.zone, test.text)
			if err == nil || !strings.Contains(err.Error(), test.reason) {
				t.Errorf("%q = %v, %v; want an error with %q", test.text, at, err, test.reason)
			}
		})
	}
}

// Only a time in words is shown to the person before it is used.
func TestTheSourceTellsWordsFromDigits(t *testing.T) {
	for text, want := range map[string]Source{
		"2030-02-01": Absolute, "2030-02-01T10:00Z": Absolute, "2030-02-01 10:00": Absolute, "now": Alias, "draft": Alias, "next monday 9am": Natural, "tomorrow 2pm": Natural,
	} {
		if _, source, err := parseAt(t, "2030-01-02T12:00:00Z", "UTC", text); err != nil || source != want {
			t.Errorf("%q: source = %s, %v; want %s", text, source, err, want)
		}
	}
}

func parseAt(t *testing.T, now, zone, text string) (*time.Time, Source, error) {
	t.Helper()
	moment, err := time.Parse(time.RFC3339, now)
	if err != nil {
		t.Fatal(err)
	}
	place := Location(zone)
	if place == nil {
		t.Fatalf("no zone %s", zone)
	}
	return Parse(text, Options{Now: moment, Zone: place})
}
