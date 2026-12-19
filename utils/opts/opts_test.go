package opts

import "testing"

func TestApply(t *testing.T) {
	if got := Apply[int](); got != 0 {
		t.Errorf("Apply() = %d, want zero value", got)
	}
	got := Apply(
		func(value *int) { *value = 2 },
		func(value *int) { *value *= 3 },
	)
	if got != 6 {
		t.Errorf("Apply() = %d, want 6 after applying the options in order", got)
	}
}
