package main

import "testing"

func TestNativeMenuSupportIsDarwinOnly(t *testing.T) {
	for _, test := range []struct {
		goos string
		want bool
	}{
		{"darwin", true},
		{"linux", false},
		{"windows", false},
		{"freebsd", false},
	} {
		if got := nativeMenuSupport(test.goos); got != test.want {
			t.Errorf("nativeMenuSupport(%q) = %t, want %t", test.goos, got, test.want)
		}
	}
}
