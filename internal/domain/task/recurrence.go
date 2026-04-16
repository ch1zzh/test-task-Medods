package task

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

type RecurrenceType string

const (
	RecurrenceDaily        RecurrenceType = "daily"
	RecurrenceMonthlyDays  RecurrenceType = "monthly_days"
	RecurrenceMonthlyParity RecurrenceType = "monthly_parity"
	RecurrenceOnDates      RecurrenceType = "on_dates"
)

// Recurrence describes how a task should repeat.
// For API convenience it's JSON-serializable; for DB it's stored as JSONB.
type Recurrence struct {
	Type RecurrenceType `json:"type"`

	// daily
	EveryNDays int `json:"every_n_days,omitempty"`

	// monthly_days
	DaysOfMonth []int `json:"days_of_month,omitempty"`

	// monthly_parity
	Parity string `json:"parity,omitempty"` // "even" | "odd"

	// on_dates
	Dates []string `json:"dates,omitempty"` // "YYYY-MM-DD"
}

var (
	ErrNoNextDueDate = errors.New("no next due date")
)

func (r *Recurrence) Validate() error {
	if r == nil {
		return nil
	}
	if strings.TrimSpace(string(r.Type)) == "" {
		return fmt.Errorf("recurrence.type is required")
	}

	switch r.Type {
	case RecurrenceDaily:
		if r.EveryNDays <= 0 || r.EveryNDays > 400 {
			return fmt.Errorf("every_n_days must be in range 1..400")
		}
		return nil

	case RecurrenceMonthlyDays:
		if len(r.DaysOfMonth) == 0 {
			return fmt.Errorf("days_of_month must not be empty")
		}
		uniq := make(map[int]struct{}, len(r.DaysOfMonth))
		for _, d := range r.DaysOfMonth {
			if d < 1 || d > 30 {
				return fmt.Errorf("days_of_month elements must be in range 1..30")
			}
			uniq[d] = struct{}{}
		}
		r.DaysOfMonth = make([]int, 0, len(uniq))
		for d := range uniq {
			r.DaysOfMonth = append(r.DaysOfMonth, d)
		}
		sort.Ints(r.DaysOfMonth)
		return nil

	case RecurrenceMonthlyParity:
		p := strings.ToLower(strings.TrimSpace(r.Parity))
		if p != "even" && p != "odd" {
			return fmt.Errorf("parity must be 'even' or 'odd'")
		}
		r.Parity = p
		return nil

	case RecurrenceOnDates:
		if len(r.Dates) == 0 {
			return fmt.Errorf("dates must not be empty")
		}
		uniq := make(map[string]struct{}, len(r.Dates))
		parsed := make([]time.Time, 0, len(r.Dates))
		for _, s := range r.Dates {
			s = strings.TrimSpace(s)
			if s == "" {
				return fmt.Errorf("dates must not contain empty strings")
			}
			if _, ok := uniq[s]; ok {
				continue
			}
			t, err := time.Parse("2006-01-02", s)
			if err != nil {
				return fmt.Errorf("dates must use format YYYY-MM-DD")
			}
			uniq[s] = struct{}{}
			parsed = append(parsed, t)
		}
		sort.Slice(parsed, func(i, j int) bool {
			return parsed[i].Before(parsed[j])
		})
		r.Dates = r.Dates[:0]
		for _, t := range parsed {
			r.Dates = append(r.Dates, t.Format("2006-01-02"))
		}
		return nil
	default:
		return fmt.Errorf("unsupported recurrence type: %s", r.Type)
	}
}

// NextAfter returns the next due datetime strictly after the provided `after`.
// It keeps the time-of-day of `after` (the date part is what drives recurrence).
func (r *Recurrence) NextAfter(after time.Time) (time.Time, error) {
	if r == nil {
		return time.Time{}, fmt.Errorf("recurrence is required")
	}
	if err := r.Validate(); err != nil {
		return time.Time{}, err
	}

	switch r.Type {
	case RecurrenceDaily:
		return after.AddDate(0, 0, r.EveryNDays), nil

	case RecurrenceMonthlyDays:
		return nextMonthlyByDays(after, r.DaysOfMonth)

	case RecurrenceMonthlyParity:
		return nextMonthlyParity(after, r.Parity)

	case RecurrenceOnDates:
		return nextFromSpecificDates(after, r.Dates)

	default:
		return time.Time{}, fmt.Errorf("unsupported recurrence type: %s", r.Type)
	}
}

func TruncateDateUTC(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

func sameTimeOfDay(base time.Time, date time.Time) time.Time {
	return time.Date(
		date.Year(), date.Month(), date.Day(),
		base.Hour(), base.Minute(), base.Second(), base.Nanosecond(),
		time.UTC,
	)
}

func nextMonthlyByDays(after time.Time, days []int) (time.Time, error) {
	// We'll iterate month-by-month and inside each month search the first suitable day.
	afterDay := after.Day()
	y, m, _ := after.Date()

	const maxMonths = 600 // safety net
	for i := 0; i < maxMonths; i++ {
		monthAnchor := time.Date(y, m, 1, after.Hour(), after.Minute(), after.Second(), after.Nanosecond(), time.UTC).AddDate(0, i, 0)
		curY, curM, _ := monthAnchor.Date()
		// StartDay is used only for the first month; in later months we accept the smallest day.
		startDay := 1
		if i == 0 {
			startDay = afterDay + 1
		}

		for _, d := range days {
			if d < startDay {
				continue
			}

			candidate := time.Date(curY, curM, d, after.Hour(), after.Minute(), after.Second(), after.Nanosecond(), time.UTC)
			// If the month has fewer days, time.Date normalizes into the next month.
			if candidate.Month() != curM || candidate.Day() != d {
				continue
			}

			return candidate, nil
		}
	}

	return time.Time{}, ErrNoNextDueDate
}

func nextMonthlyParity(after time.Time, parity string) (time.Time, error) {
	parity = strings.ToLower(parity)
	// Step by day; in UTC there is no DST drift.
	for i := 1; i <= 3700; i++ { // ~10 years safety net
		candidate := after.AddDate(0, 0, i)
		day := candidate.Day()
		isEven := day%2 == 0
		if parity == "even" && isEven {
			return candidate, nil
		}
		if parity == "odd" && !isEven {
			return candidate, nil
		}
	}
	return time.Time{}, ErrNoNextDueDate
}

func nextFromSpecificDates(after time.Time, dates []string) (time.Time, error) {
	afterDate := TruncateDateUTC(after)
	for _, s := range dates {
		t, err := time.Parse("2006-01-02", s)
		if err != nil {
			// should be impossible if Validate() was called earlier.
			return time.Time{}, fmt.Errorf("invalid specific date in recurrence")
		}
		if t.After(afterDate) {
			return sameTimeOfDay(after, t), nil
		}
	}
	return time.Time{}, ErrNoNextDueDate
}

// MarshalJSON/UnmarshalJSON are not required because the struct is already JSON-friendly,
// but we keep them as an escape hatch for future DB needs.
func (r *Recurrence) MarshalJSON() ([]byte, error) {
	type alias Recurrence
	return json.Marshal((*alias)(r))
}

