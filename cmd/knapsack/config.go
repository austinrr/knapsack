package main

import (
	"github.com/spf13/cobra"

	"github.com/austinrr/knapsack/internal/app"
	"github.com/austinrr/knapsack/internal/config"
)

func newConfigCmd(c *cli) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "config",
		Short: "Show and edit Knapsack's settings",
		Long: `Show and edit Knapsack's settings, kept in config.toml: profiles (managed with
knapsack profiles), how each source is read and its API keys (knapsack
sources), and settings for all of Knapsack.`,
	}
	return c.groupCmd(cmd, newViewCmd(c), newConfigSetCmd(c), newConfigEditCmd(c))
}

func newConfigSetCmd(c *cli) *cobra.Command {
	return &cobra.Command{
		Use:   "set <setting> <value>",
		Short: "Change a setting for all of Knapsack",
		Long: `Change a setting for all of Knapsack, kept in config.toml. ` + "`knapsack config view`" + `
shows them.

Settings:
  auto_check   how often the TUI checks the profile it shows for updates:
               a duration such as 30m or 1h, at least 15m, or off, the
               default. The least is 15m because each check asks every
               addon's source, and GitHub allows only 60 requests an hour
               without a token.`,
		Example: `  knapsack config set auto_check 1h
  knapsack config set auto_check off`,
		Args:              twoArgs("setting", "value"),
		ValidArgsFunction: completeConfigSet,
		RunE: func(cmd *cobra.Command, args []string) error {
			res, err := c.app.SetSetting(cmd.Context(), args[0], args[1])
			if err != nil {
				return err
			}
			now := "now"
			if !res.Changed {
				now = "already"
			}
			out := &printer{w: cmd.OutOrStdout()}
			out.printf("%s is %s %s.\n", args[0], now, res.Value)
			return out.err
		},
	}
}

// completeConfigSet completes config set's arguments: a setting, then
// the values it offers.
func completeConfigSet(_ *cobra.Command, args []string, _ string) ([]string, cobra.ShellCompDirective) {
	switch len(args) {
	case 0:
		return app.SettingNames(), cobra.ShellCompDirectiveNoFileComp
	case 1:
		return app.SettingChoices(args[0]), cobra.ShellCompDirectiveNoFileComp
	}
	return nil, cobra.ShellCompDirectiveNoFileComp
}

// configJSON is the -o json shape of config view.
type configJSON struct {
	CurrentProfile string                       `json:"current_profile"`
	AutoCheck      string                       `json:"auto_check"`
	Profiles       map[string]profileJSON       `json:"profiles"`
	Sources        map[string]map[string]string `json:"sources"`
}

func newViewCmd(c *cli) *cobra.Command {
	var output string
	cmd := &cobra.Command{
		Use:   "view",
		Short: "Print the config, with API keys redacted",
		Args:  noArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, err := c.app.ViewConfig(cmd.Context())
			if err != nil {
				return err
			}
			w := cmd.OutOrStdout()
			if output == "json" {
				return writeJSON(w, toConfigJSON(cfg))
			}
			_, err = w.Write(config.Marshal(cfg))
			return err
		},
	}
	addOutputFlag(cmd, &output, "json")
	return cmd
}

func toConfigJSON(cfg *config.Config) configJSON {
	out := configJSON{
		CurrentProfile: cfg.CurrentProfile,
		AutoCheck:      config.FormatAutoCheck(cfg.AutoCheck),
		Profiles:       map[string]profileJSON{},
		Sources:        cfg.Sources.Settings(),
	}
	for _, name := range cfg.ProfileNames() {
		p := cfg.Profiles[name]
		out.Profiles[name] = profileJSON{name, name == cfg.CurrentProfile, string(p.Flavor), p.Path, refStrings(p.Addons)}
	}
	return out
}
