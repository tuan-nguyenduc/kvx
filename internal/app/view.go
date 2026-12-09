package app

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/tuan-nguyenduc/kvx/internal/azure"

	"github.com/tuan-nguyenduc/kvx/internal/version"
)

// chrome is the space a bordered pane adds around its contents.
const (
	borderW = 2 // left + right border
	padW    = 2 // left + right padding
	borderH = 2 // top + bottom border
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
		// Three panes: vaults get the least, detail the most.
		m.vaultW = clamp(m.width/5, 16, 28)
		m.secretW = clamp(m.width*2/5, 24, 44)
		m.detailW = m.width - m.vaultW - m.secretW
	}

	m.dialog.SetWidth(min(max(m.width-20, 32), 70))
	m.versionList.SetSize(m.detailW-borderW-padW, inner)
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
	case m.mode == modeDialog:
		body = m.dialogBody()
	case m.screen == screenSubscriptions:
		body = m.pane("Subscriptions", m.subList.View(m.theme), true, m.width)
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
		m.vaultList.View(m.theme),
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

// dialogBody centres the modal in the pane area.
func (m Model) dialogBody() string {
	box := m.dialog.View(m.theme)
	return lipgloss.Place(m.width, m.paneHeight(), lipgloss.Center, lipgloss.Center, box)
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
	if m.mode == modeDialog {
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
