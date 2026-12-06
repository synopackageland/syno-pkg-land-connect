package app

import "testing"

func TestMobileResourceAvailability(t *testing.T) {
	for _, tc := range []struct {
		version string
		want    bool
	}{
		{"majorversion=\"7\"\nminorversion=\"1\"\nproductversion=\"7.1.1\"", false},
		{"majorversion=\"7\"\nminorversion=\"2\"", true},
		{"majorversion=\"7\"\nminorversion=\"10\"", true},
		{"majorversion=\"8\"\nminorversion=\"0\"", true},
		{"minorversion=\"2\"", false},
	} {
		if got := mobileOnDSM([]byte(tc.version)); got != tc.want {
			t.Errorf("VERSION %q: got %v, want %v", tc.version, got, tc.want)
		}
	}
}
