package text

import "testing"

func TestSize(t *testing.T) {
	tests := map[int64]string{
		0:             "0 B",
		1023:          "1023 B",
		1024:          "1.0 KB",
		10 * 1024:     "10 KB",
		1024*1024 - 1: "1.0 MB",
		121 << 20:     "121 MB",
		3 << 30:       "3.0 GB",
	}
	for bytes, want := range tests {
		if got := Size(bytes); got != want {
			t.Errorf("Size(%d) = %q, want %q", bytes, got, want)
		}
	}
}

func TestClean(t *testing.T) {
	if got := Clean("a\x1b[31mb\n\u202ec é│"); got != "a[31mbc é│" {
		t.Errorf("got %q", got)
	}
}
