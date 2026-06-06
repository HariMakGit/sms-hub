package normalise

import "testing"

func TestNormalise(t *testing.T) {
	tests := []struct {
		msisdn    string
		cc        string
		want      string
		wantError bool
	}{
		{"+1 (555) 123-4567", "1", "+15551234567", false},
		{"0044 7911 123456", "44", "+447911123456", false},
		{"+66812345678", "66", "+66812345678", false},
		{"+447911123456", "44", "+447911123456", false},
		{"0091-9876543210", "91", "+919876543210", false},
		{"abc", "1", "", true},
		{"123", "1", "", true},
	}

	for _, tt := range tests {
		got, err := Normalise(tt.msisdn, tt.cc)
		if tt.wantError {
			if err == nil {
				t.Errorf("Normalise(%q) expected error, got %q", tt.msisdn, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("Normalise(%q) unexpected error: %v", tt.msisdn, err)
			continue
		}
		if got != tt.want {
			t.Errorf("Normalise(%q) = %q, want %q", tt.msisdn, got, tt.want)
		}
	}
}

func TestIsValid(t *testing.T) {
	tests := []struct {
		s    string
		want bool
	}{
		{"+15551234567", true},
		{"+447911123456", true},
		{"15551234567", false},
		{"+abc", false},
		{"+123", false},
	}
	for _, tt := range tests {
		if got := IsValid(tt.s); got != tt.want {
			t.Errorf("IsValid(%q) = %v, want %v", tt.s, got, tt.want)
		}
	}
}
