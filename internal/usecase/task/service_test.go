package task

import (
	"context"
	"errors"
	"testing"
	"time"

	taskdomain "example.com/taskservice/internal/domain/task"
)

func TestServiceUpdateDoneWithoutRecurrenceDeletesTask(t *testing.T) {
	t.Parallel()

	now := mustUTC(t, "2026-04-16T00:00:00Z")
	repo := newInMemoryRepo(
		&taskdomain.Task{
			ID:          1,
			Title:       "One-off task",
			Description: "test",
			Status:      taskdomain.StatusInProgress,
			ScheduledAt: now,
			CreatedAt:   now,
			UpdatedAt:   now,
		},
	)

	service := NewService(repo)
	service.now = func() time.Time { return now }

	updated, err := service.Update(context.Background(), 1, UpdateInput{
		Title:       "One-off task",
		Description: "test",
		Status:      taskdomain.StatusDone,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if updated != nil {
		t.Fatalf("expected nil task because it should be deleted, got %#v", updated)
	}
	if !repo.deleted[1] {
		t.Fatal("expected task to be deleted")
	}
}

func TestServiceUpdateDoneWithRecurrenceReschedulesTask(t *testing.T) {
	t.Parallel()

	now := mustUTC(t, "2026-04-16T00:00:00Z")
	recurrence := &taskdomain.Recurrence{
		Type:       taskdomain.RecurrenceDaily,
		EveryNDays: 2,
	}
	repo := newInMemoryRepo(
		&taskdomain.Task{
			ID:          1,
			Title:       "Recurring task",
			Description: "test",
			Status:      taskdomain.StatusInProgress,
			ScheduledAt: now,
			Recurrence:  recurrence,
			CreatedAt:   now,
			UpdatedAt:   now,
		},
	)

	service := NewService(repo)
	service.now = func() time.Time { return now }

	updated, err := service.Update(context.Background(), 1, UpdateInput{
		Title:       "Recurring task",
		Description: "test",
		Status:      taskdomain.StatusDone,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if updated == nil {
		t.Fatal("expected updated task, got nil")
	}
	if updated.Status != taskdomain.StatusNew {
		t.Fatalf("expected status %q, got %q", taskdomain.StatusNew, updated.Status)
	}

	wantDate := mustUTC(t, "2026-04-18T00:00:00Z")
	if !updated.ScheduledAt.Equal(wantDate) {
		t.Fatalf("expected scheduled_at %s, got %s", wantDate.Format(time.RFC3339), updated.ScheduledAt.Format(time.RFC3339))
	}
	if repo.deleted[1] {
		t.Fatal("did not expect task to be deleted")
	}
}

type inMemoryRepo struct {
	tasks   map[int64]*taskdomain.Task
	deleted map[int64]bool
}

func newInMemoryRepo(tasks ...*taskdomain.Task) *inMemoryRepo {
	repo := &inMemoryRepo{
		tasks:   make(map[int64]*taskdomain.Task, len(tasks)),
		deleted: make(map[int64]bool),
	}
	for _, task := range tasks {
		repo.tasks[task.ID] = cloneTask(task)
	}
	return repo
}

func (r *inMemoryRepo) Create(_ context.Context, task *taskdomain.Task) (*taskdomain.Task, error) {
	r.tasks[task.ID] = cloneTask(task)
	return cloneTask(task), nil
}

func (r *inMemoryRepo) GetByID(_ context.Context, id int64) (*taskdomain.Task, error) {
	task, ok := r.tasks[id]
	if !ok {
		return nil, taskdomain.ErrNotFound
	}
	return cloneTask(task), nil
}

func (r *inMemoryRepo) Update(_ context.Context, task *taskdomain.Task) (*taskdomain.Task, error) {
	if _, ok := r.tasks[task.ID]; !ok {
		return nil, taskdomain.ErrNotFound
	}
	r.tasks[task.ID] = cloneTask(task)
	return cloneTask(task), nil
}

func (r *inMemoryRepo) Delete(_ context.Context, id int64) error {
	if _, ok := r.tasks[id]; !ok {
		return taskdomain.ErrNotFound
	}
	delete(r.tasks, id)
	r.deleted[id] = true
	return nil
}

func (r *inMemoryRepo) List(_ context.Context) ([]taskdomain.Task, error) {
	result := make([]taskdomain.Task, 0, len(r.tasks))
	for _, task := range r.tasks {
		result = append(result, *cloneTask(task))
	}
	return result, nil
}

func cloneTask(task *taskdomain.Task) *taskdomain.Task {
	if task == nil {
		return nil
	}
	clone := *task
	if task.Recurrence != nil {
		recCopy := *task.Recurrence
		if task.Recurrence.DaysOfMonth != nil {
			recCopy.DaysOfMonth = append([]int(nil), task.Recurrence.DaysOfMonth...)
		}
		if task.Recurrence.Dates != nil {
			recCopy.Dates = append([]string(nil), task.Recurrence.Dates...)
		}
		clone.Recurrence = &recCopy
	}
	return &clone
}

func mustUTC(t *testing.T, value string) time.Time {
	t.Helper()

	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		t.Fatalf("failed to parse time %q: %v", value, err)
	}
	return parsed.UTC()
}

func TestServiceUpdateDoneWithExhaustedSpecificDatesDeletesTask(t *testing.T) {
	t.Parallel()

	now := mustUTC(t, "2026-04-20T00:00:00Z")
	repo := newInMemoryRepo(
		&taskdomain.Task{
			ID:          1,
			Title:       "Specific dates task",
			Description: "test",
			Status:      taskdomain.StatusInProgress,
			ScheduledAt: now,
			Recurrence: &taskdomain.Recurrence{
				Type:  taskdomain.RecurrenceOnDates,
				Dates: []string{"2026-04-10", "2026-04-20"},
			},
			CreatedAt: now,
			UpdatedAt: now,
		},
	)

	service := NewService(repo)
	service.now = func() time.Time { return now }

	updated, err := service.Update(context.Background(), 1, UpdateInput{
		Title:       "Specific dates task",
		Description: "test",
		Status:      taskdomain.StatusDone,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if updated != nil {
		t.Fatalf("expected nil task because recurrence is exhausted, got %#v", updated)
	}
	if !repo.deleted[1] {
		t.Fatal("expected task to be deleted when recurrence is exhausted")
	}
}

func TestServiceUpdateReturnsNotFound(t *testing.T) {
	t.Parallel()

	service := NewService(newInMemoryRepo())
	_, err := service.Update(context.Background(), 999, UpdateInput{
		Title:  "missing",
		Status: taskdomain.StatusNew,
	})
	if !errors.Is(err, taskdomain.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}
