// Package app wires the kvx screens together: it owns the root Bubble Tea
// model, routes keys to the focused pane and turns every Azure call into an
// async command.
package app

import (
	"io"
	"strings"
	"time"

	"charm.land/lipgloss/v2"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"

	"github.com/tuan-nguyenduc/kvx/internal/azure"
	"github.com/tuan-nguyenduc/kvx/internal/ui"
)

// Options configure the TUI.
type Options struct {
	Client       azure.Client
	Classifier   *azure.Classifier
	Timeout      time.Duration
	AllowWrite   bool
	Subscription string // ID or name to preselect
	Vault        string // vault name to preselect
	Demo         bool
	// Log receives redacted debug output when --debug is on. Nil disables it.
	Log io.Writer
	// FavoriteVaults are pinned to the top of the vault list.
	FavoriteVaults []string
	// ClipboardClearAfter is how long a copied value stays in the clipboard.
	// Zero disables clearing.
	ClipboardClearAfter time.Duration
	// TermProgram is $TERM_PROGRAM, used to warn when this terminal is known
	// not to support the OSC 52 copy sequence.
	TermProgram string
}

type screen int

const (
	screenSubscriptions screen = iota
	screenMain
)

// mode is what the root model is showing: the normal panes, the version
// history list, or a modal dialog.
type mode int

const (
	modeBrowse mode = iota
	modeHistory
	modeDialog
	// modeValue shows one value across the full terminal width, so it can be
	// selected with the mouse without a wrap or an indent landing inside it.
	modeValue
	// modeSearch lists secrets from every vault in the subscription at once.
	modeSearch
	// modeDeleted lists secrets still recoverable from soft delete.
	modeDeleted
)

type pane int

const (
	paneVaults pane = iota
	paneSecrets
	paneDetail
)

// Model is the root Bubble Tea model.
type Model struct {
	client     azure.Client
	classifier *azure.Classifier
	timeout    time.Duration
	allowWrite bool
	demo       bool
	favorites  []string
	clearAfter time.Duration

	wantSubscription string
	wantVault        string

	screen screen
	focus  pane
	mode   mode

	subs    []azure.Subscription
	sub     azure.Subscription
	vaults  []azure.Vault
	vault   azure.Vault
	secrets []azure.SecretMeta

	subList     ui.List
	vaultList   ui.List
	secretList  ui.List
	versionList ui.List
	searchList  ui.List
	deletedList ui.List
	detail      ui.Detail
	dialog      ui.Dialog
	flow        *writeFlow
	versions    []azure.SecretMeta
	searchHits  []searchHit
	deleted     []azure.DeletedSecret
	// searchUnreadable counts vaults that refused a list call during the
	// last search, shown in the pane title rather than a passing notice.
	searchUnreadable int
	// searchPending counts vaults that have not answered the current search.
	searchPending int
	// wantSecret is selected once its vault's secret list arrives.
	wantSecret string

	theme   ui.Theme
	keys    KeyMap
	help    help.Model
	spinner spinner.Model
	loading int

	width, height            int
	vaultW, secretW, detailW int
	narrow                   bool
	showHelp                 bool

	log *Logger
	// pending is why the in-flight value is being fetched.
	pending fetchIntent
	// clipboardWarn explains why `c` cannot work here, or is empty.
	clipboardWarn string
	diag          *azure.Diagnosis
	notice        string
	noticeAt      time.Time
	noticeWarn    bool

	quitting bool
}

var _ tea.Model = Model{}

// New builds the root model.
func New(o Options) Model {
	if o.Timeout <= 0 {
		o.Timeout = 15 * time.Second
	}
	if o.Classifier == nil {
		o.Classifier = azure.NewClassifier()
	}
	sp := spinner.New()
	sp.Spinner = spinner.Dot

	return Model{
		client:           o.Client,
		classifier:       o.Classifier,
		timeout:          o.Timeout,
		allowWrite:       o.AllowWrite,
		demo:             o.Demo,
		favorites:        o.FavoriteVaults,
		clearAfter:       o.ClipboardClearAfter,
		wantSubscription: o.Subscription,
		wantVault:        o.Vault,
		screen:           screenSubscriptions,
		subList:          ui.NewList("Subscriptions", true),
		vaultList:        ui.NewList("Vaults", true),
		secretList:       ui.NewList("Secrets", true),
		versionList:      ui.NewList("Versions", false),
		searchList:       ui.NewList("All secrets", true),
		deletedList:      ui.NewList("Deleted", true),
		theme:            ui.NewTheme(true),
		keys:             DefaultKeyMap(),
		help:             help.New(),
		spinner:          sp,
		log:              NewLogger(o.Log),
		clipboardWarn:    clipboardWarning(o.TermProgram),
		// Init always starts a subscription load, and Init cannot mutate the
		// model (it returns only a Cmd), so the first load is counted here.
		loading: 1,
	}
}

// Init starts the first load. It cannot change the model, so the in-flight
// count for this load is set in New.
func (m Model) Init() tea.Cmd {
	return tea.Batch(m.spinner.Tick, tea.RequestBackgroundColor, m.loadSubscriptions())
}

// Update routes messages to the focused pane and handles async results.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if _, isTick := msg.(spinner.TickMsg); !isTick {
		m.log.msg(msg)
	}

	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.narrow = msg.Width < 100
		m.layout()
		return m, nil

	case tea.BackgroundColorMsg:
		m.theme = ui.NewTheme(msg.IsDark())
		return m, nil

	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd

	case tea.KeyPressMsg:
		return m.handleKey(msg)

	case subsLoadedMsg:
		return m.onSubsLoaded(msg)

	case vaultsLoadedMsg:
		m.loading--
		m.vaults = msg.vaults
		m.setVaultItems()
		m.layout() // the vault pane is sized from the names it now holds
		if m.wantVault != "" && m.vaultList.SelectName(m.wantVault) {
			m.wantVault = ""
			return m, m.openSelectedVault()
		}
		return m, nil

	case secretsLoadedMsg:
		m.loading--
		if msg.vaultURI != m.vault.URI {
			return m, nil // a stale response for a vault we have left
		}
		m.secrets = msg.secrets
		m.setSecretItems()
		if m.focus == paneSecrets || m.focus == paneDetail {
			// The list is already focused: show whatever it highlights.
			m.showSelectedSecret()
		}
		if m.wantSecret != "" {
			// Arrived here from a search result: land on that secret.
			m.secretList.SelectName(m.wantSecret)
			m.wantSecret = ""
			m.showSelectedSecret()
		}
		return m, nil

	case deletedLoadedMsg:
		m.loading--
		if msg.vaultURI != m.vault.URI {
			return m, nil
		}
		m.deleted = msg.deleted
		m.setDeletedItems()
		m.mode = modeDeleted
		m.layout()
		if len(m.deleted) == 0 {
			m.mode = modeBrowse
			return m, notice("Nothing is recoverable in " + m.vault.Name + ".")
		}
		return m, nil

	case rawValueDoneMsg:
		// Back from the raw dump: re-mask and show the panes again.
		m.detail.Mask()
		m.mode = modeBrowse
		m.layout()
		return m, nil

	case vaultSearchedMsg:
		if m.mode != modeSearch {
			return m, nil // the search was closed before this vault answered
		}
		m.addSearchResult(msg)
		return m, nil

	case secretValueMsg:
		m.loading--
		if msg.vaultURI != m.vault.URI || msg.value.Name != m.detail.Meta().Name {
			return m, nil
		}
		m.detail.SetValue(msg.value)
		switch m.pending {
		case fetchReveal:
			m.revealValue()
		case fetchWide:
			m.mode = modeValue
			m.layout()
		case fetchCopy, fetchNone:
			// Hold it masked: the user asked to copy, not to display.
		case fetchPrint:
			m.pending = fetchNone
			return m, m.printValue()
		}
		m.pending = fetchNone
		return m, nil

	case versionsLoadedMsg:
		m.loading--
		if msg.vaultURI != m.vault.URI || msg.name != m.detail.Meta().Name {
			return m, nil
		}
		m.versions = msg.versions
		m.setVersionItems()
		m.mode = modeHistory
		m.layout()
		return m, nil

	case writeDoneMsg:
		m.loading--
		if msg.vaultURI != m.vault.URI {
			return m, nil
		}
		// Re-read the vault so the list shows what Azure now holds.
		m.detail.Clear()
		m.loading++
		return m, tea.Batch(notice(msg.what), m.loadSecrets(msg.vaultURI))

	case errMsg:
		if m.loading > 0 {
			m.loading--
		}
		m.detail.SetLoading(false)
		m.diag = msg.diag
		return m, nil

	case noticeMsg:
		m.notice, m.noticeAt, m.noticeWarn = msg.text, msg.at, msg.warn
		return m, nil

	case expireNoticeMsg:
		if m.noticeAt.Equal(msg.at) {
			m.notice = ""
		}
		return m, nil

	case clearClipboardMsg:
		return m, tea.SetClipboard("")
	}
	return m, nil
}

func (m Model) onSubsLoaded(msg subsLoadedMsg) (tea.Model, tea.Cmd) {
	m.loading--
	m.subs = msg.subs
	if len(m.subs) == 0 {
		m.diag = &azure.Diagnosis{
			Class:   azure.ErrForbidden,
			Message: "No subscriptions are visible to this identity.",
			Hint:    "Check that you are signed in to the right tenant: `az login --tenant <id>`.",
		}
		return m, nil
	}

	items := make([]ui.ListItem, len(m.subs))
	for i, s := range m.subs {
		items[i] = ui.ListItem{Name: s.Name, Note: s.ID}
	}
	m.subList.SetItems(items)

	if pick, ok := pickSubscription(m.subs, m.wantSubscription); ok {
		return m.selectSubscription(pick)
	}
	if len(m.subs) == 1 {
		return m.selectSubscription(m.subs[0])
	}
	m.screen = screenSubscriptions
	return m, nil
}

// pickSubscription resolves a subscription by ID or (case-insensitive) name.
func pickSubscription(subs []azure.Subscription, want string) (azure.Subscription, bool) {
	if want == "" {
		return azure.Subscription{}, false
	}
	for _, s := range subs {
		if s.ID == want || strings.EqualFold(s.Name, want) {
			return s, true
		}
	}
	return azure.Subscription{}, false
}

func (m Model) selectSubscription(s azure.Subscription) (tea.Model, tea.Cmd) {
	m.sub = s
	m.screen = screenMain
	m.focus = paneVaults
	m.vaults, m.secrets = nil, nil
	m.vault = azure.Vault{}
	m.vaultList.Reset()
	m.secretList.Reset()
	m.secretList.SetItems(nil)
	m.detail.Clear()
	m.detail.SetMeta(azure.SecretMeta{})
	m.loading++
	m.layout()
	return m, m.loadVaults(s.ID)
}

func (m *Model) setVaultItems() {
	// Favourites first, in the order the config lists them, then the rest.
	ordered := make([]azure.Vault, 0, len(m.vaults))
	for _, fav := range m.favorites {
		for _, v := range m.vaults {
			if strings.EqualFold(v.Name, fav) {
				ordered = append(ordered, v)
			}
		}
	}
	for _, v := range m.vaults {
		if !m.isFavorite(v.Name) {
			ordered = append(ordered, v)
		}
	}

	items := make([]ui.ListItem, len(ordered))
	for i, v := range ordered {
		// Only the network stance earns space here: the vault pane is narrow
		// and "private" is what matters when the portal can't reach a vault.
		note := ""
		if strings.EqualFold(v.PublicNetworkAccess, "Disabled") {
			note = "private"
		}
		name := v.Name
		if m.isFavorite(v.Name) {
			name = "★ " + v.Name
		}
		items[i] = ui.ListItem{Name: name, Note: note}
	}
	m.vaultList.SetItems(items)
}

// isFavorite reports whether a vault is pinned in the config.
func (m Model) isFavorite(name string) bool {
	for _, f := range m.favorites {
		if strings.EqualFold(f, name) {
			return true
		}
	}
	return false
}

func (m *Model) setVersionItems() {
	items := make([]ui.ListItem, len(m.versions))
	for i, v := range m.versions {
		note := ""
		if v.Updated != nil {
			note = v.Updated.Format("2006-01-02")
		}
		if i == 0 {
			note += " · current"
		}
		items[i] = ui.ListItem{Name: shortVersion(v.Version), Note: note, Status: ui.ExpiryStatus(v)}
	}
	m.versionList.SetItems(items)
}

// versionByRow maps a history row back to its metadata.
func (m Model) versionByRow(row string) (azure.SecretMeta, bool) {
	for _, v := range m.versions {
		if shortVersion(v.Version) == row {
			return v, true
		}
	}
	return azure.SecretMeta{}, false
}

// vaultName strips the favourite marker from a list row.
func vaultName(row string) string { return strings.TrimPrefix(row, "★ ") }

func (m *Model) setSecretItems() {
	items := make([]ui.ListItem, len(m.secrets))
	for i, s := range m.secrets {
		items[i] = ui.ListItem{Name: s.Name, Note: ui.ExpiryNote(s), Status: ui.ExpiryStatus(s)}
	}
	m.secretList.SetItems(items)
}

// vaultByName finds a vault in the loaded list.
func (m Model) vaultByName(name string) (azure.Vault, bool) {
	for _, v := range m.vaults {
		if v.Name == name {
			return v, true
		}
	}
	return azure.Vault{}, false
}

// secretByName finds secret metadata in the loaded list.
func (m Model) secretByName(name string) (azure.SecretMeta, bool) {
	for _, s := range m.secrets {
		if s.Name == name {
			return s, true
		}
	}
	return azure.SecretMeta{}, false
}

// openSelectedVault loads the secrets of the highlighted vault.
func (m *Model) openSelectedVault() tea.Cmd {
	it, ok := m.vaultList.Selected()
	if !ok {
		return nil
	}
	v, ok := m.vaultByName(vaultName(it.Name))
	if !ok || v.URI == m.vault.URI {
		return nil
	}
	m.vault = v
	m.secrets = nil
	m.secretList.Reset()
	m.secretList.SetItems(nil)
	m.detail.Clear() // leaving a vault must drop any held value
	m.detail.SetMeta(azure.SecretMeta{})
	m.diag = nil
	m.loading++
	return m.loadSecrets(v.URI)
}

// showSelectedSecret moves the detail pane to the highlighted secret. The
// value is not fetched until the user asks to reveal or copy it.
func (m *Model) showSelectedSecret() {
	it, ok := m.secretList.Selected()
	if !ok {
		m.detail.Clear()
		m.detail.SetMeta(azure.SecretMeta{})
		return
	}
	if meta, ok := m.secretByName(it.Name); ok && meta.Name != m.detail.Meta().Name {
		m.detail.SetMeta(meta) // SetMeta clears any previously held value
	}
}

// fetchIntent records why a value is being loaded, so the arrival can do what
// the keypress meant: reveal it, show it full width, or just hold it for a
// copy without putting it on screen.
type fetchIntent int

const (
	fetchNone fetchIntent = iota
	fetchReveal
	fetchWide
	fetchCopy
	fetchPrint
)

// fetchValue loads the selected secret's value if it is not held already.
func (m *Model) fetchValue(why fetchIntent) tea.Cmd {
	if m.detail.Empty() || m.detail.HasValue() {
		return nil
	}
	m.pending = why
	m.detail.SetLoading(true)
	m.loading++
	return m.loadSecretValue(m.vault.URI, m.detail.Meta().Name, m.detail.Meta().Version)
}

// valueFitsDetailPane reports whether the held value renders on a single line
// inside the detail pane. The pane shows the value in a labelled column, so
// the usable width is the pane minus that label.
func (m Model) valueFitsDetailPane() bool {
	value, ok := m.detail.Value()
	if !ok {
		return true
	}
	usable := m.detailW - borderW - padW - detailLabelW
	return usable > 0 && lipgloss.Width(value) <= usable
}

// revealValue shows the value where it can be selected cleanly: in the detail
// pane when it fits on one line, full width when it does not. A wrapped value
// cannot be copied by hand, so it is never shown wrapped.
func (m *Model) revealValue() {
	if m.valueFitsDetailPane() {
		m.detail.ToggleReveal()
		return
	}
	m.detail.Mask()
	m.mode = modeValue
	m.layout()
}
