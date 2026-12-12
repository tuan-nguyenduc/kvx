package azure

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"testing"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore"
)

// stubResolver returns fixed addresses (or an error) for any host.
type stubResolver struct {
	addrs []net.IPAddr
	err   error
}

func (s stubResolver) LookupIPAddr(context.Context, string) ([]net.IPAddr, error) {
	return s.addrs, s.err
}

func ips(list ...string) []net.IPAddr {
	out := make([]net.IPAddr, 0, len(list))
	for _, s := range list {
		out = append(out, net.IPAddr{IP: net.ParseIP(s)})
	}
	return out
}

// respErr fabricates an SDK error carrying an HTTP status.
func respErr(status int, body string) error {
	return &azcore.ResponseError{
		StatusCode:  status,
		ErrorCode:   body,
		RawResponse: &http.Response{StatusCode: status},
	}
}

const vaultURI = "https://kv-app-dev.vault.azure.net/"

func TestClassify(t *testing.T) {
	privateDNS := stubResolver{addrs: ips("10.1.2.4")}
	publicDNS := stubResolver{addrs: ips("20.50.1.1")}
	noDNS := stubResolver{err: &net.DNSError{Err: "no such host", IsNotFound: true}}

	tests := []struct {
		name     string
		resolver Resolver
		vault    string
		err      error
		want     error
	}{
		{"nil error", privateDNS, vaultURI, nil, nil},
		{"credential chain", privateDNS, "", errors.New("DefaultAzureCredential: failed to acquire a token"), ErrAuth},
		{"401", privateDNS, vaultURI, respErr(401, "Unauthorized"), ErrAuth},
		{"403 rbac inside vnet", privateDNS, vaultURI, respErr(403, "Forbidden"), ErrForbidden},
		{"403 from public ip", publicDNS, vaultURI, respErr(403, "Forbidden"), ErrPrivateEndpoint},
		{"403 ForbiddenByConnection", privateDNS, vaultURI, respErr(403, "ForbiddenByConnection"), ErrPrivateEndpoint},
		{"404", privateDNS, vaultURI, respErr(404, "SecretNotFound"), ErrNotFound},
		{"409 deleted name", privateDNS, vaultURI, respErr(409, "ObjectIsDeletedButRecoverable"), ErrConflict},
		{"sentinel not found", privateDNS, vaultURI, ErrNotFound, ErrNotFound},
		{"timeout", privateDNS, vaultURI, context.DeadlineExceeded, ErrNetwork},
		{"connection refused", privateDNS, vaultURI, errors.New("dial tcp 10.1.2.4:443: connect: connection refused"), ErrNetwork},
		{"dns failure", noDNS, vaultURI, errors.New("dial tcp: lookup kv-app-dev.vault.azure.net: no such host"), ErrNetwork},
		{"timeout from public ip", publicDNS, vaultURI, context.DeadlineExceeded, ErrPrivateEndpoint},
		{"control plane timeout", privateDNS, "", context.DeadlineExceeded, ErrNetwork},
		{"anything else", privateDNS, vaultURI, errors.New("something odd\nwith detail"), ErrUnknown},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			c := &Classifier{Resolver: tc.resolver}
			d := c.Classify(context.Background(), tc.vault, tc.err)
			if tc.want == nil {
				if d != nil {
					t.Fatalf("want nil diagnosis, got %+v", d)
				}
				return
			}
			if d == nil {
				t.Fatal("want diagnosis, got nil")
			}
			if !errors.Is(d, tc.want) {
				t.Fatalf("class = %v, want %v (message: %s)", d.Class, tc.want, d.Message)
			}
			if d.Message == "" {
				t.Error("message must not be empty")
			}
			if strings.Contains(d.Message, "\n") {
				t.Errorf("message must be a single line: %q", d.Message)
			}
		})
	}
}

func TestClassifyConflictPointsAtRecovery(t *testing.T) {
	c := &Classifier{Resolver: stubResolver{addrs: ips("10.0.0.4")}}
	d := c.Classify(context.Background(), vaultURI, respErr(409, "ObjectIsDeletedButRecoverable"))
	if !strings.Contains(d.Hint, "D to recover") {
		t.Fatalf("a 409 should point at recovery, got %q", d.Hint)
	}
	if strings.Contains(d.Message, "unexpected") {
		t.Fatalf("a 409 is a known case, not an unknown one: %q", d.Message)
	}
}

func TestClassifyPrivateEndpointMentionsDNSZone(t *testing.T) {
	c := &Classifier{Resolver: stubResolver{addrs: ips("20.50.1.1")}}
	d := c.Classify(context.Background(), vaultURI, respErr(403, "Forbidden"))
	if !strings.Contains(d.Hint, "privatelink.vaultcore.azure.net") {
		t.Fatalf("hint should name the private DNS zone, got %q", d.Hint)
	}
	if !strings.Contains(d.Message, "kv-app-dev.vault.azure.net") {
		t.Fatalf("message should name the host, got %q", d.Message)
	}
}

func TestVaultHost(t *testing.T) {
	for in, want := range map[string]string{
		vaultURI:                            "kv-app-dev.vault.azure.net",
		"https://kv-shared.vault.azure.net": "kv-shared.vault.azure.net",
		"kv-bare.vault.azure.net":           "kv-bare.vault.azure.net",
		"":                                  "",
	} {
		if got := VaultHost(in); got != want {
			t.Errorf("VaultHost(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestDiagnosisIsNotAnErrorDump(t *testing.T) {
	c := &Classifier{Resolver: stubResolver{addrs: ips("10.0.0.5")}}
	raw := fmt.Errorf("GET https://kv.vault.azure.net/secrets\nRESPONSE 403\nvalue: hunter2")
	d := c.Classify(context.Background(), vaultURI, raw)
	if strings.Contains(d.Message, "hunter2") || strings.Contains(d.Hint, "hunter2") {
		t.Fatal("user-facing text must not echo the raw error body")
	}
}
