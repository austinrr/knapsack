package tui

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/austinrr/knapsack/internal/app"
	"github.com/austinrr/knapsack/internal/config"
)

// autoCheckSetting is the setting the timer follows.
const autoCheckSetting = "auto_check"

// settingsMsg is every setting for all of Knapsack, from config alone.
type settingsMsg struct {
	read     int // which read, of m.streads
	settings []app.Setting
	err      error
}

// settingsCmd reads the settings, as profilesCmd reads the profiles:
// config alone, not as a job, numbered so only the latest read is used.
func (m *model) settingsCmd() tea.Cmd {
	m.streads++
	a, ctx, read := m.a, m.ctx, m.streads
	return func() tea.Msg {
		ss, err := a.Settings(ctx)
		return settingsMsg{read: read, settings: ss, err: err}
	}
}

// settingsRead takes the settings in, and restarts the timer when
// auto_check changed, as from the settings view or config set.
func (m *model) settingsRead(msg settingsMsg) tea.Cmd {
	if msg.read != m.streads || m.settingSaves > 0 {
		// A later read is on its way, or a save is: either way this one
		// is older than what's shown.
		return nil
	}
	if msg.err != nil {
		m.err, m.settingsErr = msg.err, msg.err
		return nil
	}
	m.settings, m.settingsLoaded, m.settingsErr = msg.settings, true, nil
	m.setcursor = max(0, min(m.setcursor, len(m.settings)-1))
	for _, s := range m.settings {
		if s.Name != autoCheckSetting {
			continue
		}
		d, err := config.ParseAutoCheck(s.Value)
		if err == nil && d != m.autoCheck {
			m.autoCheck = d
			return m.scheduleAutoCheck()
		}
	}
	return nil
}

// autoCheckMsg is the auto-check timer going off. gen is which timer, of
// m.autoGen, so one that a change replaced does nothing.
type autoCheckMsg struct{ gen int }

// autoCheckPoll is the longest the timer waits before looking at the
// clock. A check is due by the wall clock, which goes on while the
// computer sleeps; a timer counts only time awake, so one timer for the
// whole interval would go off late after a sleep.
const autoCheckPoll = time.Minute

// wall is the time now by the wall clock alone.
func (m *model) wall() time.Time { return m.now().Round(0) }

// scheduleAutoCheck starts the timer afresh, for auto_check from now,
// replacing any running; with auto_check off, it only stops it.
func (m *model) scheduleAutoCheck() tea.Cmd {
	m.autoGen++
	if m.autoCheck == 0 {
		m.nextCheck = time.Time{}
		return nil
	}
	m.nextCheck = m.wall().Add(m.autoCheck)
	return m.autoTimer()
}

// autoTimer waits for nextCheck, or autoCheckPoll if that's sooner.
func (m *model) autoTimer() tea.Cmd {
	return m.after(min(m.nextCheck.Sub(m.wall()), autoCheckPoll), autoCheckMsg{gen: m.autoGen})
}

// canAutoCheck is whether there's a profile the timer can check.
func (m *model) canAutoCheck() bool {
	return m.loaded && !m.noProfiles && m.loadErr == nil && m.profile != ""
}

// autoChecked handles the timer going off: once the check is due, it
// checks the profile shown, as c does, and starts the timer for the
// next. A check already on its way, or nothing to check, is left as it
// is. What the last action said, or why it failed, stays: a check nobody
// asked for isn't an action (checkedMsg).
func (m *model) autoChecked(msg autoCheckMsg) tea.Cmd {
	if msg.gen != m.autoGen {
		return nil // replaced
	}
	if m.wall().Before(m.nextCheck) {
		return m.autoTimer()
	}
	next := m.scheduleAutoCheck()
	if !m.canAutoCheck() || m.pending(jobCheck, m.profile) {
		return next
	}
	delete(m.known, m.profile)
	m.checked[m.profile] = true
	return tea.Batch(next, m.enqueue(m.loadJob()), m.enqueue(m.checkJobFor(true)))
}

// every says how often auto_check checks: "every 30 minutes", "every
// hour", or "off".
func every(d time.Duration) string {
	switch {
	case d == 0:
		return config.AutoCheckOff
	case d == time.Hour:
		return "every hour"
	case d%time.Hour == 0:
		return fmt.Sprintf("every %d hours", d/time.Hour)
	case d < time.Hour && d%time.Minute == 0:
		return fmt.Sprintf("every %d minutes", d/time.Minute)
	}
	return "every " + config.FormatAutoCheck(d)
}

// autoCheckLine is how often the profile is checked, and when next, for
// the header: "every hour, next at 14:05", and whether the last failed.
// With nothing to check, the timer still runs, but says it's paused.
func (m *model) autoCheckLine() string {
	if m.autoCheck == 0 {
		return faintStyle.Render("off")
	}
	if m.loaded && !m.canAutoCheck() {
		return every(m.autoCheck) + faintStyle.Render(", paused until a profile loads")
	}
	line := every(m.autoCheck) + faintStyle.Render(", next at "+m.when(m.nextCheck))
	if m.autoErr != nil {
		line += errorStyle.Render(" · last failed")
	}
	return line
}

// when is a time soon, as the header says it: "14:05" today, "tomorrow
// 14:05", or "Nov 17 14:05".
func (m *model) when(t time.Time) string {
	now := m.wall().In(t.Location())
	day := func(t time.Time) string { return t.Format(time.DateOnly) }
	switch day(t) {
	case day(now):
		return t.Format("15:04")
	case day(now.AddDate(0, 0, 1)):
		return t.Format("tomorrow 15:04")
	}
	return t.Format("Jan 2 15:04")
}

// settingDoneMsg is what a change to a setting did.
type settingDoneMsg struct {
	name string
	res  app.SetSettingResult
	err  error
}

func (m *model) settingsKey(s string) (tea.Cmd, bool) {
	switch s {
	case "enter", "right", "l":
		return m.stepSetting(1), true
	case "left", "h":
		return m.stepSetting(-1), true
	case "j", "down":
		m.setcursor++
	case "k", "up":
		m.setcursor--
	case "g", "home":
		m.setcursor = 0
	case "G", "end":
		m.setcursor = len(m.settings) - 1
	default:
		return nil, false
	}
	m.setcursor = max(0, min(m.setcursor, len(m.settings)-1))
	return nil, true
}

// stepSetting sets the setting under the cursor to its next choice, by
// step, wrapping around. A value that isn't a choice, written by hand,
// goes to the nearest choice that way.
func (m *model) stepSetting(step int) tea.Cmd {
	if len(m.settings) == 0 {
		return nil
	}
	s := m.settings[m.setcursor]
	if len(s.Choices) == 0 {
		return nil
	}
	i := slices.Index(s.Choices, s.Value)
	if i < 0 {
		i = nearestChoice(s, step)
	} else {
		i = (i + step + len(s.Choices)) % len(s.Choices)
	}
	a, name, value := m.a, s.Name, s.Choices[i]
	// Shown at once, so stepping through several doesn't wait for each
	// save; the read after the save says what config has.
	m.settings[m.setcursor].Value = value
	m.settingSaves++
	return m.configJob("saving", func(ctx context.Context) tea.Msg {
		res, err := a.SetSetting(ctx, name, value)
		return settingDoneMsg{name: name, res: res, err: err}
	})
}

// nearestChoice is the choice for a value that isn't one: for
// auto_check, the next longer interval, or shorter when step is back,
// wrapping past the ends; for others, the first or last.
func nearestChoice(s app.Setting, step int) int {
	if s.Name == autoCheckSetting {
		if v, err := config.ParseAutoCheck(s.Value); err == nil {
			for k := range s.Choices {
				j := k
				if step < 0 {
					j = len(s.Choices) - 1 - k
				}
				c, err := config.ParseAutoCheck(s.Choices[j])
				if err == nil && (step > 0 && c > v || step < 0 && c < v) {
					return j
				}
			}
		}
	}
	if step > 0 {
		return 0
	}
	return len(s.Choices) - 1
}

// settingResult says what a change to a setting did, and, after the last
// of several on their way, reads the settings again, which restarts the
// timer for auto_check.
func (m *model) settingResult(msg settingDoneMsg) tea.Cmd {
	m.settingSaves = max(0, m.settingSaves-1)
	if m.err = msg.err; msg.err == nil && msg.name == autoCheckSetting {
		d, _ := config.ParseAutoCheck(msg.res.Value)
		m.flash = "Auto-check is off."
		if d != 0 {
			m.flash = "Auto-check: the profile shown is checked " + every(d) + "."
		}
	}
	if m.settingSaves > 0 {
		return nil
	}
	return m.settingsCmd()
}

// settingValue is a setting's VALUE: auto_check said in words.
func (m *model) settingValue(s app.Setting) string {
	if s.Name == autoCheckSetting {
		if d, err := config.ParseAutoCheck(s.Value); err == nil {
			return every(d)
		}
	}
	return s.Value
}

// settingsTable is the settings view: each setting, its value, and what
// it does.
func (m *model) settingsTable(width int) (string, []string) {
	title := accentStyle.Render("settings") + fmt.Sprintf("[%d]", len(m.settings))
	if !m.settingsLoaded {
		if m.settingsErr != nil {
			return title, []string{readFailed(m.settingsErr, width)}
		}
		return title, []string{faintStyle.Render(m.spinner() + " loading")}
	}
	headers := []string{"SETTING", "VALUE", "WHAT IT DOES"}
	widths := []int{7, 5, 12}
	cells := make([][]string, len(m.settings))
	for i, s := range m.settings {
		cells[i] = []string{s.Name, m.settingValue(s), s.Doc}
		for j, c := range cells[i] {
			widths[j] = max(widths[j], ansi.StringWidth(c))
		}
	}
	const gap = 3
	// WHAT IT DOES wraps in what's left of the width, rather than being
	// cut, while that leaves it room enough to read.
	if room := width - 2 - widths[0] - widths[1] - 2*gap; room >= 20 {
		widths[2] = min(widths[2], room)
	}
	line := func(cs []string) string {
		parts := make([]string, len(cs))
		for j, c := range cs {
			parts[j] = pad(c, widths[j])
		}
		return strings.TrimRight("  "+strings.Join(parts, strings.Repeat(" ", gap)), " ")
	}
	lines := []string{boldStyle.Render(ansi.Truncate(line(headers), width, "…"))}
	for i, cs := range cells {
		doc := strings.Split(ansi.Wordwrap(cs[2], widths[2], ""), "\n")
		for k, d := range doc {
			l := line([]string{cs[0], cs[1], d})
			if k > 0 {
				l = line([]string{"", "", d})
			}
			if i == m.setcursor {
				l = "  " + cursorStyle.Render(pad(strings.TrimPrefix(l, "  "), width-2))
			}
			lines = append(lines, ansi.Truncate(l, width, "…"))
		}
	}
	return title, lines
}

// readFailed stands for a view's list when it couldn't be read: why, in
// the view, as the footer's error goes with the next action.
func readFailed(err error, width int) string {
	return errorStyle.Render(ansi.Truncate("  ✗ "+err.Error(), width, "…"))
}
