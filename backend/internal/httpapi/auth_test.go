package httpapi

import "testing"

func TestConstantTimeStringEqual(t *testing.T) {
	cases := []struct {
		name string
		a    string
		b    string
		want bool
	}{
		{"equal", "bootstrap-token-value", "bootstrap-token-value", true},
		{"one byte differs", "bootstrap-token-value", "bootstrap-token-valuf", false},
		{"prefix only", "bootstrap", "bootstrap-token-value", false},
		{"empty candidate", "", "bootstrap-token-value", false},
		{"empty configured", "bootstrap-token-value", "", false},
		{"both empty", "", "", false},
	}
	for _, tc := range cases {
		if got := constantTimeStringEqual(tc.a, tc.b); got != tc.want {
			t.Errorf("%s: constantTimeStringEqual(%q, %q) = %v, want %v", tc.name, tc.a, tc.b, got, tc.want)
		}
	}
}
