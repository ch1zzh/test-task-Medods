package task

import (
	"errors"
	"testing"
	"time"
)

func TestRecurrenceValidate(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		input   *Recurrence
		wantErr bool
	}{
		{
			name:    "nil recurrence is allowed",
			input:   nil,
			wantErr: false,
		},
		{
			name: "valid daily recurrence",
			input: &Recurrence{
				Type:       RecurrenceDaily,
				EveryNDays: 7,
			},
			wantErr: false,
		},
		{
			name: "invalid daily recurrence interval",
			input: &Recurrence{
				Type:       RecurrenceDaily,
				EveryNDays: 0,
			},
			wantErr: true,
		},
		{
			name: "valid monthly days recurrence sorts and deduplicates values",
			input: &Recurrence{
				Type:        RecurrenceMonthlyDays,
				DaysOfMonth: []int{15, 1, 15},
			},
			wantErr: false,
		},
		{
			name: "invalid monthly day",
			input: &Recurrence{
				Type:        RecurrenceMonthlyDays,
				DaysOfMonth: []int{31},
			},
			wantErr: true,
		},
		{
			name: "valid monthly parity",
			input: &Recurrence{
				Type:   RecurrenceMonthlyParity,
				Parity: "Odd",
			},
			wantErr: false,
		},
		{
			name: "invalid monthly parity",
			input: &Recurrence{
				Type:   RecurrenceMonthlyParity,
				Parity: "weekday",
			},
			wantErr: true,
		},
		{
			name: "valid specific dates recurrence",
			input: &Recurrence{
				Type:  RecurrenceOnDates,
				Dates: []string{"2026-04-25", "2026-04-20", "2026-04-25"},
			},
			wantErr: false,
		},
		{
			name: "invalid specific date format",
			input: &Recurrence{
				Type:  RecurrenceOnDates,
				Dates: []string{"25.04.2026"},
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := tt.input.Validate()
			if tt.wantErr && err == nil {
				t.Fatal("expected error, got nil")
			}
			if !tt.wantErr && err != nil {
				t.Fatalf("expected no error, got %v", err)
			}
		})
	}
}

func TestRecurrenceNextAfter(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		rec       *Recurrence
		after     time.Time
		want      time.Time
		wantErr   error
	}{
		{
			name: "daily recurrence advances by N days",
			rec: &Recurrence{
				Type:       RecurrenceDaily,
				EveryNDays: 2,
			},
			after:   mustUTC(t, "2026-04-16T00:00:00Z"),
			want:    mustUTC(t, "2026-04-18T00:00:00Z"),
		},
		{
			name: "monthly days picks nearest valid configured day in current month",
			rec: &Recurrence{
				Type:        RecurrenceMonthlyDays,
				DaysOfMonth: []int{5, 15, 25},
			},
			after: mustUTC(t, "2026-04-16T00:00:00Z"),
			want:  mustUTC(t, "2026-04-25T00:00:00Z"),
		},
		{
			name: "monthly days rolls over to next month when needed",
			rec: &Recurrence{
				Type:        RecurrenceMonthlyDays,
				DaysOfMonth: []int{5, 15},
			},
			after: mustUTC(t, "2026-04-16T00:00:00Z"),
			want:  mustUTC(t, "2026-05-05T00:00:00Z"),
		},
		{
			name: "monthly parity finds next even day",
			rec: &Recurrence{
				Type:   RecurrenceMonthlyParity,
				Parity: "even",
			},
			after: mustUTC(t, "2026-04-15T00:00:00Z"),
			want:  mustUTC(t, "2026-04-16T00:00:00Z"),
		},
		{
			name: "specific dates picks nearest future date",
			rec: &Recurrence{
				Type:  RecurrenceOnDates,
				Dates: []string{"2026-04-10", "2026-04-20", "2026-05-01"},
			},
			after: mustUTC(t, "2026-04-16T00:00:00Z"),
			want:  mustUTC(t, "2026-04-20T00:00:00Z"),
		},
		{
			name: "specific dates returns no next due date when exhausted",
			rec: &Recurrence{
				Type:  RecurrenceOnDates,
				Dates: []string{"2026-04-10", "2026-04-20"},
			},
			after:   mustUTC(t, "2026-04-20T00:00:00Z"),
			wantErr: ErrNoNextDueDate,
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := tt.rec.NextAfter(tt.after)
			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("expected error %v, got %v", tt.wantErr, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !got.Equal(tt.want) {
				t.Fatalf("expected %s, got %s", tt.want.Format(time.RFC3339), got.Format(time.RFC3339))
			}
		})
	}
}

func mustUTC(t *testing.T, value string) time.Time {
	t.Helper()

	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		t.Fatalf("failed to parse time %q: %v", value, err)
	}
	return parsed.UTC()
}
