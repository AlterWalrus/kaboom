package board

// ValidateStageOrder reports whether ids is a permutation of the board's
// stages: same length, no duplicates, every existing stage present once.
func ValidateStageOrder(existing, ids []int64) error {
	if len(ids) != len(existing) {
		return &InvalidStageOrderError{Reason: "count_mismatch"}
	}

	seen := make(map[int64]struct{}, len(ids))
	for _, id := range ids {
		if _, duplicate := seen[id]; duplicate {
			return &InvalidStageOrderError{Reason: "duplicate_id"}
		}
		seen[id] = struct{}{}
	}

	for _, id := range existing {
		if _, ok := seen[id]; !ok {
			return &InvalidStageOrderError{Reason: "missing_id"}
		}
	}

	return nil
}
