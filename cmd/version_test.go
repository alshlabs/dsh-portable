package main

import "testing"

func TestNewer(t *testing.T) {
	tests := []struct {
		a, b string
		want bool
	}{
		{"0.3.0", "0.3.0", false},
		{"0.3.0-rc.2", "0.3.0-rc.2", false},
		{"0.3.0", "0.3.0-rc.2", true},
		{"0.3.0-rc.2", "0.3.0", false},
		{"0.3.0-rc.10", "0.3.0-rc.2", true},
		{"0.3.0-rc.2", "0.3.0-alpha.1", true},
		{"0.3.0-rc.2", "0.3.0-rc.2.1", false},
		{"0.3.0-rc.2.1", "0.3.0-rc.2", true},
		{"0.3.0-1", "0.3.0-rc", false},
		{"0.3.1-alpha.1", "0.3.0", true},
		{"0.10.0", "0.9.9", true},
		{"1.0.0", "0.99.99", true},
		{"0.2.9", "0.3.0-rc.2", false},
		{"1.0.0+build.2", "1.0.0+build.1", false},
		{"weird", "0.3.0", true},
		{"weird", "weird", false},
	}
	for _, tt := range tests {
		if got := newer(tt.a, tt.b); got != tt.want {
			t.Errorf("newer(%q, %q) = %v, want %v", tt.a, tt.b, got, tt.want)
		}
	}
}
