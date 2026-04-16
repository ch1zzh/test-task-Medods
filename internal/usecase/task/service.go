package task

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	taskdomain "example.com/taskservice/internal/domain/task"
)

type Service struct {
	repo Repository
	now  func() time.Time
}

func NewService(repo Repository) *Service {
	return &Service{
		repo: repo,
		now:  func() time.Time { return time.Now().UTC() },
	}
}

func (s *Service) Create(ctx context.Context, input CreateInput) (*taskdomain.Task, error) {
	normalized, err := validateCreateInput(input)
	if err != nil {
		return nil, err
	}

	now := s.now()
	nowDate := taskdomain.TruncateDateUTC(now)

	scheduledAt := now
	if normalized.ScheduledAt != nil {
		scheduledAt = *normalized.ScheduledAt
	}
	scheduledAt = taskdomain.TruncateDateUTC(scheduledAt)

	if normalized.Recurrence != nil {
		if err := normalized.Recurrence.Validate(); err != nil {
			return nil, fmt.Errorf("%w: %v", ErrInvalidInput, err)
		}
	}

	// If the requested date is in the past (strictly less) - move it to "today" or the next valid occurrence.
	if scheduledAt.Before(nowDate) {
		if normalized.Recurrence == nil {
			scheduledAt = nowDate
		} else {
			scheduledAt, err = advanceToAfterDate(nowDate, scheduledAt, normalized.Recurrence)
			if err != nil {
				return nil, fmt.Errorf("%w: %v", ErrInvalidInput, err)
			}
		}
	}

	model := &taskdomain.Task{
		Title:       normalized.Title,
		Description: normalized.Description,
		Status:      normalized.Status,
		ScheduledAt: scheduledAt,
		Recurrence:  normalized.Recurrence,
	}
	model.CreatedAt = now
	model.UpdatedAt = now

	created, err := s.repo.Create(ctx, model)
	if err != nil {
		return nil, err
	}

	return created, nil
}

func (s *Service) GetByID(ctx context.Context, id int64) (*taskdomain.Task, error) {
	if id <= 0 {
		return nil, fmt.Errorf("%w: id must be positive", ErrInvalidInput)
	}

	return s.repo.GetByID(ctx, id)
}

func (s *Service) Update(ctx context.Context, id int64, input UpdateInput) (*taskdomain.Task, error) {
	if id <= 0 {
		return nil, fmt.Errorf("%w: id must be positive", ErrInvalidInput)
	}

	normalized, err := validateUpdateInput(input)
	if err != nil {
		return nil, err
	}

	current, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}

	now := s.now()
	nowDate := taskdomain.TruncateDateUTC(now)

	scheduledAt := current.ScheduledAt
	if normalized.ScheduledAt != nil {
		scheduledAt = taskdomain.TruncateDateUTC(*normalized.ScheduledAt)
	} else {
		scheduledAt = taskdomain.TruncateDateUTC(scheduledAt)
	}

	recurrence := current.Recurrence
	if normalized.Recurrence != nil {
		recurrence = normalized.Recurrence
	}
	if recurrence != nil {
		if err := recurrence.Validate(); err != nil {
			return nil, fmt.Errorf("%w: %v", ErrInvalidInput, err)
		}
	}

	// If the user marks the task as done:
	// - if there's no recurrence => delete the row
	// - otherwise => reschedule to the next due date and switch status back to "new"
	if normalized.Status == taskdomain.StatusDone {
		if recurrence == nil {
			_ = s.repo.Delete(ctx, id)
			return nil, nil
		}

		next, err := recurrence.NextAfter(scheduledAt)
		if err != nil {
			if errors.Is(err, taskdomain.ErrNoNextDueDate) {
				_ = s.repo.Delete(ctx, id)
				return nil, nil
			}
			return nil, fmt.Errorf("%w: %v", ErrInvalidInput, err)
		}

		model := &taskdomain.Task{
			ID:          id,
			Title:       normalized.Title,
			Description: normalized.Description,
			Status:      taskdomain.StatusNew,
			ScheduledAt: taskdomain.TruncateDateUTC(next),
			Recurrence:  recurrence,
			UpdatedAt:   now,
		}

		updated, err := s.repo.Update(ctx, model)
		if err != nil {
			return nil, err
		}
		return updated, nil
	}

	// For non-done states: ensure the scheduled date isn't in the past.
	if scheduledAt.Before(nowDate) {
		if recurrence == nil {
			scheduledAt = nowDate
		} else {
			scheduledAt, err = advanceToAfterDate(nowDate, scheduledAt, recurrence)
			if err != nil {
				return nil, fmt.Errorf("%w: %v", ErrInvalidInput, err)
			}
		}
	}

	model := &taskdomain.Task{
		ID:          id,
		Title:       normalized.Title,
		Description: normalized.Description,
		Status:      normalized.Status,
		ScheduledAt: scheduledAt,
		Recurrence:  recurrence,
		UpdatedAt:   now,
	}

	updated, err := s.repo.Update(ctx, model)
	if err != nil {
		return nil, err
	}

	return updated, nil
}

func (s *Service) Delete(ctx context.Context, id int64) error {
	if id <= 0 {
		return fmt.Errorf("%w: id must be positive", ErrInvalidInput)
	}

	return s.repo.Delete(ctx, id)
}

func (s *Service) List(ctx context.Context) ([]taskdomain.Task, error) {
	return s.repo.List(ctx)
}

func validateCreateInput(input CreateInput) (CreateInput, error) {
	input.Title = strings.TrimSpace(input.Title)
	input.Description = strings.TrimSpace(input.Description)

	if input.Title == "" {
		return CreateInput{}, fmt.Errorf("%w: title is required", ErrInvalidInput)
	}

	if input.Status == "" {
		input.Status = taskdomain.StatusNew
	}

	if !input.Status.Valid() {
		return CreateInput{}, fmt.Errorf("%w: invalid status", ErrInvalidInput)
	}

	return input, nil
}

func validateUpdateInput(input UpdateInput) (UpdateInput, error) {
	input.Title = strings.TrimSpace(input.Title)
	input.Description = strings.TrimSpace(input.Description)

	if input.Title == "" {
		return UpdateInput{}, fmt.Errorf("%w: title is required", ErrInvalidInput)
	}

	if !input.Status.Valid() {
		return UpdateInput{}, fmt.Errorf("%w: invalid status", ErrInvalidInput)
	}

	return input, nil
}

func advanceToAfterDate(nowDate time.Time, dueDate time.Time, rec *taskdomain.Recurrence) (time.Time, error) {
	// We need a strict "greater than nowDate" result (not ">= now").
	for !taskdomain.TruncateDateUTC(dueDate).After(nowDate) {
		next, err := rec.NextAfter(dueDate)
		if err != nil {
			return time.Time{}, err
		}
		dueDate = taskdomain.TruncateDateUTC(next)
	}
	return dueDate, nil
}
