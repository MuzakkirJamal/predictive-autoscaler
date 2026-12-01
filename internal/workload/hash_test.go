package workload

import "testing"

func TestHashPatternIsStableAndChangesWithPattern(t *testing.T) {
	first, err := HashPattern([]float64{1, 2, 3})
	if err != nil {
		t.Fatalf("HashPattern() error = %v", err)
	}
	repeated, err := HashPattern([]float64{1, 2, 3})
	if err != nil {
		t.Fatalf("HashPattern() repeated error = %v", err)
	}
	changed, err := HashPattern([]float64{1, 2, 4})
	if err != nil {
		t.Fatalf("HashPattern() changed error = %v", err)
	}
	if first != repeated {
		t.Fatalf("identical patterns produced different hashes: %q and %q", first, repeated)
	}
	if first == changed {
		t.Fatalf("different patterns produced the same hash: %q", first)
	}
}
