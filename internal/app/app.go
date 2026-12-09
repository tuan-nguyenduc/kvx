// Package app wires the kvx screens together: it owns the root Bubble Tea
// model, routes keys to the focused pane and turns every Azure call into an
// async command.
package app

import (
	"io"
	"strings"
	"time"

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
}

type screen int

const (
	screenSubscriptions screen = iota
	screenMain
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

	wantSubscription string
	wantVault        string

	screen screen
	focus  pane

	subs    []azure.Subscription
	sub     azure.Subscription
	vaults  []azure.Vault
	vault   azure.Vault
	secrets []azure.SecretMeta

	subList    ui.List
	vaultList  ui.List
	secretList ui.List
	detail     ui.Detail

	theme   ui.Theme
	keys    KeyMap
	help    help.Model
	spinner spinner.Model
	loading int

	width, height            int
	vaultW, secretW, detailW int
	narrow                   bool
	showHelp                 bool

	log      *Logger
	diag     *azure.Diagnosis
	notice   string
	noticeAt time.Time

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
		wantSubscription: o.Subscription,
		wantVault:        o.Vault,
		screen:           screenSubscriptions,
		subList:          ui.NewList("Subscriptions", true),
		vaultList:        ui.NewList("Vaults", true),
		secretList:       ui.NewList("Secrets", true),
		theme:            ui.NewTheme(true),
		keys:             DefaultKeyMap(),
		help:             help.New(),
		spinner:          sp,
		log:              NewLogger(o.Log),
	}
}

// Init starts the first load.
func (m Model) Init() tea.Cmd {
	m.loading++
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
		return m, nil

	case secretValueMsg:
		m.loading--
		if msg.vaultURI != m.vault.URI || msg.value.Name != m.detail.Meta().Name {
			return m, nil
		}
		m.detail.SetValue(msg.value)
		m.detail.ToggleReveal()
		return m, nil

	case errMsg:
		if m.loading > 0 {
			m.loading--
		}
		m.detail.SetLoading(false)
		m.diag = msg.diag
		return m, nil

	case noticeMsg:
		m.notice, m.noticeAt = msg.text, msg.at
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
	items := make([]ui.ListItem, len(m.vaults))
	for i, v := range m.vaults {
		note := v.Location
		if strings.EqualFold(v.PublicNetworkAccess, "Disabled") {
			note = "private · " + v.Location
		}
		items[i] = ui.ListItem{Name: v.Name, Note: note}
	}
	m.vaultList.SetItems(items)
}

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
	v, ok := m.vaultByName(it.Name)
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

// fetchValue loads the selected secret's value if it is not held already.
func (m *Model) fetchValue() tea.Cmd {
	if m.detail.Empty() || m.detail.HasValue() {
		return nil
	}
	m.detail.SetLoading(true)
	m.loading++
	return m.loadSecretValue(m.vault.URI, m.detail.Meta().Name, m.detail.Meta().Version)
}
