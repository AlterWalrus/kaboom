package board

import (
	"errors"
	"testing"
)

func TestWipLimitReached(t *testing.T) {
	tests := []struct {
		name  string
		limit WipLimit
		tasks int
		want  bool
	}{
		{"zero means unlimited", 0, 0, false},
		{"unlimited ignores a large count", 0, 100, false},
		{"empty stage below a positive limit", 3, 0, false},
		{"one task below the limit", 3, 2, false},
		{"exactly at the limit", 3, 3, true},
		{"over the limit", 3, 4, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.limit.Reached(tt.tasks); got != tt.want {
				t.Fatalf("WipLimit(%d).Reached(%d) = %v, want %v", tt.limit, tt.tasks, got, tt.want)
			}
		})
	}
}

func TestWipLimitAdmissionError(t *testing.T) {
	tests := []struct {
		name       string
		limit      WipLimit
		tasks      int
		wantReject bool
	}{
		{"unlimited admits any count", 0, 100, false},
		{"an empty stage admits", 2, 0, false},
		{"one free slot still admits", 2, 1, false},
		{"a full stage rejects", 2, 2, true},
		{"an over full stage rejects", 2, 3, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.limit.AdmissionError(7, tt.tasks)

			if !tt.wantReject {
				if err != nil {
					t.Fatalf("AdmissionError(%d) = %v, want nil", tt.tasks, err)
				}
				return
			}

			var reached *WipLimitReachedError
			if !errors.As(err, &reached) {
				t.Fatalf("AdmissionError(%d) = %v, want *WipLimitReachedError", tt.tasks, err)
			}
			if reached.StageID != 7 || reached.Limit != int(tt.limit) || reached.Current != tt.tasks {
				t.Errorf("error = %+v, want stage 7, limit %d, current %d", reached, tt.limit, tt.tasks)
			}
		})
	}
}

func TestWipLimitWouldExclude(t *testing.T) {
	tests := []struct {
		name  string
		limit WipLimit
		tasks int
		want  bool
	}{
		{"zero means unlimited", 0, 5, false},
		{"an empty stage accepts any limit", 2, 0, false},
		{"a limit equal to the count is allowed", 2, 2, false},
		{"a limit below the count excludes tasks", 2, 3, true},
		{"a limit of one with no tasks is allowed", 1, 0, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.limit.WouldExclude(tt.tasks); got != tt.want {
				t.Fatalf("WipLimit(%d).WouldExclude(%d) = %v, want %v", tt.limit, tt.tasks, got, tt.want)
			}
		})
	}
}
