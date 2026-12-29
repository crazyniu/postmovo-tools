package schedule

import (
	"testing"
	"time"
)

func TestParseNaturalLanguageSchedule(t *testing.T) {
	t.Parallel()
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 6, 15, 10, 30, 45, 0, loc)

	tests := []struct {
		name    string
		input   string
		want    time.Time
		source  string
		wantErr bool
	}{
		{
			name:   "tomorrow 2pm",
			input:  "tomorrow 2pm",
			want:   time.Date(2026, 6, 16, 14, 0, 0, 0, loc),
			source: "natural",
		},
		{
			name:   "in 3 hours",
			input:  "in 3 hours",
			want:   now.Add(3 * time.Hour),
			source: "natural",
		},
		{
			name:   "next monday 9am",
			input:  "next monday 9am",
			want:   time.Date(2026, 6, 22, 9, 0, 0, 0, loc),
			source: "natural",
		},
		{
			name:   "RFC3339 passthrough",
			input:  "2026-06-20T14:00:00-04:00",
			want:   time.Date(2026, 6, 20, 14, 0, 0, 0, loc),
			source: "absolute",
		},
		{
			name:   "now alias",
			input:  "now",
			want:   now.Truncate(time.Minute).Add(time.Minute),
			source: "alias",
		},
		{
			name:   "draft alias",
			input:  "draft",
			want:   time.Time{},
			source: "alias",
		},
		{
			name:    "past time rejected",
			input:   "2026-06-14T14:00:00-04:00",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Parse(tt.input, Options{Now: now, WorkspaceTimezone: "America/New_York"})
			if tt.wantErr {
				if err == nil {
					t.Fatal("expected error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got.Source != tt.source {
				t.Fatalf("source = %q, want %q", got.Source, tt.source)
			}
			if !got.Time.Equal(tt.want) {
				t.Fatalf("time = %s, want %s", got.Time, tt.want)
			}
		})
	}
}

// Calendar expressions follow the workspace clock. Durations measure elapsed time.
func TestScheduleAcrossClockChanges(t *testing.T) {
	const santiago = "America/Santiago"
	const newYork = "America/New_York"
	for _, tt := range []struct {
		zone, now, input, want string
	}{
		{santiago, "2026-09-05T04:30:00Z", "2026-09-06", "2026-09-06T01:00:00-03:00"},
		{santiago, "2026-09-05T04:30:00Z", "next Sunday 9am", "2026-09-06T09:00:00-03:00"},
		{santiago, "2026-09-05T04:30:00Z", "tomorrow 2pm", "2026-09-06T14:00:00-03:00"},
		{"Asia/Amman", "2021-10-27T12:00:00Z", "2021-10-29", "2021-10-29T00:00:00+03:00"},
		{"Australia/Lord_Howe", "2026-10-03T14:30:00Z", "in 2 hours", "2026-10-04T03:30:00+11:00"},
		{newYork, "2026-03-08T06:30:00Z", "in 90 minutes", "2026-03-08T04:00:00-04:00"},
		{newYork, "2026-03-08T06:30:00Z", "in 2 hours", "2026-03-08T04:30:00-04:00"},
		{newYork, "2026-11-01T04:30:00Z", "in 3 hours", "2026-11-01T02:30:00-05:00"},
		{newYork, "2026-03-07T15:00:00Z", "in 1 day", "2026-03-08T10:00:00-04:00"},
		{newYork, "2026-11-01T04:30:00Z", "2026-11-01T01:30:00-05:00", "2026-11-01T01:30:00-05:00"},
		{newYork, "2026-03-07T15:00:00Z", "tomorrow 3pm UTC", "2026-03-08T11:00:00-04:00"},
	} {
		t.Run(tt.input, func(t *testing.T) {
			now, err := time.Parse(time.RFC3339, tt.now)
			if err != nil {
				t.Fatal(err)
			}
			loc, err := time.LoadLocation(tt.zone)
			if err != nil {
				t.Fatal(err)
			}
			result, err := Parse(tt.input, Options{Now: now, WorkspaceTimezone: tt.zone})
			if err != nil {
				t.Fatal(err)
			}
			if got := result.Time.In(loc).Format(time.RFC3339); got != tt.want {
				t.Fatalf("%s: got %s, want %s", tt.zone, got, tt.want)
			}
		})
	}
}

func TestScheduleRejectsMissingLocalTime(t *testing.T) {
	opts := Options{Now: time.Date(2026, 3, 7, 16, 0, 0, 0, time.UTC), WorkspaceTimezone: "America/New_York"}
	for _, input := range []string{"2026-03-08 02:30", "next Sunday 2:30am", "tomorrow 2:30am"} {
		if got, err := Parse(input, opts); err == nil {
			t.Errorf("%q silently scheduled for %s", input, got.Time)
		}
	}
}

func TestScheduleRejectsSkippedDate(t *testing.T) {
	// Apia jumped straight from December 29 to December 31.
	_, err := Parse("2011-12-30", Options{WorkspaceTimezone: "Pacific/Apia"})
	if err == nil {
		t.Fatal("scheduled a date that never occurred in Apia")
	}
}
