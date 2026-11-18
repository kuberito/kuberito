package age

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Controller-made objects take their times from the app: ReplicaSets, ReplicationControllers and
// Jobs at the rollout, their pods two minutes later, volume claims with the app and their volumes
// one minute after the claim.
const (
	PodDelay    = 2 * time.Minute
	VolumeDelay = time.Minute
)

// maxDays bounds relative ages so the arithmetic cannot overflow (100 years), and how far an
// absolute time may be from now.
const maxDays = 36500

// epoch is the oldest absolute time accepted. Go's zero time (0001-01-01) would read back as a
// null creationTimestamp.
var epoch = time.Unix(0, 0).UTC()

// ParseWhen reads an age relative to now (400d, 12h) or a date (2025-01-10 at 00:00 UTC, or
// RFC3339) from 1970-01-01 and within maxDays of now. The result is in UTC and truncated to the
// second, the precision the API keeps.
func ParseWhen(s string, now time.Time) (time.Time, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}, errors.New("empty time: use <N>d, <N>h, YYYY-MM-DD or RFC3339")
	}
	if unit := s[len(s)-1]; unit == 'd' || unit == 'h' {
		n, err := strconv.Atoi(s[:len(s)-1])
		if err == nil {
			limit, step := maxDays, 24*time.Hour
			if unit == 'h' {
				limit, step = maxDays*24, time.Hour
			}
			if n <= 0 || n > limit {
				return time.Time{}, fmt.Errorf("invalid age %q: use a whole number from 1 to %d", s, limit)
			}
			return now.UTC().Add(-time.Duration(n) * step).Truncate(time.Second), nil
		}
	}
	if t, err := time.Parse(time.DateOnly, s); err == nil {
		return inWindow(s, t.UTC(), now)
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return inWindow(s, t.UTC().Truncate(time.Second), now)
	}
	return time.Time{}, fmt.Errorf("invalid time %q: use <N>d, <N>h, YYYY-MM-DD or RFC3339", s)
}

// inWindow refuses an absolute time before epoch or more than maxDays from now, the bound of
// relative ages.
func inWindow(s string, t, now time.Time) (time.Time, error) {
	window := time.Duration(maxDays) * 24 * time.Hour
	if t.Before(epoch) || t.Before(now.Add(-window)) || t.After(now.Add(window)) {
		return time.Time{}, fmt.Errorf("time %q out of range: use a date from 1970-01-01 and at most %d days from now", s, maxDays)
	}
	return t, nil
}

// ValidateTimes checks that created is in the past and that changed, when set, falls between
// created and now. With children, pods are dated PodDelay after the rollout, so the rollout
// (changed, or created) must be at least that old.
func ValidateTimes(created, changed, now time.Time, children bool) error {
	if !created.Before(now) {
		return fmt.Errorf("created %s is not in the past", created.Format(time.RFC3339))
	}
	rollout := created
	if !changed.IsZero() {
		if !changed.After(created) {
			return fmt.Errorf("changed %s must be after created %s", changed.Format(time.RFC3339), created.Format(time.RFC3339))
		}
		if !changed.Before(now) {
			return fmt.Errorf("changed %s is not in the past", changed.Format(time.RFC3339))
		}
		rollout = changed
	}
	if children && rollout.Add(PodDelay).After(now) {
		return fmt.Errorf("pods are dated %s after the rollout (%s), which would be in the future; "+
			"use an older time or --no-children", PodDelay, rollout.Format(time.RFC3339))
	}
	return nil
}
