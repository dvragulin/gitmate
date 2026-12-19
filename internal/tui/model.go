package tui

import (
	"os/exec"
	"slices"
	"strings"
	"time"

	"gitmate/internal/app"
	"gitmate/internal/config"
	"gitmate/internal/domain"
	"gitmate/internal/workspace"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
)

type suspendedPrompt struct {
	mode, notice string
	cursor       int
	moved        bool
	input        textinput.Model
	popup        *optionMenu
	dialog       *dialog
}

type model struct {
	treeCache  folderCache
	lookup     searchLookup
	demo       bool
	groupCache map[string]groupUsage
	lastFrame  *string

	usage           groupUsage
	catalogRevision int
	positions       map[tabKey]navigation
	successUntil    map[domain.Key]time.Time
	columnDrag      *columnDrag
	groupCounts     []int
	stats           selectionStats
	layout          panelLayout
	drag            panelDrag
	lastPanel       int
	lastPress       time.Time
	progressTab     int
	progressID      int64
	checkDelete     *deleteReview
	checkBranches   *branchReview

	suspended         *suspendedPrompt
	launchers         config.Launchers
	version           string
	logo              footerLogo
	logoHovered       bool
	gitWidth          int
	tabCounts         map[string]int
	horizontal        int
	visual            *rangeSelection
	mouseAnchor       string
	foldPending       bool
	foldGeneration    int
	side              previewPane
	popup             *optionMenu
	events            []notification
	toast             *notification
	animating         bool
	frame             int
	settingsVersion   int
	nextSettingsCheck time.Time
	actionTarget      string
	actionCount       int
	mouseCursor       bool
	request           gitRequest
	refreshVersion    int

	workspace                      string
	focus                          int
	zoom, compact                  bool
	panelOffset                    int
	history                        []string
	historyAt                      int
	draft                          string
	beforeSearch                   searchState
	beforeHelp                     *navigation
	undo                           []domain.Key
	byKey                          map[domain.Key]*domain.Row
	selectedOutside, localSelected int
	filteredCollapsed              map[string]bool
	stateError                     error
	settings                       Settings
	tree                           bool
	suggestionCursor               int
	suggestionMoved                bool
	core                           *app.App
	snapshot                       app.Snapshot
	width, height                  int
	view, space, query, notice     string
	filter                         []expression
	entries                        []entry
	projectCount, projectTotal     int
	treeProjects                   []*domain.Row
	cursor, offset, sortBy         int
	reverse                        bool
	selected                       map[domain.Key]bool
	collapsed                      map[string]bool
	input                          textinput.Model
	mode                           string
	dialog                         *dialog
	logs                           []string
	waitLabel                      string
	busySince, readSince           time.Time
	busy                           bool
}

type entry struct {
	group                groupStats
	id                   string
	section              bool
	command              string
	activeOp             bool
	cells                []string
	row                  *domain.Row
	space                string
	operation            int64
	tree                 bool
	parentIndex          int
	parent               string
	guide                string
	localCount           int
	rank                 int
	groupStart, groupEnd int
}

type dialog struct {
	editRoot    string
	canKeep     bool
	filter      string
	filtering   bool
	allActions  []actionItem
	unavailable map[string]bool
	targetID    string
	batch       *batchReview
	branches    *branchReview
	deletions   []app.CheckoutDeletion
	tab         int
	actions     []actionItem

	pathIssues          map[domain.Key]string
	pathOrder           []domain.Key
	pathPreview         bool
	pathIndex, pathLine int
	kind, title         string
	options             []string
	lines               []string
	cursor, offset      int
	keys, cloneAfter    []domain.Key
	space               string
	detail              *domain.Key
	operation           int64
	visibility          bool
	gitAction           string
	apply               func() tea.Msg
}

type snapshotMsg struct {
	refreshVersion  int
	settingsVersion int
	state           app.Snapshot
	settings        *Settings
	logs            []string
	hasLogs         bool
	err             error
}

type tickMsg int
type resultMsg struct {
	clearKeys []domain.Key
	released  bool
	notice    string
	err       error
}

type visibilityMsg struct {
	undo     []domain.Key
	projects bool
	state    workspace.Visibility
	notice   string
	err      error
}

type planMsg struct {
	plan       workspace.Plan
	cloneAfter []domain.Key
	err        error
}

type launchMsg struct {
	name      string
	clearKeys []domain.Key
	cmd       *exec.Cmd
	release   func()
	err       error
}

func New(core *app.App, s app.Snapshot) tea.Model {
	return NewWithSettings(core, s, Settings{ui: config.Defaults().UI, palette: defaultPalette(), theme: "default"})
}

type Session interface {
	tea.Model
	SaveState() error
}

func NewWithSettings(core *app.App, s app.Snapshot, settings Settings) Session {
	input := textinput.New()
	input.CharLimit = 1024
	m := &model{core: core, settings: settings, snapshot: s, width: 100, height: 28, view: "projects", input: input,
		positions: make(map[tabKey]navigation), successUntil: make(map[domain.Key]time.Time), selected: make(map[domain.Key]bool), collapsed: make(map[string]bool)}
	m.lastFrame = new(string)
	m.logo = terminalLogo()
	m.version = settings.Version
	if m.version == "" {
		m.version = "dev"
	}
	m.launchers = config.Defaults().Tools.Launchers()
	if core != nil {
		m.launchers = core.Launchers()
	}
	m.tree = settings.ui.DefaultTree
	m.compact = !settings.ui.ShowDashboard
	m.focus = 1
	m.loadState()
	m.indexRows()
	if core != nil {
		m.workspace = core.WorkspaceRoot()
	}
	if len(s.Recovery) > 0 {
		m.notice = s.Recovery[len(s.Recovery)-1]
	}
	m.ensureSortColumn()
	m.rebuild()
	return m
}

type assignmentChangedMsg struct{}

func (m *model) watchAssignments() tea.Cmd {
	core := m.core
	if core == nil {
		return nil
	}
	return func() tea.Msg {
		if core.WaitForAssignment() {
			return assignmentChangedMsg{}
		}
		return nil
	}
}

func (m *model) Init() tea.Cmd {
	if m.demo {
		return m.animate()
	}
	return tea.Batch(m.refreshTick(), m.animate(), m.watchAssignments())
}

func (m *model) animate() tea.Cmd {
	if m.animating || !m.busy && m.readSince.IsZero() && m.request.pending == "" && !m.request.running && (m.toast == nil || m.toast.failed) && len(m.successUntil) == 0 && !m.discovering() && len(m.activeOperations()) == 0 {
		return nil
	}
	m.animating = true
	return animationTick()
}

func (m model) refreshTick() tea.Cmd {
	rate := m.settings.ui.RefreshRate
	if m.scanning() || len(m.activeOperations()) > 0 {
		rate = min(rate, 500*time.Millisecond)
	}
	version := m.refreshVersion
	return tea.Tick(rate, func(time.Time) tea.Msg { return tickMsg(version) })
}

func (m *model) read(wantLogs bool) tea.Cmd {
	m.readSince = time.Now()
	core, settings := m.core, m.settings
	version, refresh := m.settingsVersion, m.refreshVersion
	check := settings.ui.Reactive && settings.dir != "" && time.Now().After(m.nextSettingsCheck)
	if check {
		m.nextSettingsCheck = time.Now().Add(3 * time.Second)
	}
	return func() tea.Msg {
		s, err := core.Snapshot()
		if err != nil {
			return snapshotMsg{refreshVersion: refresh, err: err}
		}
		var logs []string
		if wantLogs {
			logs, err = core.Logs()
		}
		var refreshed *Settings
		if check && settings.changed() {
			current := LoadSettings(settings.dir, settings.ui)
			refreshed = &current
		}
		return snapshotMsg{state: s, refreshVersion: refresh, settingsVersion: version, logs: logs, hasLogs: wantLogs, settings: refreshed, err: err}
	}
}

func (m *model) reuseMouseFrame(mouse tea.MouseMsg) bool {
	if mouse.Action != tea.MouseActionMotion || !m.mouseCursor || m.focus != 1 || m.lastFrame == nil || *m.lastFrame == "" {
		return false
	}
	if m.popup != nil || m.mode != "" || m.dialog != nil || m.zoom || m.drag != (panelDrag{}) || m.columnDrag != nil || m.logoHovered {
		return false
	}
	g := m.geometry()
	return mouse.Y >= 2 && mouse.Y < g.catalogHeight-1 && mouse.X >= 0 && mouse.X < g.catalogWidth && m.cursor == m.offset+mouse.Y-2
}

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if mouse, ok := msg.(tea.MouseMsg); ok && m.reuseMouseFrame(mouse) {
		return repeatedFrame{m}, nil
	}
	if m.lastFrame != nil {
		*m.lastFrame = ""
	}
	_, cmd := m.update(msg)
	if m.busy && m.busySince.IsZero() {
		m.busySince = time.Now()
	} else if !m.busy {
		m.busySince = time.Time{}
		m.waitLabel = ""
	}
	if next := m.animate(); next != nil {
		cmd = tea.Batch(cmd, next)
	}
	if next := m.scheduleGroup(); next != nil {
		cmd = tea.Batch(cmd, next)
	}
	if next := m.schedulePreview(); next != nil {
		cmd = tea.Batch(cmd, next)
	}
	return m, cmd
}

func (m *model) update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case foldMsg:
		if m.foldPending && int(msg) == m.foldGeneration {
			m.foldPending = false
			if m.tree {
				m.treeKey("z")
			}
		}
	case frameMsg:
		for k, end := range m.successUntil {
			if !time.Time(msg).Before(end) {
				delete(m.successUntil, k)
			}
		}
		m.frame++
		m.expireToast()
		m.animating = false
	case usageResult:
		if m.usage.version == msg.version {
			m.usage.result = msg
			m.usage.cancel = nil
			if m.groupCache == nil {
				m.groupCache = make(map[string]groupUsage)
			}
			if len(m.groupCache) >= 16 {
				for k := range m.groupCache {
					delete(m.groupCache, k)
					break
				}
			}
			m.groupCache[m.usage.target] = m.usage
		}
	case previewDue:
		return m, m.loadPreview(msg)
	case previewResult:
		m.receivePreview(msg)
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.logoHovered = false
		m.drag = panelDrag{}
		m.columnDrag = nil
		m.ensureSortColumn()
		if m.showSidePreview() && m.width < 86 && m.focus == 1 {
			m.focus = 5
			m.zoom = false
		}
		if (m.focus >= 2 && m.focus <= 4) && m.geometry().dashboardHeight == 0 {
			m.zoom = true
		}
		m.ensureVisible()
		if m.mode != "" {
			m.resizePrompt()
		}
	case submittedMsg:
		if msg.err == nil {
			m.clearSubmitted(msg.clearKeys)
		}
		if msg.generation == m.request.generation {
			m.request.submitted = true
			if msg.err != nil {
				m.request.pending = ""
				m.request.kind = ""
			}
		}
		if msg.err != nil {
			m.notifyResult("", msg.err)
		}
		// Invalidate the previous timer or in-flight read before refreshing.
		m.refreshVersion++
		return m, m.read(m.view == "logs")
	case assignmentChangedMsg:
		// A periodic read may still contain the paths from before the move.
		m.refreshVersion++
		return m, tea.Batch(m.read(m.view == "logs"), m.watchAssignments())
	case tickMsg:
		if int(msg) != m.refreshVersion {
			return m, nil
		}
		return m, m.read(m.view == "logs")
	case searchMatches:
		if msg.seq == m.lookup.seq && m.mode == "filter" && m.input.Value() == msg.input {
			if msg.version == m.snapshot.RowsVersion {
				m.lookup.result = &msg
				_ = m.preview()
			} else {
				return m, m.liveSearch(nil)
			}
		}
	case snapshotMsg:
		if msg.refreshVersion != m.refreshVersion {
			return m, nil
		}
		m.readSince = time.Time{}
		if m.request.submitted {
			m.request.pending = ""
		}
		if msg.err != nil {
			m.notifyResult("", msg.err)
		} else {
			// A snapshot can have started before the most recent visibility write.
			if msg.state.Visibility.Revision < m.snapshot.Visibility.Revision {
				msg.state.Visibility = m.snapshot.Visibility
			}
			previous := m.snapshot.Operations
			changed := msg.state.RowsVersion == 0 || msg.state.RowsVersion != m.snapshot.RowsVersion
			if changed {
				m.lookup.result = nil
			}
			m.snapshot = msg.state
			if m.core != nil {
				m.workspace = m.core.WorkspaceRoot()
			}
			if changed {
				m.indexRows()
			}
			if m.focus == 4 {
				m.pinProgressRow()
			}
			m.updateBatchProgress()
			m.operationNotices(previous, msg.state.Operations)
			if msg.settings != nil && msg.settingsVersion == m.settingsVersion && m.popup == nil && m.suspended == nil {
				changed = true
				m.settings = *msg.settings
				m.ensureSortColumn()
			}
			if msg.hasLogs {
				m.logs = msg.logs
			}
			if changed || !hasProjects(m.view) {
				m.rebuild()
			}
			if changed && m.dialog != nil && m.dialog.kind == "assign-root" {
				m.refreshPathIssues()
			}
		}
		return m, m.refreshTick()
	case resultMsg:
		if msg.err == nil {
			m.clearSubmitted(msg.clearKeys)
		}
		if msg.released {
			m.busy = false
		}
		m.notifyResult(msg.notice, msg.err)
	case visibilityMsg:
		if msg.err == nil && msg.projects {
			m.visual = nil
			m.mouseAnchor = ""
		}
		m.busy = false
		if msg.err != nil {
			m.notifyResult("", msg.err)
			break
		}
		if msg.state.Revision >= m.snapshot.Visibility.Revision {
			m.snapshot.Visibility = msg.state
			if msg.projects {
				m.undo = msg.undo
			}
			m.rebuild()
		}
		m.notifyResult(msg.notice, nil)
	case branchesMsg:
		m.showBranches(msg)
	case deleteReviewMsg:
		m.showDelete(msg)
	case planMsg:
		m.busy = false
		if msg.err != nil {
			m.notifyResult("", msg.err)
			break
		}
		var lines []string
		for _, c := range msg.plan.Changes {
			if c.From != "" {
				lines = append(lines, c.After.Key.String()+"  "+c.From)
			} else {
				lines = append(lines, c.After.Key.String())
			}
			lines = append(lines, "    → "+c.To)
		}
		if len(msg.cloneAfter) > 0 {
			lines = append(lines, m.trf("Cloning will start for %d projects after saving.", len(msg.cloneAfter)))
		}
		keys := m.keys()
		m.confirm("Save assignment", lines, func() tea.Msg {
			return resultMsg{clearKeys: keys, notice: "Changes queued", err: m.core.Commit(msg.plan, msg.cloneAfter)}
		})
	case launchMsg:
		if msg.err != nil {
			m.busy = false
			m.notifyResult("", msg.err)
			break
		}
		return m, tea.ExecProcess(msg.cmd, func(err error) tea.Msg {
			msg.release()
			return resultMsg{clearKeys: msg.clearKeys, released: true, notice: map[string]string{"lazygit": "Lazygit exited", "editor": "Editor exited"}[msg.name], err: err}
		})
	case tea.MouseMsg:
		if m.settings.ui.EnableMouse && (m.dialog != nil && m.dialog.kind != "assign-root" || m.searchWindow() || m.popup != nil) {
			return m, m.modalMouse(msg)
		}
		m.logoHovered = m.overLogo(msg)
		if m.logoHovered && msg.Button == tea.MouseButtonLeft && msg.Action == tea.MouseActionPress && m.core != nil {
			return m, m.run("", m.core.OpenGitMate)
		}
		m.mouse(msg)
	case tea.KeyMsg:
		return m, m.key(msg)
	default:
		if m.mode != "" {
			previous := m.input.Value()
			var cmd tea.Cmd
			m.input, cmd = m.input.Update(msg)
			if m.mode == "filter" && m.settings.ui.LiveSearch && previous != m.input.Value() {
				m.historyAt = len(m.history)
				cmd = m.liveSearch(cmd)
			}
			return m, cmd
		}
	}
	return m, nil
}

func (m *model) key(msg tea.KeyMsg) tea.Cmd {
	key := msg.String()
	if key == "ctrl+c" {
		return tea.Quit
	}
	if m.checkBranches != nil {
		if key == "esc" {
			m.checkBranches.cancel()
			m.checkBranches, m.busy = nil, false
		}
		return nil
	}
	if m.dialog != nil && m.dialog.kind == "branches" && m.dialog.branches.search {
		return m.branchKey(key)
	}
	if m.checkDelete != nil {
		if key == "esc" || key == "n" {
			m.checkDelete.cancel()
			m.checkDelete, m.busy = nil, false
		}
		return nil
	}
	if m.foldPending {
		m.foldPending = false
		if key == "z" {
			m.centerCursor()
			return nil
		}
		if m.tree {
			m.treeKey("z")
		}
	}
	if m.suspended != nil && (key == "esc" || key == "enter" || key == "?") {
		old := m.suspended
		m.suspended = nil
		m.mode, m.notice, m.popup, m.dialog, m.input = old.mode, old.notice, old.popup, old.dialog, old.input
		m.suggestionCursor, m.suggestionMoved = old.cursor, old.moved
		if m.dialog != nil && m.dialog.kind == "assign-root" {
			m.refreshPathIssues()
		}
		if m.mode != "" {
			m.resizePrompt()
			return m.input.Focus()
		}
		return nil
	}
	if key == "?" && m.mode != "help" && (m.popup != nil || m.dialog != nil || m.mode != "") {
		m.suspended = &suspendedPrompt{m.mode, m.notice, m.suggestionCursor, m.suggestionMoved, m.input, m.popup, m.dialog}
		m.popup, m.dialog = nil, nil
		m.input = textinput.New()
		m.input.CharLimit = 1024
		return m.prompt("help", "")
	}
	if m.popup != nil && m.mode == "" {
		return m.menuKey(key)
	}
	if m.mode != "" {
		return m.inputKey(msg)
	}
	if m.dialog != nil {
		return m.dialogKey(key)
	}
	if key == "q" {
		return tea.Quit
	}
	if m.busy {
		return nil
	}
	m.mouseCursor = false
	if m.demo && (m.view == "workspaces" && (key == "s" || key == "D") || slices.Contains([]string{"r", "h", "H", "d", "F", "p", "c", "m", "l", "t", "o", "e", "b", "y", "u", "n", "R", "x"}, key)) {
		m.readOnly()
		return nil
	}
	if key == "?" {
		return m.prompt("help", "")
	}
	if key == "enter" && m.toast != nil && m.toast.failed && m.view != "notifications" && m.focus == 1 {
		m.openNotice(*m.toast)
		return nil
	}
	if key == "esc" && m.toast != nil && m.toast.failed {
		m.dismissToast()
		return nil
	}
	if key == "v" && hasProjects(m.view) && (m.focus == 1 || m.focus == 5) {
		m.side.open = !m.side.open
		m.zoom = false
		m.focus = 1
		if m.side.open && m.width < 86 {
			m.focus = 5
		}
		m.ensureSortColumn()
		return nil
	}
	if m.side.open && key == "5" && hasProjects(m.view) {
		m.focus = 5
		m.zoom = false
		return nil
	}
	if m.focus == 5 {
		if key == "2" || key == "3" || key == "4" {
			if m.width < 86 {
				m.side.open = false
			}
			return m.panelKey(key)
		}
		return m.previewKey(key)
	}
	if key == "0" || key == "1" || key == "2" || key == "3" || key == "4" || key == "+" || key == "-" || m.focus != 1 {
		return m.panelKey(key)
	}
	active := m.current()
	if hasProjects(m.view) && len(m.selected) == 0 && slices.Contains([]string{"c", "m", "F", "p", "h", "d"}, key) {
		m.notify(m.tr("Select repositories with Space first"), false)
		return nil
	}
	if m.visual != nil && !slices.Contains([]string{"V", "esc", "j", "k", "up", "down", "g", "G", "home", "end", "ctrl+u", "ctrl+d", "pgdown", "pgup", "ctrl+f", "ctrl+b", "z", "zz", "gg"}, key) {
		m.visual = nil
	}
	if hasProjects(m.view) && len(m.selected) > 1 {
		kind := map[string]string{"h": "hide", "F": "fetch", "c": "clone", "p": "pull"}[key]
		if kind != "" {
			if kind == "hide" && m.view == "hidden" {
				kind = "restore"
			}
			m.startBatch(kind, m.keys())
			return nil
		}
	}
	switch key {
	case "[", "]":
		if hasProjects(m.view) {
			m.cycleTab(key)
		}
	case "tab":
		if hasProjects(m.view) {
			m.setTree(!m.tree)
		}
	case "ctrl+k":
		return m.prompt("actions", "")
	case "V":
		m.toggleVisual()
	case "ctrl+d", "ctrl+u":
		amount := max(1, m.bodyHeight()/2)
		if key == "ctrl+u" {
			amount = -amount
		}
		m.move(amount)
	case "zz":
		m.centerCursor()
	case "z":
		m.foldPending = true
		m.foldGeneration++
		id := m.foldGeneration
		return tea.Tick(300*time.Millisecond, func(time.Time) tea.Msg { return foldMsg(id) })
	case "shift+left", "shift+right":
		if m.tree && active.tree {
			m.treeKey(key)
		} else if key == "shift+left" {
			m.horizontal = max(0, m.horizontal-8)
		} else {
			m.scrollRight()
		}
	case "left", "right", "alt+left", "alt+right", "Z":
		if m.tree {
			m.treeKey(strings.TrimPrefix(key, "alt+"))
		}
	case "down", "j":
		m.move(1)
	case "up", "k":
		m.move(-1)
	case "pgdown", "ctrl+f":
		m.move(m.bodyHeight())
	case "pgup", "ctrl+b":
		m.move(-m.bodyHeight())
	case "home", "g", "gg":
		m.move(-len(m.entries))
	case "end", "G":
		m.move(len(m.entries))
	case "esc":
		if m.visual != nil {
			m.visual = nil
			return nil
		}
		if m.zoom {
			m.zoom = false
			m.ensureVisible()
			return nil
		}
		if m.view == "help" && m.beforeHelp != nil {
			nav := m.beforeHelp
			m.beforeHelp = nil
			m.restoreNavigation(*nav)
		} else if hasProjects(m.view) && len(m.selected) > 0 {
			clear(m.selected)
			m.mouseAnchor = ""
			m.selectionChanged()
		} else if m.query != "" && hasProjects(m.view) {
			m.query, m.filter, m.filteredCollapsed = "", nil, nil
			m.rebuild()
		} else if m.view != "projects" {
			m.setView("projects", "")
		}
	case ":", "/":
		if key == ":" {
			return m.prompt("command", "")
		}
		if hasProjects(m.view) {
			return m.prompt("filter", m.query)
		}
	case "backspace":
		if m.tree && active.parent != "" {
			m.focusEntry(active.parent)
		}
	case "a":
		if hasProjects(m.view) {
			m.openActions()
		}
	case "D":
		if m.view == "workspaces" && active.space != "" {
			return m.run("Default workspace changed", func() error { return m.core.DefaultWorkspace(active.space) })
		}
	case "s":
		if m.view == "workspaces" && active.space != "" {
			return m.run("Workspace scan queued", func() error { return m.core.ScanWorkspace(active.space) })
		}
		if hasProjects(m.view) {
			m.openSort()
		}
	case "S":
		if hasProjects(m.view) {
			m.reverse = !m.reverse
			m.rebuild()
		}
	case " ":
		m.mouseAnchor = active.id
		m.toggleEntry(active, true)
	case "alt+ ", "shift+space":
		if active.tree {
			for _, r := range m.treeProjects[active.groupStart:active.groupEnd] {
				delete(m.selected, r.Key)
			}
			m.selectionChanged()
		}
	case "ctrl+a", "i":
		if hasProjects(m.view) {
			for _, row := range m.snapshot.Rows {
				if m.includeProject(row) {
					if key == "i" && m.selected[row.Key] {
						delete(m.selected, row.Key)
					} else {
						m.selected[row.Key] = true
					}
				}
			}
			m.selectionChanged()
		}
	case "h":
		if hasProjects(m.view) {
			return m.hideSelected()
		}
	case "u":
		if hasProjects(m.view) && len(m.undo) > 0 {
			return m.changeProjects(m.undo, false)
		}
	case "H":
		if hasProjects(m.view) && m.view != "hidden" {
			hidden := !m.snapshot.Visibility.HideArchived
			notice := "Archived projects visible"
			if hidden {
				notice = "Archived projects hidden"
			}
			return m.changeVisibility(notice, func() (workspace.Visibility, error) {
				return m.core.SetHideArchived(hidden)
			})
		}
	case "enter":
		switch {
		case m.view == "notifications" && m.cursor < len(m.events):
			m.openNotice(m.events[m.cursor])
		case active.command != "":
			return m.command(active.command)
		case active.row != nil:
			k := active.row.Project.Key
			m.dialog = &dialog{kind: "detail", title: "Project", detail: &k}
		case active.tree:
			m.setCollapsed(active.id, !m.isCollapsed(active.id))
			m.rebuild()
		case active.space != "":
			m.setView("workspace", active.space)
		case active.operation > 0:
			m.dialog = &dialog{kind: "detail", title: m.trf("Operation #%d", active.operation), operation: active.operation}
		}
	case "r":
		return m.run("Catalog refresh queued", func() error { return m.core.Discover(true) })
	case "n":
		if m.view == "workspaces" {
			return m.prompt("new-space", "")
		}
	case "d":
		if hasProjects(m.view) {
			return m.reviewDelete()
		}
		if m.view == "workspaces" && active.space != "" {
			name := active.space
			m.confirm("Remove workspace", []string{name, m.tr("Files on disk will be kept.")}, func() tea.Msg {
				return resultMsg{notice: "Workspace removed", err: m.core.DeleteWorkspace(name)}
			})
		}
	case "x":
		if m.view == "queue" && active.activeOp {
			return m.run("Cancellation requested", func() error { return m.core.Cancel(active.operation) })
		}
	case "m":
		if keys := m.keys(); len(keys) > 0 {
			m.assign(keys, nil)
		}
	case "c":
		if keys := m.keys(); len(keys) > 0 {
			return m.cloneTargets(keys, false)
		}
	case "F":
		keys := m.keys()
		if len(keys) == 0 {
			break
		}
		keys = slices.DeleteFunc(keys, func(k domain.Key) bool { return !m.row(k).Repo.Present })
		if len(keys) == 0 {
			m.notify(m.tr("No local checkouts selected"), false)
			break
		}
		if m.row(keys[0]).SourceOffline {
			m.notify(m.tr(fetchPausedReason), false)
			return nil
		}
		if m.selectedOutside > 0 || m.settings.ui.ConfirmFetch {
			m.confirmProjects("fetch", keys)
			return nil
		}
		return m.submitGit("fetch", keys)
	case "p":
		if keys := m.keys(); len(keys) > 0 {
			m.confirmProjects("pull", keys)
		}
	case "l", "t", "o", "e", "b", "y":
		if key == "e" && m.view == "workspaces" && active.space != "" {
			m.dialog = &dialog{editRoot: active.space}
			return m.prompt("edit-workspace", active.space)
		}
		if active.row == nil {
			break
		}
		k := active.row.Project.Key
		name := map[string]string{"l": "lazygit", "t": "terminal", "o": "file_manager", "e": "editor", "b": "browser", "y": "clipboard"}[key]
		keys := m.keys()
		if key == "l" || key == "e" && terminalEditor(m.launchers.Editor) {
			m.busy = true
			m.waitLabel = "Opening external tool"
			return func() tea.Msg {
				cmd, release, err := m.core.External(name, k)
				return launchMsg{name: name, clearKeys: keys, cmd: cmd, release: release, err: err}
			}
		}
		notice := "External tool launched"
		if key == "y" {
			notice = "Local path copied"
		}
		core := m.core
		return func() tea.Msg { return resultMsg{notice: notice, clearKeys: keys, err: core.RunExternal(name, k)} }
	default:
		if hotkey, ok := m.settings.hotkeys[key]; ok {
			return m.command(hotkey.Command)
		}
	}
	return nil
}

func (m *model) toggleEntry(active entry, advance bool) {
	m.visual = nil
	if active.tree {
		m.toggleGroup(active)
	} else if active.row != nil {
		k := active.row.Key
		if m.selected[k] {
			delete(m.selected, k)
		} else {
			m.selected[k] = true
		}
		if advance && m.view != "selected" {
			m.move(1)
		}
	}
	m.selectionChanged()
}

func (m *model) toggleGroup(group entry) {
	_, all := m.groupSelection(group)
	for _, row := range m.treeProjects[group.groupStart:group.groupEnd] {
		if all {
			delete(m.selected, row.Key)
		} else {
			m.selected[row.Key] = true
		}
	}
}

func (m model) groupSelection(group entry) (anySelected, allSelected bool) {
	if group.groupStart == group.groupEnd || len(m.selected) == 0 {
		return false, false
	}
	n := m.groupSelected(group)
	return n > 0, n == group.groupEnd-group.groupStart
}

func (m *model) changeVisibility(notice string, change func() (workspace.Visibility, error)) tea.Cmd {
	m.busy = true
	m.waitLabel = "Saving visibility"
	return func() tea.Msg {
		state, err := change()
		return visibilityMsg{state: state, notice: notice, err: err}
	}
}

func (m *model) run(notice string, do func() error) tea.Cmd {
	return func() tea.Msg { return resultMsg{notice: notice, err: do()} }
}

func (m *model) current() entry {
	if m.cursor >= 0 && m.cursor < len(m.entries) {
		return m.entries[m.cursor]
	}
	return entry{}
}

func (m *model) indexRows() {
	m.treeCache = folderCache{}
	previous := m.byKey
	m.byKey = make(map[domain.Key]*domain.Row, len(m.snapshot.Rows))
	for i := range m.snapshot.Rows {
		row := &m.snapshot.Rows[i]
		m.byKey[row.Key] = row
		if !m.tree || (m.view != "local" && m.view != "workspace") || row.Assignment == nil {
			continue
		}
		old := previous[row.Key]
		if old == nil || (old.Assignment != nil && old.Workspace() == row.Workspace() && old.Assignment.RelativePath == row.Assignment.RelativePath) {
			continue
		}
		// Reveal new destinations once. Later refreshes respect manual folds.
		if m.includeProject(*row) {
			m.reveal(row)
		}
	}
}

func (m *model) row(key domain.Key) *domain.Row { return m.byKey[key] }

func (m *model) keys() []domain.Key {
	if !hasProjects(m.view) || len(m.selected) == 0 {
		return nil
	}
	keys := make([]domain.Key, 0, len(m.selected))
	for _, r := range m.snapshot.Rows {
		if m.selected[r.Project.Key] {
			keys = append(keys, r.Project.Key)
		}
	}
	return keys
}

func (m *model) setView(view, space string) {
	tree := view == "gitlab" || view == "github" || view == "workspace" || (m.settings.ui.DefaultTree && projectView(view))
	m.switchView(view, space, tree, "")
}

func (m *model) switchView(view, space string, tree bool, fallback string) {
	if hasProjects(m.view) && len(m.entries) > 0 && (view != m.view || space != m.space) {
		m.positions[tabKey{m.view, m.space, m.tree}] = m.navigation()
	}
	if view == "help" && m.view != "help" {
		nav := m.navigation()
		m.beforeHelp = &nav
	}

	m.horizontal, m.visual, m.mouseAnchor = 0, nil, ""
	m.view, m.space, m.cursor, m.offset = view, space, 0, 0
	m.entries = nil
	m.tree = tree
	m.ensureSortColumn()
	m.rebuild()
	if nav, ok := m.positions[tabKey{view, space, tree}]; ok && nav.query == m.query {
		m.cursor = min(nav.cursor, max(0, len(m.entries)-1))
		m.offset, m.horizontal = nav.offset, nav.horizontal
		m.focusEntry(nav.id)
	} else {
		if m.tree && m.query != "" {
			m.firstProject()
		}
		if fallback != "" {
			m.focusEntry(fallback)
		}
	}
}

func (m *model) move(delta int) {
	m.cursor = max(0, min(m.cursor+delta, len(m.entries)-1))
	if m.visual != nil {
		m.selectRange(m.visual)
	}
	m.ensureVisible()
}

func (m *model) ensureVisible() {
	height := m.bodyHeight()
	margin := min(m.settings.ui.ScrollOffset, (height-1)/2)
	if m.cursor < m.offset+margin {
		m.offset = m.cursor - margin
	}
	if m.cursor >= m.offset+height-margin {
		m.offset = m.cursor - height + 1 + margin
	}
	m.offset = max(0, min(m.offset, max(0, len(m.entries)-height)))
}

func (m *model) bodyHeight() int { return max(1, m.geometry().catalogHeight-3) }

func (m *model) setTree(tree bool) {
	if m.tree == tree {
		return
	}
	current := m.current()
	m.tree = tree
	if tree && current.row != nil {
		m.reveal(current.row)
	}
	m.rebuild()
}

func (m *model) mouse(msg tea.MouseMsg) {
	if !m.settings.ui.EnableMouse || m.popup != nil || m.mode != "" || m.busy {
		return
	}
	if m.dialog != nil {
		if m.dialog.kind == "assign-root" {
			m.rootMouse(msg)
		}
		return
	}
	g := m.geometry()
	if m.columnMouse(msg, g) || m.layoutMouse(msg, g) {
		return
	}
	if !m.zoom && m.focus >= 2 && m.focus <= 4 && msg.Button == tea.MouseButtonLeft && msg.Action == tea.MouseActionPress && msg.Y < g.catalogHeight {
		m.focus = 1
	}
	if msg.Action == tea.MouseActionPress && m.side.open && hasProjects(m.view) && msg.Y < g.catalogHeight && (msg.X >= g.catalogWidth || m.width < 86 && m.focus == 5) {
		switch msg.Button {
		case tea.MouseButtonLeft:
			m.focus = 5
		case tea.MouseButtonWheelUp:
			m.previewKey("k")
		case tea.MouseButtonWheelDown:
			m.previewKey("j")
		}
		return
	}
	if m.focus == 5 && msg.Button == tea.MouseButtonLeft && msg.Action == tea.MouseActionPress && msg.Y < g.catalogHeight {
		m.focus = 1
	}
	if m.focus != 1 {
		return
	}
	if msg.X < 0 || msg.X >= g.catalogWidth || msg.Y < 0 || msg.Y >= g.catalogHeight-1 {
		return
	}
	if msg.Action == tea.MouseActionMotion || msg.Button == tea.MouseButtonWheelDown || msg.Button == tea.MouseButtonWheelUp {
		m.mouseCursor = true
	} else if msg.Button == tea.MouseButtonLeft {
		m.mouseCursor = false
	}
	if msg.Action == tea.MouseActionPress && msg.Button == tea.MouseButtonWheelUp {
		m.move(-3)
		return
	}
	if msg.Action == tea.MouseActionPress && msg.Button == tea.MouseButtonWheelDown {
		m.move(3)
		return
	}
	if msg.Action != tea.MouseActionMotion && !(msg.Action == tea.MouseActionPress && msg.Button == tea.MouseButtonLeft) {
		return
	}
	if msg.Y == 0 && msg.Action == tea.MouseActionPress && hasProjects(m.view) && !(m.showSidePreview() && !m.zoom && g.catalogWidth == m.width) {
		m.clickTab(msg.X, g.catalogWidth)
		return
	}
	row := msg.Y - 2
	if row >= 0 && row < m.bodyHeight() && m.offset+row < len(m.entries) {
		previous := m.current().id
		m.cursor = m.offset + row
		if msg.Action == tea.MouseActionPress && hasProjects(m.view) {
			m.visual = nil
			active := m.current()
			if msg.Shift {
				if m.mouseAnchor == "" || !slices.ContainsFunc(m.entries, func(e entry) bool { return e.id == m.mouseAnchor }) {
					m.mouseAnchor = previous
				}
				m.selectRange(&rangeSelection{anchor: m.mouseAnchor, base: m.selected})
			} else if active.tree && m.onFolderIcon(active, msg.X) {
				m.setCollapsed(active.id, !m.isCollapsed(active.id))
				m.rebuild()
			} else {
				m.mouseAnchor = active.id
				m.toggleEntry(active, false)
			}
			return
		}
		if m.visual != nil {
			m.selectRange(m.visual)
		}
	}
}

func (m *model) prompt(mode, value string) tea.Cmd {
	if mode == "actions" {
		m.actionTarget, m.actionCount = m.current().id, len(m.selected)
	}
	if mode == "filter" {
		m.beforeSearch = searchState{nav: m.navigation(), query: m.query, filter: m.filter, collapsed: m.filteredCollapsed}
		m.historyAt = len(m.history)
		m.draft = value
	}
	m.mode, m.notice = mode, ""
	m.suggestionCursor, m.suggestionMoved = 0, false
	m.input.SetValue(value)
	m.input.CursorEnd()
	m.resizePrompt()
	m.ensureVisible()
	return m.input.Focus()
}

func (m *model) resizePrompt() {
	position := m.input.Position()
	// Reset the old horizontal viewport before resizing it around the caret.
	m.input.Width = 0
	m.input.SetCursor(position)
	// Reserve two borders, two gutters, a two-cell prefix, and the caret.
	m.input.Width = max(5, m.width-7)
	m.input.CursorEnd()
	m.input.SetCursor(position)
}

func (m *model) inputKey(msg tea.KeyMsg) tea.Cmd {
	if m.mode == "filter" {
		if msg.String() == "esc" || msg.String() == "enter" {
			m.lookup.stop()
		}
		switch msg.String() {
		case "ctrl+p", "ctrl+n":
			m.recall(msg.String())
			return nil
		case "esc":
			prev := m.beforeSearch
			m.query, m.filter, m.filteredCollapsed = prev.query, prev.filter, prev.collapsed
			m.notice = ""
			m.restoreNavigation(prev.nav)
		case "enter":
			if err := m.preview(); err != nil {
				return nil
			}
			m.remember(m.query)
			m.mode = ""
			m.input.Blur()
			m.ensureVisible()
			return nil
		}
	}
	if (m.searchWindow() || m.mode == "filter") && m.pickSuggestion(msg.String()) {
		if m.mode == "filter" && m.settings.ui.LiveSearch && msg.String() == "tab" {
			m.historyAt = len(m.history)
			_ = m.preview()
		}
		return nil
	}
	switch msg.String() {
	case "esc":
		m.input.Blur()
		m.mode, m.dialog = "", nil
		m.ensureVisible()
		return nil
	case "enter":
		value, mode := strings.TrimSpace(m.input.Value()), m.mode
		if mode == "command" && (m.suggestionMoved || value == "" || !m.validCommand(value)) {
			if choice, ok := m.currentSuggestion(m.suggestions()); ok && choice.command != "" {
				value = choice.command
			}
		}
		m.input.Blur()
		m.mode = ""
		m.ensureVisible()
		switch mode {
		case "command":
			return m.command(value)
		case "actions", "help":
			return m.executeChoice(mode)
		case "color":
			m.editColor(value)
			return nil
		case "terminal", "editor":
			if value != "" {
				if mode == "editor" && value == launcherName(m.launchers.Editor) || mode == "terminal" && value == launcherName(m.launchers.Terminal) {
					return nil
				}
				tool := customLauncher(value)
				if mode == "editor" {
					m.launchers.Editor = tool
				} else {
					m.launchers.Terminal = tool
				}
			}
			return nil
		case "new-space", "edit-workspace":
			if m.dialog == nil {
				m.dialog = &dialog{}
			}
			m.dialog.space = value
			return m.prompt("workspace-path", m.workspacePath(m.dialog.editRoot))
		case "workspace-path":
			name, old := m.dialog.space, m.dialog.editRoot
			m.dialog = nil
			if old == "" {
				return m.run("Workspace created", func() error { return m.core.CreateWorkspace(name, value) })
			}
			root, err := config.ExpandRoot(value)
			if err != nil {
				m.notifyResult("", err)
				return nil
			}
			save := func() error { return m.core.EditWorkspace(old, name, value) }
			if previous := m.workspacePath(old); previous != root {
				m.confirm("Change workspace path", []string{previous, "→ " + root, m.tr("Old paths will be detached. Files will stay in place.")}, func() tea.Msg { return resultMsg{notice: "Workspace updated", err: save()} })
				return nil
			}
			return m.run("Workspace updated", save)
		}
		return nil
	}
	previous, position := m.input.Value(), m.input.Position()
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	if m.mode == "filter" && m.settings.ui.LiveSearch && previous != m.input.Value() {
		m.historyAt = len(m.history)
		cmd = m.liveSearch(cmd)
	}
	if m.input.Value() != previous || m.input.Position() != position {
		m.suggestionCursor, m.suggestionMoved = 0, false
	}
	return cmd
}
