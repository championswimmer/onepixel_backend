package radix64

import "testing"

func TestEncode(t *testing.T) {
	tests := []struct {
		input   uint64
		want    string
		wantErr bool
	}{
		{0, "0", false},
		{1, "1", false},
		{10, "A", false},
		{36, "a", false},
		{62, "-", false},
		{63, "_", false},
		{64, "10", false},
		{65, "11", false},
		{128, "20", false},
		{4095, "__", false},
		{4096, "100", false},
		{262144, "1000", false},
		{1152921504606846975, "__________", false},
		{MaxSafeNumber + 1, "", true},
	}
	for _, tc := range tests {
		got, err := Encode(tc.input)
		if (err != nil) != tc.wantErr {
			t.Fatalf("Encode(%v) err = %v, wantErr = %v", tc.input, err, tc.wantErr)
		}
		if got != tc.want {
			t.Errorf("Encode(%v) = %q, want %q", tc.input, got, tc.want)
		}
	}
}

func TestDecode(t *testing.T) {
	tests := []struct {
		input   string
		want    uint64
		wantErr bool
	}{
		{"0", 0, false},
		{"1", 1, false},
		{"A", 10, false},
		{"a", 36, false},
		{"-", 62, false},
		{"_", 63, false},
		{"10", 64, false},
		{"11", 65, false},
		{"20", 128, false},
		{"__", 4095, false},
		{"100", 4096, false},
		{"1000", 262144, false},
		{"__________", 1152921504606846975, false},
		{"0123456789A", 0, true},
	}
	for _, tc := range tests {
		got, err := Decode(tc.input)
		if (err != nil) != tc.wantErr {
			t.Fatalf("Decode(%q) err = %v, wantErr = %v", tc.input, err, tc.wantErr)
		}
		if got != tc.want {
			t.Errorf("Decode(%q) = %v, want %v", tc.input, got, tc.want)
		}
	}
}

func TestIsValidShortCode(t *testing.T) {
	valid := []string{"0", "a", "abc123", "A-Z_09", "__________"}
	for _, s := range valid {
		if !IsValidShortCode(s) {
			t.Errorf("IsValidShortCode(%q) = false, want true", s)
		}
	}

	invalid := []string{"", "0123456789A", "abc/def", "abc def", "abc.def", "abc!"}
	for _, s := range invalid {
		if IsValidShortCode(s) {
			t.Errorf("IsValidShortCode(%q) = true, want false", s)
		}
	}
}

func TestIsValidGroupName(t *testing.T) {
	valid := []string{"a", "teamA", "docs-links", "g_123", "1234567890"}
	for _, s := range valid {
		if !IsValidGroupName(s) {
			t.Errorf("IsValidGroupName(%q) = false, want true", s)
		}
	}

	invalid := []string{"", "0", "0A", "0abc", "0123456789A", "team/a", "team.a"}
	for _, s := range invalid {
		if IsValidGroupName(s) {
			t.Errorf("IsValidGroupName(%q) = true, want false", s)
		}
	}
}
