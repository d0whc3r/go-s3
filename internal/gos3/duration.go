// Copyright © 2020-2026 d0whc3r
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package gos3

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var durationTokenRe = regexp.MustCompile(`([\d.]+)([a-zA-Zµμ]+)`)

// ParseCutoffTime parses a human-friendly duration expression and returns the
// cutoff timestamp (now minus the parsed duration).
//
// Supported units:
//   - Nanoseconds: ns
//   - Microseconds: us, µs, μs
//   - Milliseconds: ms
//   - Seconds: s, sec, second, seconds
//   - Minutes: m, min, minute, minutes
//   - Hours: h, hr, hour, hours
//   - Days: d, day, days
//   - Weeks: w, week, weeks
//   - Months: M, mo, month, months (calendar months via time.AddDate)
//   - Years: y, yr, year, years (calendar years via time.AddDate)
//
// Compound expressions such as "1M15d", "2d12h", or "1w2d" are supported.
func ParseCutoffTime(now time.Time, expr string) (time.Time, error) {
	trimmed := strings.TrimSpace(expr)
	if trimmed == "" {
		return time.Time{}, errors.New("duration cannot be empty")
	}
	if strings.HasPrefix(trimmed, "-") {
		return time.Time{}, fmt.Errorf("duration must be positive: %q", expr)
	}

	// Only standard Go durations allow fractions or a leading plus sign.
	if strings.Contains(trimmed, ".") || strings.HasPrefix(trimmed, "+") {
		if _, err := time.ParseDuration(trimmed); err != nil {
			return time.Time{}, err
		}
		trimmed = strings.TrimPrefix(trimmed, "+")
	}

	matches := durationTokenRe.FindAllStringSubmatchIndex(trimmed, -1)
	if len(matches) == 0 {
		return time.Time{}, fmt.Errorf("invalid duration %q", expr)
	}

	// Verify that tokens cover the entire string without invalid gaps.
	pos := 0
	var duration retentionDuration
	for _, idx := range matches {
		if idx[0] != pos {
			return time.Time{}, fmt.Errorf("invalid duration %q: unexpected token near %q", expr, trimmed[pos:idx[0]])
		}
		pos = idx[1]

		numStr := trimmed[idx[2]:idx[3]]
		unit := trimmed[idx[4]:idx[5]]

		if err := duration.add(numStr, unit); err != nil {
			return time.Time{}, fmt.Errorf("duration %q: %w", expr, err)
		}
	}

	if pos != len(trimmed) {
		return time.Time{}, fmt.Errorf("invalid duration %q: trailing characters %q", expr, trimmed[pos:])
	}

	cutoff := now
	if duration.years != 0 || duration.months != 0 || duration.days != 0 {
		cutoff = now.AddDate(-duration.years, -duration.months, -duration.days)
	}
	cutoff = cutoff.Add(-duration.fixed)
	if !cutoff.Before(now) {
		return time.Time{}, fmt.Errorf("duration must produce an earlier cutoff: %q", expr)
	}
	return cutoff, nil
}

type retentionDuration struct {
	years, months, days int
	fixed               time.Duration
}

func (d *retentionDuration) add(number, unit string) error {
	switch unit {
	case "d", "day", "days":
		return d.addCalendar(&d.days, number, 1)
	case "w", "week", "weeks":
		return d.addCalendar(&d.days, number, 7)
	case "M", "mo", "month", "months":
		return d.addCalendar(&d.months, number, 1)
	case "y", "yr", "year", "years":
		return d.addCalendar(&d.years, number, 1)
	case "sec", "second", "seconds":
		unit = "s"
	case "min", "minute", "minutes":
		unit = "m"
	case "hr", "hour", "hours":
		unit = "h"
	}

	part, err := time.ParseDuration(number + unit)
	if err != nil {
		return fmt.Errorf("invalid duration or overflow: %w", err)
	}
	if part > math.MaxInt64-d.fixed {
		return errors.New("duration overflow")
	}
	d.fixed += part
	return nil
}

func (d *retentionDuration) addCalendar(target *int, number string, scale int) error {
	n, err := strconv.Atoi(number)
	if err != nil {
		return err
	}
	// AddDate uses int offsets, but time.Time stores seconds in an int64.
	// Bound the longest possible calendar span before converting it to a date.
	const maxDays = math.MaxInt64 / (24 * 60 * 60)
	if n > (math.MaxInt-*target)/scale || int64(n) > maxDays/int64(scale) {
		return errors.New("calendar duration overflow")
	}
	*target += n * scale
	if int64(d.years)*366+int64(d.months)*31+int64(d.days) > maxDays {
		return errors.New("calendar duration overflow")
	}
	return nil
}
