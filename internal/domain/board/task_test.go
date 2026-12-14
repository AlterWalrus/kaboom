package board

import "testing"

func TestClampPosition(t *testing.T) {
	tests := []struct {
		name     string
		position int
		length   int
		want     int
	}{
		{"a negative index lands at the head", -1, 3, 0},
		{"a very negative index lands at the head", -99, 3, 0},
		{"zero stays at the head", 0, 3, 0},
		{"a middle index is kept", 1, 3, 1},
		{"the last valid index is kept", 3, 3, 3},
		{"one past the end appends", 4, 3, 3},
		{"a far index appends", 99, 3, 3},
		{"an empty stage only accepts zero", 99, 0, 0},
		{"an empty stage keeps zero", 0, 0, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ClampPosition(tt.position, tt.length); got != tt.want {
				t.Fatalf("ClampPosition(%d, %d) = %d, want %d", tt.position, tt.length, got, tt.want)
			}
		})
	}
}

func TestInsertAtDoesNotMutateTheInput(t *testing.T) {
	ids := []int64{10, 20, 30}

	got := InsertAt(ids, 99, 1)

	want := []int64{10, 99, 20, 30}
	if len(got) != len(want) {
		t.Fatalf("InsertAt returned %v, want %v", got, want)
	}
	for index := range want {
		if got[index] != want[index] {
			t.Fatalf("InsertAt returned %v, want %v", got, want)
		}
	}
	if len(ids) != 3 || ids[0] != 10 || ids[1] != 20 || ids[2] != 30 {
		t.Fatalf("InsertAt mutated its input: %v", ids)
	}

	got = InsertAt(ids, 99, 99)
	if len(got) != 4 || got[3] != 99 {
		t.Fatalf("InsertAt past the end = %v, want the task appended", got)
	}

	got = InsertAt(ids, 99, -1)
	if len(got) != 4 || got[0] != 99 {
		t.Fatalf("InsertAt at a negative index = %v, want the task at the head", got)
	}
}

func TestRemoveID(t *testing.T) {
	ids := []int64{10, 20, 30}

	got := RemoveID(ids, 20)

	if len(got) != 2 || got[0] != 10 || got[1] != 30 {
		t.Fatalf("RemoveID returned %v, want [10 30]", got)
	}
	if len(ids) != 3 || ids[1] != 20 {
		t.Fatalf("RemoveID mutated its input: %v", ids)
	}

	if got := RemoveID(ids, 99); len(got) != 3 {
		t.Fatalf("RemoveID of an absent id returned %v, want the whole input", got)
	}
}
