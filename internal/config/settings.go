package config

import (
	"fmt"
	"strconv"
	"time"
)

// MinAutoCheck is the shortest AutoCheck allowed. Each check asks every
// addon's source once, and GitHub allows only 60 requests an hour without
// a token, so anything shorter would soon hit its rate limit.
const MinAutoCheck = 15 * time.Minute

// AutoCheckOff is how AutoCheck's zero, never, is written.
const AutoCheckOff = "off"

// AutoCheckChoices are the AutoChecks offered, as config set completes
// them and the TUI cycles through them. Config takes any duration of at
// least MinAutoCheck.
var AutoCheckChoices = []time.Duration{
	0, 15 * time.Minute, 30 * time.Minute, time.Hour, 2 * time.Hour, 6 * time.Hour, 12 * time.Hour, 24 * time.Hour,
}

// ParseAutoCheck reads an AutoCheck as config and config set take it: a
// duration such as "30m" or "1h", or "off" for never.
func ParseAutoCheck(s string) (time.Duration, error) {
	if s == AutoCheckOff {
		return 0, nil
	}
	d, err := time.ParseDuration(s)
	if err != nil {
		return 0, fmt.Errorf("invalid auto_check %q: want a duration such as 30m or 1h, or %s", s, AutoCheckOff)
	}
	if err := validateAutoCheck(d); err != nil {
		return 0, err
	}
	return d, nil
}

func validateAutoCheck(d time.Duration) error {
	if d < 0 {
		return fmt.Errorf("auto_check can't be negative")
	}
	if d != 0 && d < MinAutoCheck {
		return fmt.Errorf("auto_check %s is too often: the least is %s, as each check asks every addon's source",
			FormatAutoCheck(d), FormatAutoCheck(MinAutoCheck))
	}
	return nil
}

// FormatAutoCheck writes an AutoCheck as ParseAutoCheck reads it, as
// briefly as it can: "off", "30m", "1h", "90m", not "1h30m0s".
func FormatAutoCheck(d time.Duration) string {
	switch {
	case d == 0:
		return AutoCheckOff
	case d%time.Hour == 0:
		return strconv.FormatInt(int64(d/time.Hour), 10) + "h"
	case d%time.Minute == 0:
		return strconv.FormatInt(int64(d/time.Minute), 10) + "m"
	}
	return d.String()
}
