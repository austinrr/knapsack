package config_test

import (
	"strings"
	"testing"
	"time"

	"github.com/austinrr/knapsack/internal/config"
)

func TestParseAutoCheck(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		in   string
		want time.Duration
		err  string
	}{
		{"off", 0, ""},
		{"15m", 15 * time.Minute, ""},
		{"1h", time.Hour, ""},
		{"1h30m", 90 * time.Minute, ""},
		{"10m", 0, "too often: the least is 15m"},
		{"-1h", 0, "can't be negative"},
		{"hourly", 0, `invalid auto_check "hourly"`},
		{"", 0, "invalid auto_check"},
	} {
		got, err := config.ParseAutoCheck(tt.in)
		switch {
		case tt.err != "" && (err == nil || !strings.Contains(err.Error(), tt.err)):
			t.Errorf("ParseAutoCheck(%q) = %v, %v; want an error saying %q", tt.in, got, err, tt.err)
		case tt.err == "" && (err != nil || got != tt.want):
			t.Errorf("ParseAutoCheck(%q) = %v, %v; want %v", tt.in, got, err, tt.want)
		}
	}
}

// FormatAutoCheck writes what ParseAutoCheck reads, as briefly as it can.
func TestFormatAutoCheck(t *testing.T) {
	t.Parallel()
	for d, want := range map[time.Duration]string{
		0:                          "off",
		15 * time.Minute:           "15m",
		time.Hour:                  "1h",
		90 * time.Minute:           "90m",
		24 * time.Hour:             "24h",
		time.Hour + 30*time.Second: "1h0m30s",
	} {
		got := config.FormatAutoCheck(d)
		if got != want {
			t.Errorf("FormatAutoCheck(%v) = %q, want %q", d, got, want)
		}
		if back, err := config.ParseAutoCheck(got); err != nil || back != d {
			t.Errorf("ParseAutoCheck(%q) = %v, %v; want %v back", got, back, err, d)
		}
	}
	for _, d := range config.AutoCheckChoices {
		if _, err := config.ParseAutoCheck(config.FormatAutoCheck(d)); err != nil {
			t.Errorf("choice %v doesn't parse: %v", d, err)
		}
	}
}

// auto_check is a top-level key: read, checked, and written back as it
// was read, after current_profile.
func TestAutoCheckInConfig(t *testing.T) {
	t.Parallel()
	c, err := config.Parse([]byte("auto_check = \"30m\"\n"))
	if err != nil || c.AutoCheck != 30*time.Minute {
		t.Fatalf("Parse = %+v, %v; want auto_check 30m", c, err)
	}
	c.CurrentProfile = ""
	if got, want := string(config.Marshal(c)), "auto_check = \"30m\"\n"; got != want {
		t.Errorf("Marshal = %q, want %q", got, want)
	}
	if got := string(config.Marshal(config.New())); strings.Contains(got, "auto_check") {
		t.Errorf("Marshal of a new config = %q, want no auto_check, as off is the default", got)
	}
	if _, err := config.Parse([]byte("auto_check = \"5m\"\n")); err == nil || !strings.Contains(err.Error(), "too often") {
		t.Errorf("Parse of 5m: %v, want too often", err)
	}
	c.AutoCheck = time.Minute
	if err := c.Validate(); err == nil {
		t.Error("Validate passed an auto_check of 1m")
	}
}
