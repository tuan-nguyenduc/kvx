package app

import (
	"context"
	"fmt"
	"net"
	"regexp"
	"strings"
	"testing"
	"time"
	"unicode"

	tea "charm.land/bubbletea/v2"

	"github.com/tuan-nguyenduc/kvx/internal/azure"
)

// driver runs a Model without a terminal: it applies messages, executes the
// commands they return and feeds the resulting messages back, so a test can
// follow a whole flow synchronously.
type driver struct {
	t   *testing.T
	m   Model
	log []string // every message type that reached Update, for debugging
}

func newDriver(t *testing.T, o Options) *driver {
	t.Helper()
	if o.Client == nil {
		o.Client = azure.NewFake()
	}
	// Resolve vault hosts to a private IP so diagnoses never depend on DNS.
	o.Classifier = &azure.Classifier{Resolver: privateResolver{}}
	d := &driver{t: t, m: New(o)}
	d.send(tea.WindowSizeMsg{Width: 120, Height: 30})
	d.exec(d.m.Init())
	return d
}

// send applies one message and runs whatever commands it produces.
func (d *driver) send(msg tea.Msg) {
	d.t.Helper()
	d.log = append(d.log, msgName(msg))
	next, cmd := d.m.Update(msg)
	d.m = next.(Model)
	d.exec(cmd)
}

// exec runs a command and feeds its message back. Commands that block (the
// notice and clipboard-clear timers) are abandoned so tests never wait on
// the clock.
func (d *driver) exec(cmd tea.Cmd) {
	d.t.Helper()
	if cmd == nil {
		return
	}
	done := make(chan tea.Msg, 1)
	go func() { done <- cmd() }()

	var msg tea.Msg
	select {
	case msg = <-done:
	case <-time.After(200 * time.Millisecond):
		return // a timer; the real program would deliver it later
	}

	switch msg := msg.(type) {
	case nil:
		return
	case tea.BatchMsg:
		for _, c := range msg {
			d.exec(c)
		}
	case tea.QuitMsg:
		return
	default:
		if isTick(msg) {
			return
		}
		d.send(msg)
	}
}

// key presses a key by name, as the terminal would report it.
func (d *driver) key(s string) {
	d.t.Helper()
	d.send(keyPress(s))
}

func (d *driver) view() string {
	return stripANSI(d.m.View().Content)
}

func (d *driver) assertContains(want ...string) {
	d.t.Helper()
	v := d.view()
	for _, w := range want {
		if !strings.Contains(v, w) {
			d.t.Fatalf("view does not contain %q\n--- view ---\n%s\n--- messages ---\n%v", w, v, d.log)
		}
	}
}

func (d *driver) assertNotContains(unwanted ...string) {
	d.t.Helper()
	v := d.view()
	for _, w := range unwanted {
		if strings.Contains(v, w) {
			d.t.Fatalf("view must not contain %q\n--- view ---\n%s", w, v)
		}
	}
}

// privateResolver pretends every host sits on a private IP inside the VNet.
type privateResolver struct{}

func (privateResolver) LookupIPAddr(_ context.Context, _ string) ([]net.IPAddr, error) {
	return []net.IPAddr{{IP: net.ParseIP("10.0.0.4")}}, nil
}

func isTick(msg tea.Msg) bool {
	switch msg.(type) {
	case expireNoticeMsg, clearClipboardMsg:
		return true
	}
	return strings.Contains(msgName(msg), "TickMsg")
}

func msgName(msg tea.Msg) string { return fmt.Sprintf("%T", msg) }

// keyPress builds the KeyPressMsg a terminal would send for a key name.
func keyPress(s string) tea.KeyPressMsg {
	switch s {
	case "enter":
		return tea.KeyPressMsg{Code: tea.KeyEnter}
	case "tab":
		return tea.KeyPressMsg{Code: tea.KeyTab}
	case "esc":
		return tea.KeyPressMsg{Code: tea.KeyEscape}
	case "up":
		return tea.KeyPressMsg{Code: tea.KeyUp}
	case "down":
		return tea.KeyPressMsg{Code: tea.KeyDown}
	case "ctrl+c":
		return tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}
	default:
		r := []rune(s)
		if len(r) != 1 {
			panic("unsupported key in tests: " + s)
		}
		k := tea.KeyPressMsg{Code: r[0], Text: s}
		if unicode.IsUpper(r[0]) {
			k.Mod = tea.ModShift
			k.ShiftedCode = r[0]
		}
		return k
	}
}

// stripANSI removes styling so assertions match plain text.
func stripANSI(s string) string { return ansiPattern.ReplaceAllString(s, "") }

var ansiPattern = regexp.MustCompile(`\x1b\[[0-9;?]*[a-zA-Z]|\x1b\][^\x07]*\x07|\x1b[()][AB012]`)

// allFakeValues returns every secret value the fake holds, for leak checks.
func allFakeValues(t *testing.T) []string {
	t.Helper()
	ctx := context.Background()
	f := azure.NewFake()
	var out []string
	subs, err := f.ListSubscriptions(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range subs {
		vaults, err := f.ListVaults(ctx, s.ID)
		if err != nil {
			t.Fatal(err)
		}
		for _, v := range vaults {
			secrets, err := f.ListSecrets(ctx, v.URI)
			if err != nil {
				t.Fatal(err)
			}
			for _, sec := range secrets {
				versions, err := f.ListVersions(ctx, v.URI, sec.Name)
				if err != nil {
					t.Fatal(err)
				}
				for _, ver := range versions {
					val, err := f.GetSecret(ctx, v.URI, sec.Name, ver.Version)
					if err != nil {
						t.Fatal(err)
					}
					out = append(out, val.Value)
				}
			}
		}
	}
	if len(out) < 10 {
		t.Fatalf("expected a useful fake data set, got %d values", len(out))
	}
	return out
}
