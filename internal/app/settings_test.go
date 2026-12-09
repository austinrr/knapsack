package app_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/austinrr/knapsack/internal/app"
)

// SetSetting saves a setting as config writes it, says whether it changed
// anything, and Settings reads it back.
func TestSetSetting(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	ctx := context.Background()

	got, err := e.app.Settings(ctx)
	if err != nil || len(got) != 1 || got[0].Name != "auto_check" || got[0].Value != "off" {
		t.Fatalf("Settings = %+v, %v; want auto_check off", got, err)
	}
	res, err := e.app.SetSetting(ctx, "auto_check", "60m")
	if err != nil || !res.Changed || res.Value != "1h" {
		t.Fatalf("SetSetting = %+v, %v; want changed to 1h", res, err)
	}
	c, err := e.config.Load()
	if err != nil || c.AutoCheck != time.Hour {
		t.Errorf("config auto_check = %v, %v; want 1h", c.AutoCheck, err)
	}
	if res, err := e.app.SetSetting(ctx, "auto_check", "1h"); err != nil || res.Changed {
		t.Errorf("setting it again = %+v, %v; want unchanged", res, err)
	}
	if got, _ := e.app.Settings(ctx); got[0].Value != "1h" {
		t.Errorf("Settings value = %q, want 1h", got[0].Value)
	}
	if res, err := e.app.SetSetting(ctx, "auto_check", "off"); err != nil || !res.Changed || res.Value != "off" {
		t.Errorf("turning it off = %+v, %v; want changed to off", res, err)
	}
}

// A bad setting or value is a UserError with a hint, and changes nothing.
func TestSetSettingErrors(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	ctx := context.Background()
	for _, tt := range []struct{ name, value, msg, hint string }{
		{"auto_chek", "1h", `there's no setting "auto_chek"`, "settings: auto_check"},
		{"auto_check", "5m", "too often", "knapsack config set auto_check 1h"},
		{"auto_check", "hourly", "invalid auto_check", "knapsack config set auto_check 1h"},
	} {
		_, err := e.app.SetSetting(ctx, tt.name, tt.value)
		var ue *app.UserError
		if !errors.As(err, &ue) || !strings.Contains(ue.Msg, tt.msg) || !strings.Contains(ue.Hint, tt.hint) {
			t.Errorf("SetSetting(%q, %q) = %v; want a UserError saying %q, hint %q", tt.name, tt.value, err, tt.msg, tt.hint)
		}
	}
	if c, err := e.config.Load(); err != nil || c.AutoCheck != 0 {
		t.Errorf("config auto_check = %v, %v; want it left off", c.AutoCheck, err)
	}
}
