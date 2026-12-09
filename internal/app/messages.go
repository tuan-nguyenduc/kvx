package app

import (
	"context"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/tuan-nguyenduc/kvx/internal/azure"
)

type (
	subsLoadedMsg    struct{ subs []azure.Subscription }
	vaultsLoadedMsg  struct{ vaults []azure.Vault }
	secretsLoadedMsg struct {
		vaultURI string
		secrets  []azure.SecretMeta
	}
	secretValueMsg struct {
		vaultURI string
		value    azure.SecretValue
	}
	versionsLoadedMsg struct {
		vaultURI string
		name     string
		versions []azure.SecretMeta
	}
	// writeDoneMsg reports a completed write. what is a human sentence; it
	// never contains the value that was written.
	writeDoneMsg struct {
		vaultURI string
		name     string
		what     string
	}
	// errMsg carries a classified failure. It never holds a secret value.
	errMsg struct{ diag *azure.Diagnosis }
	// noticeMsg shows a transient line in the status bar. warn marks it as a
	// caution rather than a confirmation.
	noticeMsg struct {
		text string
		at   time.Time
		warn bool
	}
	// expireNoticeMsg clears a notice raised at the given time.
	expireNoticeMsg struct{ at time.Time }
	// clearClipboardMsg asks the terminal to empty the clipboard.
	clearClipboardMsg struct{}
)

// run executes an Azure call with a timeout and classifies any failure.
// vaultURI may be empty for control-plane calls; it is used for diagnosis.
func (m Model) run(vaultURI string, f func(context.Context) (tea.Msg, error)) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), m.timeout)
		defer cancel()
		msg, err := f(ctx)
		if err != nil {
			return errMsg{diag: m.classifier.Classify(context.Background(), vaultURI, err)}
		}
		return msg
	}
}

func (m Model) loadSubscriptions() tea.Cmd {
	return m.run("", func(ctx context.Context) (tea.Msg, error) {
		subs, err := m.client.ListSubscriptions(ctx)
		return subsLoadedMsg{subs: subs}, err
	})
}

func (m Model) loadVaults(subscriptionID string) tea.Cmd {
	return m.run("", func(ctx context.Context) (tea.Msg, error) {
		vaults, err := m.client.ListVaults(ctx, subscriptionID)
		return vaultsLoadedMsg{vaults: vaults}, err
	})
}

func (m Model) loadSecrets(vaultURI string) tea.Cmd {
	return m.run(vaultURI, func(ctx context.Context) (tea.Msg, error) {
		secrets, err := m.client.ListSecrets(ctx, vaultURI)
		return secretsLoadedMsg{vaultURI: vaultURI, secrets: secrets}, err
	})
}

func (m Model) loadSecretValue(vaultURI, name, version string) tea.Cmd {
	return m.run(vaultURI, func(ctx context.Context) (tea.Msg, error) {
		v, err := m.client.GetSecret(ctx, vaultURI, name, version)
		return secretValueMsg{vaultURI: vaultURI, value: v}, err
	})
}

func (m Model) loadVersions(vaultURI, name string) tea.Cmd {
	return m.run(vaultURI, func(ctx context.Context) (tea.Msg, error) {
		vs, err := m.client.ListVersions(ctx, vaultURI, name)
		return versionsLoadedMsg{vaultURI: vaultURI, name: name, versions: vs}, err
	})
}

// notice shows text in the status bar and schedules its removal.
func notice(text string) tea.Cmd { return noticeAt(text, false) }

// warnNotice shows a caution: something did not work as the key implies.
func warnNotice(text string) tea.Cmd { return noticeAt(text, true) }

func noticeAt(text string, warn bool) tea.Cmd {
	at := time.Now()
	return tea.Batch(
		func() tea.Msg { return noticeMsg{text: text, at: at, warn: warn} },
		tea.Tick(6*time.Second, func(time.Time) tea.Msg { return expireNoticeMsg{at: at} }),
	)
}
