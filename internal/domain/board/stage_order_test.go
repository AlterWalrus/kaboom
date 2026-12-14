package board

import (
	"errors"
	"testing"
)

func TestValidateStageOrder(t *testing.T) {
	existing := []int64{10, 20, 30}

	tests := []struct {
		name string
		ids  []int64
		// reason is empty when the order is valid.
		reason string
	}{
		{"the same order is valid", []int64{10, 20, 30}, ""},
		{"a reversed order is valid", []int64{30, 20, 10}, ""},
		{"another permutation is valid", []int64{20, 30, 10}, ""},
		{"a short list is rejected", []int64{10, 20}, "count_mismatch"},
		{"a long list is rejected", []int64{10, 20, 30, 40}, "count_mismatch"},
		{"an empty list is rejected when stages exist", []int64{}, "count_mismatch"},
		{"a duplicated id is rejected", []int64{10, 20, 20}, "duplicate_id"},
		{"an unknown id is rejected", []int64{10, 20, 99}, "missing_id"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateStageOrder(existing, tt.ids)

			if tt.reason == "" {
				if err != nil {
					t.Fatalf("ValidateStageOrder(%v) = %v, want nil", tt.ids, err)
				}
				return
			}

			var invalid *InvalidStageOrderError
			if !errors.As(err, &invalid) {
				t.Fatalf("ValidateStageOrder(%v) = %v, want *InvalidStageOrderError", tt.ids, err)
			}
			if invalid.Reason != tt.reason {
				t.Fatalf("ValidateStageOrder(%v) reason = %q, want %q", tt.ids, invalid.Reason, tt.reason)
			}
		})
	}
}

func TestValidateStageOrderOnAnEmptyBoard(t *testing.T) {
	if err := ValidateStageOrder(nil, nil); err != nil {
		t.Fatalf("an empty board accepts an empty order, got %v", err)
	}

	if err := ValidateStageOrder(nil, []int64{1}); err == nil {
		t.Fatal("an empty board should reject a non empty order")
	}
}
