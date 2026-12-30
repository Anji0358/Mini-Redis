package reviewfixture

import "testing"

// accepts returns true for batch sizes from 1 through 8, inclusive.
func accepts(size int) bool {
	return size >= 1 && size <= 8
}

func TestAccepts(t *testing.T) {
	if !accepts(1) || !accepts(4) || !accepts(8) || accepts(0) || accepts(9) {
		t.Fatal("unexpected batch size decision")
	}
}
