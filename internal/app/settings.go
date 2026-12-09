package app

import (
	"context"
	"fmt"
	"strings"

	"github.com/austinrr/knapsack/internal/config"
)

// Setting is one setting for all of Knapsack, as config set takes it
// (DESIGN.md §5.2).
type Setting struct {
	// Name is its key in config.toml: auto_check.
	Name string
	// Value is what it's set to, as config set takes it: "1h", "off".
	Value string
	// Doc says what it does.
	Doc string
	// Choices are values to offer, in order, as completion and the TUI
	// do. Others may be valid too.
	Choices []string
}

// setting is how a Setting is read from and written to config.
type setting struct {
	name, doc string
	choices   func() []string
	get       func(*config.Config) string
	// set parses value and stores it, or says why it can't.
	set func(c *config.Config, value string) error
	// example is a valid value, for hints.
	example string
}

// settings are every setting, in the order they're listed.
var settings = []setting{
	{
		name: "auto_check",
		doc:  "frequency of automatic update checks",
		choices: func() []string {
			out := make([]string, len(config.AutoCheckChoices))
			for i, d := range config.AutoCheckChoices {
				out[i] = config.FormatAutoCheck(d)
			}
			return out
		},
		get: func(c *config.Config) string { return config.FormatAutoCheck(c.AutoCheck) },
		set: func(c *config.Config, value string) error {
			d, err := config.ParseAutoCheck(value)
			c.AutoCheck = d
			return err
		},
		example: "1h",
	},
}

// SettingNames are every setting's name, in order, for completion.
func SettingNames() []string {
	names := make([]string, len(settings))
	for i, s := range settings {
		names[i] = s.name
	}
	return names
}

// SettingChoices are the values to offer for setting name, or nil for
// one that doesn't exist.
func SettingChoices(name string) []string {
	for _, s := range settings {
		if s.name == name {
			return s.choices()
		}
	}
	return nil
}

// Settings returns every setting with its value in config.
func (a *App) Settings(ctx context.Context) ([]Setting, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	c, err := a.config.Load()
	if err != nil {
		return nil, err
	}
	out := make([]Setting, len(settings))
	for i, s := range settings {
		out[i] = Setting{Name: s.name, Value: s.get(c), Doc: s.doc, Choices: s.choices()}
	}
	return out, nil
}

// SetSettingResult says what SetSetting did.
type SetSettingResult struct {
	// Changed is false when config already said so.
	Changed bool
	// Value is the setting's value now, written as config writes it:
	// "60m" is saved as "1h".
	Value string
}

// SetSetting stores a setting for all of Knapsack, as config set does.
func (a *App) SetSetting(ctx context.Context, name, value string) (SetSettingResult, error) {
	if err := ctx.Err(); err != nil {
		return SetSettingResult{}, err
	}
	i := -1
	for j, s := range settings {
		if s.name == name {
			i = j
		}
	}
	if i < 0 {
		return SetSettingResult{}, &UserError{
			Msg:  fmt.Sprintf("there's no setting %q", name),
			Hint: "settings: " + strings.Join(SettingNames(), ", "),
		}
	}
	s := settings[i]
	var res SetSettingResult
	var err error
	res.Changed, err = a.changeConfig(func(c *config.Config) error {
		if err := s.set(c, value); err != nil {
			return &UserError{Msg: err.Error(), Hint: fmt.Sprintf("for example, `knapsack config set %s %s`", s.name, s.example)}
		}
		res.Value = s.get(c)
		return nil
	})
	return res, err
}
