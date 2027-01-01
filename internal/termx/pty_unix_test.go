//go:build !windows

package termx

import "testing"

func TestCellsDoesNotWrapAround(t *testing.T) {
	for in, want := range map[int]uint16{-1: 1, 0: 1, 80: 80, 65535: 65535, 65536: 65535, 1 << 20: 65535} {
		if got := cells(in); got != want {
			t.Errorf("cells(%d) = %d, want %d", in, got, want)
		}
	}
}
