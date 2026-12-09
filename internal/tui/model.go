package tui

import (
	"context"
	"runtime"
	"time"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"github.com/austinrr/knapsack/internal/app"
	"github.com/austinrr/knapsack/internal/ref"
)

// spinEvery is how often the spinner turns, as the CLI's does.
const spinEvery = 100 * time.Millisecond

// Spinner frames: braille dots, or ASCII on Windows, whose console fonts
// lack them, as in the CLI.
var (
	spinnerDots  = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}
	spinnerASCII = []string{"|", "/", "-", `\`}
)

// job is one app call, run in the background. Jobs run one at a time, in
// the order started, because profile locks are file locks: a second lock
// from this process would fail as another process's does (DESIGN.md §9.4).
type job struct {
	kind    jobKind
	profile string
	// name says what's running, for the status line and quitting:
	// "checking".
	name string
	// writes is whether it changes anything, so quitting asks first.
	writes bool
	run    func(ctx context.Context) tea.Msg
}

// jobKind is what a job does, for the status line and for not queueing
// the same work twice.
type jobKind int

const (
	jobOther jobKind = iota
	jobLoad
	jobCheck
	jobInfo
	jobUpdate
	jobRemove
	jobAdd
	jobProfile // a change to config: a profile's, or a source's
)

// jobDoneMsg is a job's result, delivered when it finishes.
type jobDoneMsg struct{ msg tea.Msg }

// loadedMsg is a profile's rows from config, state and AddOns, without
// the network.
type loadedMsg struct {
	noProfiles bool
	profile    string
	path       string
	listing    app.Listing
	err        error
}

// checkedMsg ends a check: every row, as checked, or why the check
// stopped.
type checkedMsg struct {
	profile string
	auto    bool // the timer's, not c's
	listing app.Listing
	err     error
}

// infoMsg is one addon's details, for describe.
type infoMsg struct {
	profile string
	ref     ref.Ref
	details app.Details
	err     error
}

type tickMsg struct{}

// known is what the network said about one addon, kept apart from the
// rows so a reload never forgets a check (DESIGN.md §9.4).
type known struct {
	status    app.Status
	available string
	err       error
}

func knownFrom(row app.Installed) known {
	return known{status: row.Status, available: row.Available, err: row.Err}
}

type model struct {
	// ctx is the jobs' context, which cancel cancels when quitting.
	ctx    context.Context
	cancel context.CancelFunc
	a      backend
	rep    *reporter
	opts   Options
	bus    *bus
	now    func() time.Time
	// spin is the spinner's frames, and tickEvery how often it turns;
	// zero in tests, which draw single frames.
	spin      []string
	frame     int
	tickEvery time.Duration
	ticking   bool

	width, height int

	// The profile shown: loaded once its first list arrives.
	loaded     bool
	noProfiles bool
	loadErr    error
	profile    string
	path       string
	rows       []app.Installed
	hidden     int // unmanaged folders, not shown

	known    map[string]map[ref.Ref]known
	checking map[ref.Ref]bool
	checked  map[string]bool // profiles checked this session
	// err is why the last job failed, and flash what the last action
	// did, for the status line.
	err   error
	flash string

	marks    map[ref.Ref]bool     // rows marked with space
	stages   map[ref.Ref]stage    // where each addon is in a job
	warnings map[ref.Ref][]string // from installs this session
	plan     *planModal
	confirm  *confirmModal
	add      *addModal
	form     *profileForm

	// view is the one shown, viewAddons or viewProfiles; profiles and
	// pcursor are the profiles view's.
	view     int
	profiles []app.ProfileInfo
	pcursor  int
	poffset  int
	// preads counts reads of the profiles, so only the latest's answer
	// is used.
	preads int
	// The sources view's: each source, where GitHub's token comes from,
	// the cursor, reads as preads counts the profiles', and the key
	// input.
	sources []app.SourceInfo
	// sourcesRead is whether a read has answered; githubKeyKnown whether
	// GitHub's token has been looked for, which is once a session.
	sourcesRead    bool
	sourcesErr     error
	githubKey      string
	githubKeyKnown bool
	scursor        int
	sreads         int
	keyForm        *keyForm
	// The settings view's: each setting, the cursor, and reads as
	// preads counts the profiles'.
	settings       []app.Setting
	settingsLoaded bool
	settingsErr    error
	setcursor      int
	streads        int
	// settingSaves is how many saves of a setting are on their way: until
	// the last is done, a read of the settings is older than what's shown.
	settingSaves int
	// autoCheck is how often the profile shown is checked, from
	// auto_check; nextCheck when the timer goes off, and autoGen which
	// timer is current (autoCheckMsg). after starts a timer, tea.Tick;
	// tests record it instead, as the harness runs commands at once.
	autoCheck time.Duration
	nextCheck time.Time
	autoGen   int
	after     func(time.Duration, tea.Msg) tea.Cmd
	// autoErr is why the last automatic check failed, said in the header,
	// not the footer, which is the last action's.
	autoErr error

	// openURL opens a page in the browser; blink is whether text cursors
	// blink. Tests replace the one and turn off the other.
	openURL func(context.Context, string) error
	blink   bool
	// exec hands the terminal to a command, tea.Exec, which only a
	// running program can do; tests run the command at once.
	exec func(tea.ExecCommand, tea.ExecCallback) tea.Cmd

	cursor, offset int
	filter         textinput.Model
	filtering      bool   // the filter's input is open
	query          string // the filter applied

	describing bool
	// bodyOffset is how far describe or help is scrolled.
	bodyOffset  int
	describeRef ref.Ref
	details     *app.Details // nil until Info returns
	infoErr     error        // why Info failed
	help        bool
	confirmQuit bool
	quitting    bool
	// quitOK is set when the TUI itself quits; signaled when a signal
	// asked it to (quitFilter).
	quitOK, signaled bool

	queue   []job
	running *job
}

func newModel(ctx context.Context, a backend, opts Options, b *bus, rep *reporter) *model {
	spin := spinnerDots
	if runtime.GOOS == "windows" {
		spin = spinnerASCII
	}
	f := textinput.New()
	f.Prompt = "/"
	ctx, cancel := context.WithCancel(ctx)
	return &model{
		ctx: ctx, cancel: cancel, a: a, rep: rep, opts: opts, bus: b,
		marks:    map[ref.Ref]bool{},
		stages:   map[ref.Ref]stage{},
		warnings: map[ref.Ref][]string{},
		openURL:  openBrowser,
		exec:     tea.Exec,
		after: func(d time.Duration, msg tea.Msg) tea.Cmd {
			return tea.Tick(d, func(time.Time) tea.Msg { return msg })
		},
		blink:     true,
		now:       time.Now,
		spin:      spin,
		tickEvery: spinEvery,
		profile:   opts.Profile,
		known:     map[string]map[ref.Ref]known{},
		checking:  map[ref.Ref]bool{},
		checked:   map[string]bool{},
		filter:    f,
	}
}

// Init loads the profile and reads the settings, which start the
// auto-check timer.
func (m *model) Init() tea.Cmd {
	return tea.Batch(m.enqueue(m.loadJob()), m.settingsCmd())
}

// enqueue adds j to the queue, starting it if nothing is running.
func (m *model) enqueue(j job) tea.Cmd {
	m.queue = append(m.queue, j)
	return m.next()
}

// next starts the first queued job, if none is running.
func (m *model) next() tea.Cmd {
	if m.running != nil || len(m.queue) == 0 || m.quitting {
		return nil
	}
	j := m.queue[0]
	m.queue = m.queue[1:]
	m.running = &j
	ctx := m.ctx
	return tea.Batch(func() tea.Msg { return jobDoneMsg{j.run(ctx)} }, m.startTick())
}

// pending reports whether a job of kind for the profile is running or
// queued.
func (m *model) pending(kind jobKind, profile string) bool {
	if m.running != nil && m.running.kind == kind && m.running.profile == profile {
		return true
	}
	for _, j := range m.queue {
		if j.kind == kind && j.profile == profile {
			return true
		}
	}
	return false
}

// dropQueued takes queued jobs of kind off the queue, as an Info whose
// describe was closed. A running one finishes; its result is ignored.
func (m *model) dropQueued(kind jobKind) {
	kept := m.queue[:0]
	for _, j := range m.queue {
		if j.kind != kind {
			kept = append(kept, j)
		}
	}
	m.queue = kept
}

// busyName is what's running, or queued first, for a message.
func (m *model) busyName() string {
	if m.running != nil {
		return m.running.name
	}
	return m.queue[0].name
}

// busy is whether anything is in progress, which the spinner shows.
func (m *model) busy() bool {
	return m.running != nil || len(m.checking) > 0 || len(m.stages) > 0
}

func (m *model) startTick() tea.Cmd {
	if m.ticking || m.tickEvery == 0 {
		return nil
	}
	m.ticking = true
	return tea.Tick(m.tickEvery, func(time.Time) tea.Msg { return tickMsg{} })
}

// loadJob lists the profile from config, state and AddOns: the instant
// rows, before any check. With no profile chosen, it's the current one.
func (m *model) loadJob() job {
	a, want := m.a, m.profile
	return job{kind: jobLoad, profile: want, name: "loading", run: func(ctx context.Context) tea.Msg {
		profiles, err := a.Profiles(ctx)
		if err != nil {
			return loadedMsg{err: err}
		}
		if len(profiles) == 0 {
			return loadedMsg{noProfiles: true}
		}
		name := want
		if name == "" {
			if name, err = a.CurrentProfile(ctx); err != nil {
				return loadedMsg{err: err}
			}
		}
		msg := loadedMsg{profile: name}
		for _, p := range profiles {
			if p.Name == name {
				msg.path = p.Path
			}
		}
		// An unknown profile is List's error, with its hint.
		msg.listing, msg.err = a.List(ctx, app.Selector{Profiles: []string{name}}, app.ListOptions{})
		return msg
	}}
}

// checkJob asks each addon's source for its newest release, as list
// does, with each row sent as it's finished.
func (m *model) checkJob() job { return m.checkJobFor(false) }

// checkJobFor is checkJob, for the auto-check timer when auto.
func (m *model) checkJobFor(auto bool) job {
	a, b, profile := m.a, m.bus, m.profile
	return job{kind: jobCheck, profile: profile, name: "checking", run: func(ctx context.Context) tea.Msg {
		l, err := a.List(ctx, app.Selector{Profiles: []string{profile}},
			app.ListOptions{Check: true, Watch: watcher{bus: b, profile: profile}})
		return checkedMsg{profile: profile, auto: auto, listing: l, err: err}
	}}
}

// infoJob reads an addon's details for describe.
func (m *model) infoJob(r ref.Ref) job {
	a, profile := m.a, m.profile
	return job{kind: jobInfo, profile: profile, name: "reading", run: func(ctx context.Context) tea.Msg {
		d, err := a.Info(ctx, profile, r.String())
		return infoMsg{profile: profile, ref: r, details: d, err: err}
	}}
}

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.filter.SetWidth(max(1, m.width-3))
		m.pscroll()
		if m.form != nil {
			for i := range m.form.fields {
				m.form.fields[i].SetWidth(m.formWidth())
			}
		}
		if m.keyForm != nil {
			m.keyForm.input.SetWidth(m.formWidth())
		}
		if m.add != nil {
			m.add.text.SetWidth(m.addWidth())
		}
		m.scroll()
		return m, nil
	case tea.KeyPressMsg:
		return m, m.key(msg)
	case tea.PasteMsg:
		return m, m.paste(msg)
	case signalMsg:
		m.signaled = true
		if m.quitting {
			return m, m.quitNow() // a second one doesn't wait
		}
		return m, m.quit() // as ctrl+c answered yes
	case profilesMsg:
		if msg.read != m.preads {
			return m, nil // a later read is on its way
		}
		m.profiles = msg.profiles
		if msg.err != nil {
			m.err = msg.err
		}
		m.pscroll()
		return m, nil
	case editedMsg:
		return m, m.profileResult(msg)
	case sourcesMsg:
		if msg.read != m.sreads {
			return m, nil // a later read is on its way
		}
		if msg.err != nil {
			m.err = msg.err // the last list stays, to see what failed
			m.sourcesErr = msg.err
			return m, nil
		}
		m.sources, m.sourcesRead, m.sourcesErr = msg.sources, true, nil
		if msg.githubKnown {
			m.githubKey, m.githubKeyKnown = msg.githubKey, true
		}
		m.scursor = max(0, min(m.scursor, len(m.sources)-1))
		return m, nil
	case settingsMsg:
		return m, m.settingsRead(msg)
	case autoCheckMsg:
		return m, m.autoChecked(msg)
	case openedMsg:
		// Opening a page is an action: it replaces the last error, as
		// any does (DESIGN.md §9.1).
		m.err = msg.err
		if msg.err == nil {
			m.flash = "Opened " + msg.what + " in the browser."
		}
		return m, nil
	case tickMsg:
		m.frame++
		m.ticking = false
		for _, e := range m.rep.drain() {
			m.event(e)
		}
		if m.busy() {
			return m, m.startTick()
		}
		return m, nil
	case jobDoneMsg:
		m.running = nil
		// The job the quit question was about is over: nothing is left
		// to cancel.
		m.confirmQuit = false
		cmd := m.result(msg.msg)
		if m.quitting {
			return m, m.quitNow()
		}
		return m, tea.Batch(cmd, m.next())
	case eventMsg:
		m.event(msg.Event)
		return m, nil
	case listedMsg:
		if msg.profile == m.profile {
			m.rows = msg.rows
			for i, row := range msg.rows {
				if row.Status == app.StatusChecking {
					// Only m.checking says a row is in progress, so a
					// check that stops leaves none spinning.
					m.rows[i].Status = app.StatusInstalled
					m.checking[row.Ref] = true
				} else {
					m.knownFor(m.profile)[row.Ref] = knownFrom(row)
				}
			}
			m.scroll()
		}
		return m, m.startTick()
	case finishedMsg:
		if msg.profile == m.profile {
			m.knownFor(m.profile)[msg.row.Ref] = knownFrom(msg.row)
			delete(m.checking, msg.row.Ref)
		}
		return m, nil
	}
	return m, nil
}

// result handles a finished job's result.
func (m *model) result(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case loadedMsg:
		m.loaded = true
		m.noProfiles, m.loadErr = msg.noProfiles, msg.err
		if msg.noProfiles {
			// The profiles view is where one is made (DESIGN.md §9.1).
			m.rows, m.hidden = nil, 0
			m.view = viewProfiles
			return m.profilesCmd()
		}
		if msg.err != nil {
			m.rows, m.hidden = nil, 0
			return nil
		}
		// m.err stays: it's a job's, until the next action (DESIGN.md §9.1).
		if msg.profile != m.profile {
			m.autoErr = nil // another profile's
		}
		m.profile, m.path = msg.profile, msg.path
		m.rows, m.hidden = msg.listing.Addons, msg.listing.Hidden
		m.forgetGone()
		m.scroll()
		if !m.checked[m.profile] {
			m.checked[m.profile] = true
			return m.enqueue(m.checkJob())
		}
	case checkedMsg:
		clear(m.checking)
		if msg.profile != m.profile {
			return nil
		}
		// A check nobody asked for isn't an action: its error is the
		// header's, and the footer keeps the last action's (DESIGN.md §9.2).
		if msg.auto {
			m.autoErr = msg.err
		} else {
			m.err, m.autoErr = msg.err, nil
		}
		if msg.err == nil {
			m.rows, m.hidden = msg.listing.Addons, msg.listing.Hidden
			for _, row := range msg.listing.Addons {
				m.knownFor(m.profile)[row.Ref] = knownFrom(row)
			}
			m.scroll()
		}
	case usedMsg, profileSetMsg, autoMsg, deletedMsg:
		return m.profileResult(msg)
	case sourceDoneMsg:
		return m.sourceResult(msg)
	case settingDoneMsg:
		return m.settingResult(msg)
	case doneMsg:
		if msg.kind == jobRemove && msg.profile == m.profile {
			// Describing an addon just removed goes back to the table.
			for _, res := range msg.results {
				if res.Action == app.ActionRemoved && res.Ref == m.describeRef {
					m.describing = false
				}
			}
		}
		return m.applyResults(msg)
	case infoMsg:
		if msg.profile == m.profile && msg.ref == m.describeRef {
			// Failed, the TOC's fields are just unknown.
			m.details, m.infoErr = &msg.details, msg.err
		}
	}
	return nil
}

func (m *model) knownFor(profile string) map[ref.Ref]known {
	k := m.known[profile]
	if k == nil {
		k = map[ref.Ref]known{}
		m.known[profile] = k
	}
	return k
}

// forgetGone forgets what's known about addons no longer in the profile,
// as after an edit or a CLI command.
func (m *model) forgetGone() {
	in := map[ref.Ref]bool{}
	for _, row := range m.rows {
		in[row.Ref] = true
	}
	k := m.knownFor(m.profile)
	for r := range k {
		if !in[r] {
			delete(k, r)
		}
	}
	for r := range m.marks {
		if !in[r] {
			delete(m.marks, r)
		}
	}
	for r := range m.warnings {
		if !in[r] {
			delete(m.warnings, r)
		}
	}
}

// recheck forgets what's known about the profile and checks it again,
// after reading it afresh. A profile that didn't load is only reloaded;
// once it does, it's checked as any is the first time.
func (m *model) recheck() tea.Cmd {
	if m.noProfiles || m.loadErr != nil || m.profile == "" {
		return m.enqueue(m.loadJob())
	}
	if m.pending(jobCheck, m.profile) {
		return nil // pressing c again doesn't queue another
	}
	m.flash, m.err = "", nil
	delete(m.known, m.profile)
	m.checked[m.profile] = true
	return tea.Batch(m.enqueue(m.loadJob()), m.enqueue(m.checkJob()))
}

// key handles a key press: in a modal, the filter or help when one is
// open, else in the view; global keys are tried last, so the filter can
// type q and digits (DESIGN.md §9.3).
func (m *model) key(k tea.KeyPressMsg) tea.Cmd {
	s := k.String()
	// What the last action did is said until the next key, as k9s
	// flashes it; the counts come back after.
	m.flash = ""
	switch {
	case m.quitting:
		// Waiting for a cancelled job to roll back; another Ctrl-C quits
		// at once, as the CLI's second one does (DESIGN.md §9.6).
		if s == "ctrl+c" {
			return m.quitNow()
		}
		return nil
	case m.confirmQuit:
		switch s {
		case "y", "Y", "enter", "ctrl+c":
			return m.quit()
		case "n", "N", "esc":
			m.confirmQuit = false
		}
		return nil
	case m.plan != nil:
		return m.planKey(s)
	case m.confirm != nil:
		return m.confirmKey(s)
	case m.add != nil:
		return m.addKey(k)
	case m.form != nil:
		return m.formKey(k)
	case m.keyForm != nil:
		return m.keyFormKey(k)
	case m.filtering:
		switch s {
		case "ctrl+c":
			return m.globalKey(s)
		case "esc":
			m.filtering, m.query = false, ""
			m.filter.Blur()
			m.filter.SetValue("")
		case "enter":
			m.filtering = false
			m.filter.Blur()
		default:
			return m.editFilter(k)
		}
		m.scroll()
		return nil
	case m.help:
		switch s {
		case "esc", "?":
			m.help = false
			return nil
		}
		if m.scrollBody(s) {
			return nil
		}
	case m.view == viewProfiles:
		if cmd, ok := m.profilesKey(s); ok {
			return cmd
		}
	case m.view == viewSources:
		if cmd, ok := m.sourcesKey(s); ok {
			return cmd
		}
	case m.view == viewSettings:
		if cmd, ok := m.settingsKey(s); ok {
			return cmd
		}
	case m.describing:
		switch s {
		case "esc":
			m.describing, m.details = false, nil
			m.dropQueued(jobInfo)
			return nil
		case "u", "ctrl+d", "o", "r":
			for _, r := range m.visible() {
				if r.Ref != m.describeRef {
					continue
				}
				switch s {
				case "u":
					return m.update([]row{r})
				case "ctrl+d":
					return m.askRemove([]row{r})
				case "o":
					return m.openPage(r.name+"'s page", r.Ref.URL())
				}
				// r: the report link of the error describe shows.
				for _, err := range []error{r.Err, m.infoErr} {
					if u := app.ReportURL(err, m.opts.Running); u != "" {
						return m.openPage("the report", u)
					}
				}
				m.flash = "There's no report link: only a source's website answering unexpectedly has one."
			}
			return nil
		}
		if m.scrollBody(s) {
			return nil
		}
	default:
		if cmd, ok := m.addonsKey(s); ok {
			return cmd
		}
	}
	return m.globalKey(s)
}

// paste puts pasted text where a key would go, in the same order key
// tries: nowhere while a question is asked, else the add dialog or the
// filter.
func (m *model) paste(msg tea.PasteMsg) tea.Cmd {
	switch {
	case m.quitting, m.confirmQuit, m.plan != nil, m.confirm != nil:
		return nil
	case m.add != nil:
		return m.addInput(msg)
	case m.form != nil:
		return m.formInput(msg)
	case m.keyForm != nil:
		return m.keyInput(msg)
	case m.filtering:
		return m.editFilter(msg)
	}
	return nil
}

// editFilter types a key or a paste into the open filter, which narrows
// the table from its first row.
func (m *model) editFilter(msg tea.Msg) tea.Cmd {
	var cmd tea.Cmd
	m.filter, cmd = m.filter.Update(msg)
	m.query = m.filter.Value()
	m.cursor, m.offset = 0, 0
	m.scroll()
	return cmd
}

// addonsKey handles the addons view's own keys.
func (m *model) addonsKey(s string) (tea.Cmd, bool) {
	rows := m.visible()
	switch s {
	case "enter":
		if len(rows) == 0 {
			return nil, true
		}
		r := rows[m.cursor].Ref
		m.describing, m.describeRef, m.details, m.infoErr = true, r, nil, nil
		m.bodyOffset = 0
		m.dropQueued(jobInfo) // only this addon's details are wanted now
		return m.enqueue(m.infoJob(r)), true
	case "c":
		// The next auto-check is from now, not soon after this one; c
		// that starts no check, as one is on its way, leaves it be.
		was := m.pending(jobCheck, m.profile)
		cmd := m.recheck()
		if was || !m.pending(jobCheck, m.profile) {
			return cmd, true
		}
		return tea.Batch(cmd, m.scheduleAutoCheck()), true
	case "space":
		m.toggleMark()
		return nil, true
	case "ctrl+\\":
		clear(m.marks)
		return nil, true
	case "u":
		return m.update(m.targets()), true
	case "U":
		return m.updateAll(), true
	case "ctrl+d":
		return m.askRemove(m.targets()), true
	case "a":
		if !m.loaded || m.noProfiles || m.loadErr != nil {
			return nil, true
		}
		return m.openAdd(), true
	case "e":
		if m.profile == "" || m.loadErr != nil {
			return nil, true
		}
		return m.edit(m.profile), true
	case "o":
		if len(rows) > 0 {
			r := rows[m.cursor]
			return m.openPage(r.name+"'s page", r.Ref.URL()), true
		}
		return nil, true
	case "/":
		if !m.canFilter() {
			return nil, true
		}
		m.filtering = true
		m.filter.SetValue(m.query)
		m.filter.CursorEnd()
		return m.filter.Focus(), true
	case "esc":
		if m.query != "" {
			m.query = ""
			m.filter.SetValue("")
			m.scroll()
		}
		return nil, true
	case "j", "down":
		m.cursor++
	case "k", "up":
		m.cursor--
	case "g", "home":
		m.cursor = 0
	case "G", "end":
		m.cursor = len(rows) - 1
	case "ctrl+f", "pgdown":
		m.cursor += m.pageSize()
	case "ctrl+b", "pgup":
		m.cursor -= m.pageSize()
	default:
		return nil, false
	}
	m.scroll()
	return nil, true
}

func (m *model) globalKey(s string) tea.Cmd {
	switch s {
	case "1", "2", "3", "4":
		return m.switchView(int(s[0] - '1'))
	case "tab":
		return m.switchView(m.view + 1)
	case "shift+tab":
		return m.switchView(m.view - 1)
	case "?":
		m.help, m.bodyOffset = true, 0
	case "q", "ctrl+c":
		if m.running != nil && m.running.writes {
			m.confirmQuit = true
			return nil
		}
		return m.quit()
	}
	return nil
}

// quitNow quits: the TUI's own quit, which quitFilter lets through.
func (m *model) quitNow() tea.Cmd {
	m.quitOK = true
	return tea.Quit
}

// signalMsg is a SIGINT or SIGTERM from outside, which Bubble Tea would
// quit on at once.
type signalMsg struct{}

// quitFilter turns Bubble Tea's quit on a signal into a signalMsg, so a
// job that writes is cancelled and rolled back first, as quitting with
// ctrl+c and y does (DESIGN.md §9.6). The TUI's own quit passes.
func quitFilter(tm tea.Model, msg tea.Msg) tea.Msg {
	m, ok := tm.(*model)
	if !ok || m.quitOK {
		return msg
	}
	switch msg.(type) {
	case tea.QuitMsg, tea.InterruptMsg:
		return signalMsg{}
	}
	return msg
}

// quit cancels whatever is running and quits once it has stopped, so an
// install in progress rolls back first.
func (m *model) quit() tea.Cmd {
	m.confirmQuit = false
	if m.running == nil || !m.running.writes {
		m.cancel() // a read is just abandoned
		return m.quitNow()
	}
	m.quitting = true
	m.queue = nil
	m.cancel()
	return nil
}

// scrollBody scrolls describe or help, which can be taller than the
// box, and reports whether s was a key that does.
func (m *model) scrollBody(s string) bool {
	switch s {
	case "j", "down":
		m.bodyOffset++
	case "k", "up":
		m.bodyOffset--
	case "g", "home":
		m.bodyOffset = 0
	case "G", "end":
		m.bodyOffset = m.maxBodyOffset()
	case "ctrl+f", "pgdown":
		m.bodyOffset += m.bodyHeight()
	case "ctrl+b", "pgup":
		m.bodyOffset -= m.bodyHeight()
	default:
		return false
	}
	m.bodyOffset = max(0, min(m.bodyOffset, m.maxBodyOffset()))
	return true
}

// scroll keeps the cursor on a row and in view.
func (m *model) scroll() {
	n := len(m.visible())
	m.cursor = max(0, min(m.cursor, n-1))
	page := m.pageSize()
	if m.cursor < m.offset {
		m.offset = m.cursor
	}
	if page > 0 && m.cursor >= m.offset+page {
		m.offset = m.cursor - page + 1
	}
	m.offset = max(0, min(m.offset, n-page))
}
