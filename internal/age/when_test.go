package age

import (
	"strings"
	"testing"
	"time"
)

var clock = time.Date(2026, 11, 18, 15, 4, 5, 0, time.UTC)

func TestParseWhen(t *testing.T) {
	cases := map[string]time.Time{
		"400d":                      clock.Add(-400 * 24 * time.Hour),
		" 30d ":                     clock.Add(-30 * 24 * time.Hour),
		"12h":                       clock.Add(-12 * time.Hour),
		"2025-01-10":                time.Date(2025, 1, 10, 0, 0, 0, 0, time.UTC),
		"2025-01-10T08:30:00Z":      time.Date(2025, 1, 10, 8, 30, 0, 0, time.UTC),
		"2025-01-10T08:30:00-03:00": time.Date(2025, 1, 10, 11, 30, 0, 0, time.UTC),
		"2025-01-10T08:30:00.75Z":   time.Date(2025, 1, 10, 8, 30, 0, 0, time.UTC),
	}
	for in, want := range cases {
		got, err := ParseWhen(in, clock)
		if err != nil {
			t.Errorf("%q: %v", in, err)
			continue
		}
		if !got.Equal(want) || got.Location() != time.UTC {
			t.Errorf("%q = %v, want %v", in, got, want)
		}
	}
	for _, in := range []string{"", "0d", "-5d", "10x", "d", "1.5d", "36501d", "2025-13-01", "yesterday"} {
		if _, err := ParseWhen(in, clock); err == nil {
			t.Errorf("%q: want an error", in)
		}
	}
}

func TestParseWhenAbsoluteRange(t *testing.T) {
	for _, in := range []string{"1970-01-01", "1970-01-01T00:00:00Z"} {
		if got, err := ParseWhen(in, clock); err != nil || !got.Equal(epoch) {
			t.Errorf("%q = %v, %v; want %v", in, got, err, epoch)
		}
	}
	for _, in := range []string{"0001-01-01", "1969-12-31", "1969-12-31T23:59:59Z", "1970-01-01T00:00:00+01:00"} {
		if _, err := ParseWhen(in, clock); err == nil || !strings.Contains(err.Error(), "out of range") {
			t.Errorf("%q before 1970: err = %v", in, err)
		}
	}
	// Past the maxDays window but after 1970: only reachable with a clock after 2070.
	later := time.Date(2090, 1, 1, 0, 0, 0, 0, time.UTC)
	if _, err := ParseWhen("1975-01-01", later); err == nil || !strings.Contains(err.Error(), "out of range") {
		t.Errorf("1975-01-01 from 2090: err = %v", err)
	}
	if _, err := ParseWhen("2000-01-01", later); err != nil {
		t.Errorf("2000-01-01 from 2090: %v", err)
	}
	for _, in := range []string{"2200-01-01", "9999-12-31T00:00:00Z"} {
		if _, err := ParseWhen(in, clock); err == nil || !strings.Contains(err.Error(), "out of range") {
			t.Errorf("%q beyond %d days: err = %v", in, maxDays, err)
		}
	}
}

func TestParseWhenTruncatesToSeconds(t *testing.T) {
	got, err := ParseWhen("1h", clock.Add(700*time.Millisecond))
	if err != nil || got.Nanosecond() != 0 {
		t.Fatalf("got %v, %v", got, err)
	}
}

func TestValidateTimes(t *testing.T) {
	day := 24 * time.Hour
	cases := []struct {
		name             string
		created, changed time.Time
		children         bool
		err              string
	}{
		{"created only", clock.Add(-400 * day), time.Time{}, true, ""},
		{"created and changed", clock.Add(-400 * day), clock.Add(-30 * day), true, ""},
		{"created in the future", clock.Add(day), time.Time{}, false, "not in the past"},
		{"created now", clock, time.Time{}, false, "not in the past"},
		{"changed before created", clock.Add(-30 * day), clock.Add(-400 * day), false, "must be after created"},
		{"changed equals created", clock.Add(-30 * day), clock.Add(-30 * day), false, "must be after created"},
		{"changed in the future", clock.Add(-30 * day), clock.Add(time.Hour), false, "not in the past"},
		{"pods would be in the future", clock.Add(-day), clock.Add(-time.Minute), true, "in the future"},
		{"recent change without children", clock.Add(-day), clock.Add(-time.Minute), false, ""},
	}
	for _, c := range cases {
		err := ValidateTimes(c.created, c.changed, clock, c.children)
		switch {
		case c.err == "" && err != nil:
			t.Errorf("%s: %v", c.name, err)
		case c.err != "" && (err == nil || !strings.Contains(err.Error(), c.err)):
			t.Errorf("%s: err = %v, want %q", c.name, err, c.err)
		}
	}
}
