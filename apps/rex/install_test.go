package rex

import "testing"

func TestSupportsRexVersion(t *testing.T) {
	tests := []struct {
		version  string
		revision int
		want     bool
	}{
		{"1.0.1", 69, false},
		{"1.1.0-preview.2", 64, false},
		{"1.1.0-preview.3", 65, true},
		{"1.1.0", 69, true},
		{"1.10.0", 69, true},
		{"2.0.0", 69, true},
		{"", 69, false},
		{"1.1unknown", 69, false},
	}
	for _, tt := range tests {
		if got := supportsRexVersion(tt.version, tt.revision); got != tt.want {
			t.Errorf("supportsRexVersion(%q, %d) = %t, want %t", tt.version, tt.revision, got, tt.want)
		}
	}
}
