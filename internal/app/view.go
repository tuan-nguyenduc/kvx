package app

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/tuan-nguyenduc/kvx/internal/ui"

	"github.com/tuan-nguyenduc/kvx/internal/azure"

	"github.com/tuan-nguyenduc/kvx/internal/version"
)

// chrome is the space a bordered pane adds around its contents.
const (
	borderW = 2 // left + right border
	padW    = 2 // left + right padding
	borderH = 2 // top + bottom border
	// detailLabelW is the label column the detail pane puts before a value.
	detailLabelW = 9
)

// layout recomputes pane sizes for the current terminal size. Below 100
// columns only the focused pane is shown.
func (m *Model) layout() {
	if m.width == 0 || m.height == 0 {
		return
	}
	// Pane contents sit below the pane title, inside the border.
	inner := m.paneHeight() - borderH - 1
	if inner < 3 {
		inner = 3
	}

	if m.narrow {
		m.vaultW, m.secretW, m.detailW = m.width, m.width, m.width
	} else {
		// Size the vault pane to the names it actually holds: real vault
		// names run well past the 28 columns that fit a demo fixture.
		widest := 0
		for _, it := range m.vaultList.Items() {
			widest = max(widest, len([]rune(it.Name))+2+borderW+padW) // cursor plus chrome
		}
		m.vaultW = clamp(widest, 16, m.width/4)
		m.secretW = clamp(m.width*2/5, 24, 48)
		m.detailW = m.width - m.vaultW - m.secretW
	}

	m.dialog.SetWidth(min(max(m.width-20, 32), 70))
	m.versionList.SetSize(m.detailW-borderW-padW, inner)
	m.searchList.SetSize(m.width-borderW-padW, inner)
	m.deletedList.SetSize(m.width-borderW-padW, inner)
	m.subList.SetSize(m.width-borderW-padW, inner)
	m.vaultList.SetSize(m.vaultW-borderW-padW, inner)
	m.secretList.SetSize(m.secretW-borderW-padW, inner)
	m.detail.SetSize(m.detailW-borderW-padW, inner)
}

func clamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// View renders the whole screen.
func (m Model) View() tea.View {
	if m.quitting {
		return tea.NewView("")
	}
	if m.width == 0 {
		return m.view("starting…")
	}

	var body string
	switch {
	case m.mode == modeSearch:
		body = m.pane(m.searchTitle(), m.searchBody(), true, m.width)
	case m.mode == modeDeleted:
		body = m.pane(
			fmt.Sprintf("Recoverable in %s (%d)", m.vault.Name, m.deletedList.Total()),
			m.deletedList.View(m.theme), true, m.width,
		)
	case m.mode == modeValue:
		body = m.wideValueBody()
	case m.mode == modeDialog:
		body = m.dialogBody()
	case m.screen == screenSubscriptions:
		body = m.pane("Subscriptions", m.subscriptionsBody(), true, m.width)
	default:
		body = m.mainBody()
	}

	return m.view(strings.Join([]string{m.header(), body, m.status(), m.helpLine()}, "\n"))
}

// view wraps content in a full-screen alt-screen view.
func (m Model) view(content string) tea.View {
	v := tea.NewView(content)
	v.AltScreen = true
	v.WindowTitle = "kvx"
	return v
}

func (m Model) mainBody() string {
	vaults := m.pane(
		fmt.Sprintf("Vaults (%d)", m.vaultList.Total()),
		m.vaultsBody(),
		m.focus == paneVaults,
		m.vaultW,
	)
	secrets := m.pane(
		fmt.Sprintf("Secrets (%d)", m.secretList.Total()),
		m.secretsBody(),
		m.focus == paneSecrets,
		m.secretW,
	)
	right := m.pane("Detail", m.detail.View(m.theme, m.spinner.View()), m.focus == paneDetail, m.detailW)
	if m.mode == modeHistory {
		right = m.pane(
			fmt.Sprintf("History of %s (%d)", m.detail.Meta().Name, m.versionList.Total()),
			m.versionList.View(m.theme),
			true,
			m.detailW,
		)
	}
	detail := right

	if m.narrow {
		switch m.focus {
		case paneVaults:
			return vaults
		case paneSecrets:
			return secrets
		case paneDetail:
			return detail
		}
	}
	return lipgloss.JoinHorizontal(lipgloss.Top, vaults, secrets, detail)
}

// wideValueBody shows one value across the whole terminal, unindented, so a
// mouse selection yields exactly the value. Most secrets then fit on a single
// line, which matters where OSC 52 copy is unavailable (browser Bastion).
func (m Model) wideValueBody() string {
	meta := m.detail.Meta()
	value, ok := m.detail.Value()
	if !ok {
		return m.theme.Dim.Render("No value loaded.")
	}

	head := m.theme.PaneTitle.Render(ui.Sanitize(meta.Name)) +
		m.theme.Dim.Render("  version "+shortVersion(meta.Version)+"  ·  vault "+ui.Sanitize(m.vault.Name))
	// Never write a value to the terminal unescaped: an escape sequence in it
	// would be a command, not text. Escaping can make it longer, so measure
	// the escaped form when deciding whether it still wraps.
	safe := ui.Sanitize(value)

	// p only earns a mention when the value still wraps here: below that it
	// is noise, and a wrapped value is the only case selection cannot handle.
	hintText := "Select the value to copy it · any key returns"
	switch {
	case ui.HasControl(value):
		hintText = "Contains control characters, shown escaped — what you select is not the stored value"
	case m.width > 0 && lipgloss.Width(safe) > m.width:
		hintText = "Too wide to show on one line · p prints it unwrapped so it can be copied · any key returns"
	}
	hint := m.theme.Dim.Render(hintText)

	body := safe
	if m.width > 0 {
		body = lipgloss.NewStyle().Width(m.width).Render(safe)
	}
	lines := []string{head, "", body, "", hint}
	return lipgloss.NewStyle().Height(m.paneHeight()).Render(strings.Join(lines, "\n"))
}

// dialogBody centres the modal in the pane area.
func (m Model) dialogBody() string {
	box := m.dialog.View(m.theme)
	return lipgloss.Place(m.width, m.paneHeight(), lipgloss.Center, lipgloss.Center, box)
}

// searchTitle names the scope of a search and flags vaults that refused,
// which is a standing fact about your roles, not a passing notice.
func (m Model) searchTitle() string {
	title := fmt.Sprintf("All secrets in %s (%d)", m.sub.Name, m.searchList.Total())
	if m.searchPending > 0 {
		// Results are usable while slow vaults are still answering.
		title += fmt.Sprintf(" %s %d vault(s) still answering", m.spinner.View(), m.searchPending)
	}
	if m.searchUnreadable > 0 {
		title += fmt.Sprintf(" · %d could not be listed", m.searchUnreadable)
	}
	return title
}

// searchBody shows whatever has arrived so far; an empty list only means
// "nothing yet" while vaults are still answering.
func (m Model) searchBody() string {
	if m.searchList.Total() == 0 && m.searchPending > 0 {
		return m.spinner.View() + " searching…"
	}
	return m.searchList.View(m.theme)
}

// vaultsBody shows a spinner while the vault list is still loading.
func (m Model) vaultsBody() string {
	if m.loading > 0 && m.vaultList.Total() == 0 {
		return m.spinner.View() + " loading…"
	}
	return m.vaultList.View(m.theme)
}

// subscriptionsBody shows a spinner while the first call is in flight, so
// startup is not a blank box that suddenly fills.
func (m Model) subscriptionsBody() string {
	if m.loading > 0 && m.subList.Total() == 0 {
		return m.spinner.View() + " loading subscriptions…"
	}
	return m.subList.View(m.theme)
}

func (m Model) secretsBody() string {
	if m.vault.URI == "" {
		return m.theme.Dim.Render("Pick a vault.")
	}
	if m.loading > 0 && m.secretList.Total() == 0 {
		return m.spinner.View() + " loading secrets…"
	}
	return m.secretList.View(m.theme)
}

// pane draws a titled box of exactly width columns, so the three panes line
// up and no row wraps onto a second line.
func (m Model) pane(title, body string, focused bool, width int) string {
	style := m.theme.Pane
	if focused {
		style = m.theme.PaneFocus
	}
	// lipgloss Width and Height are totals: they include the border and the
	// padding, so the text area is width-borderW-padW columns wide.
	head := truncate(m.theme.PaneTitle.Render(title), max(width-borderW-padW, 1))
	inner := lipgloss.JoinVertical(lipgloss.Left, head, body)
	return style.Width(max(width, 1)).Height(m.paneHeight()).Render(inner)
}

// paneHeight is the total height of a pane box, border included: the screen
// minus the header, status and help lines.
func (m Model) paneHeight() int {
	h := m.height - 3
	if h < 6 {
		h = 6
	}
	return h
}

func (m Model) header() string {
	left := m.theme.Title.Render("kvx " + version.Version)
	right := ""
	if m.sub.Name != "" {
		right = "sub: " + m.sub.Name
	}
	if m.demo {
		right = "DEMO · " + right
	}
	if m.allowWrite {
		right += " · write enabled"
	}
	right = m.theme.Subtle.Render(right)

	gap := m.width - lipgloss.Width(left) - lipgloss.Width(right)
	if gap < 1 {
		gap = 1
	}
	return left + strings.Repeat(" ", gap) + right
}

// status renders a diagnosis, a notice, or the current vault — in that order
// of priority. It never shows a secret value.
func (m Model) status() string {
	switch {
	case m.diag != nil:
		s := m.theme.Error.Render("✗ " + m.diag.Message)
		if m.diag.Hint != "" {
			s += " " + m.theme.Subtle.Render(m.diag.Hint)
		}
		return truncate(s, m.width)
	case m.notice != "" && m.noticeWarn:
		return truncate(m.theme.Warn.Render("! "+m.notice), m.width)
	case m.notice != "":
		return truncate(m.theme.Ok.Render("✓ "+m.notice), m.width)
	case m.loading > 0:
		return m.theme.Subtle.Render(m.spinner.View() + " loading…")
	case m.vault.Name != "":
		return m.theme.Subtle.Render(m.vault.Name + " · " + azureHost(m.vault.URI))
	default:
		return ""
	}
}

func (m Model) helpLine() string {
	if m.showHelp {
		return m.help.FullHelpView(m.keys.FullHelp())
	}
	if m.mode == modeHistory {
		return m.theme.Subtle.Render("↑↓ move  enter view version  H/esc back  q quit")
	}
	if m.mode == modeSearch {
		return m.theme.Subtle.Render("type to filter  ↑↓ move  enter open secret  esc back")
	}
	if m.mode == modeDeleted {
		return m.theme.Subtle.Render("↑↓ move  enter recover  D/esc back  q quit")
	}
	if m.mode == modeDialog || m.mode == modeValue {
		return ""
	}
	if m.screen == screenSubscriptions {
		return m.theme.Subtle.Render("↑↓ move  enter select  / filter  q quit")
	}
	return m.help.ShortHelpView(m.keys.ShortHelp())
}

// azureHost shortens a vault URI to its hostname for the status bar.
func azureHost(uri string) string { return azure.VaultHost(uri) }

func truncate(s string, w int) string {
	if w <= 0 || lipgloss.Width(s) <= w {
		return s
	}
	return ansi.Truncate(s, w, "…")
}
