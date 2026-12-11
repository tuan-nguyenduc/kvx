package azure

import (
	"context"
	"errors"
	"net"
	"net/http"
	"strings"
	"testing"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore"
)

func runDoctor(t *testing.T, client Client, resolver Resolver, vault string) []Check {
	t.Helper()
	d := Doctor{Client: client, Classifier: &Classifier{Resolver: resolver}}
	return d.Run(context.Background(), vault)
}

func checkByName(t *testing.T, checks []Check, name string) Check {
	t.Helper()
	for _, c := range checks {
		if c.Name == name {
			return c
		}
	}
	t.Fatalf("no check named %q in %+v", name, checks)
	return Check{}
}

func TestDoctorHappyPathInsideVNet(t *testing.T) {
	checks := runDoctor(t, NewFake(), stubResolver{addrs: ips("10.1.2.4")}, "kv-app-stg")
	for _, c := range checks {
		if c.Status != CheckPass {
			t.Fatalf("check %q = %s (%s)", c.Name, c.Status, c.Detail)
		}
	}
	if !strings.Contains(checkByName(t, checks, "Find vault").Detail, "contoso-staging") {
		t.Errorf("the report should name the subscription: %+v", checks[1])
	}
	if !strings.Contains(checkByName(t, checks, "DNS").Detail, "10.1.2.4") {
		t.Errorf("the report should show the resolved address")
	}
}

func TestDoctorCatchesPrivateVaultSeenFromOutside(t *testing.T) {
	checks := runDoctor(t, NewFake(), stubResolver{addrs: ips("20.50.1.1")}, "kv-app-stg")
	c := checkByName(t, checks, "Private endpoint")
	if c.Status != CheckFail {
		t.Fatalf("a private-only vault on a public IP must fail, got %s", c.Status)
	}
	if !strings.Contains(c.Hint, "privatelink.vaultcore.azure.net") {
		t.Errorf("hint should name the DNS zone, got %q", c.Hint)
	}
}

func TestDoctorWarnsWhenPublicVaultResolvesPrivately(t *testing.T) {
	// kv-app-dev allows public access.
	checks := runDoctor(t, NewFake(), stubResolver{addrs: ips("10.0.0.9")}, "kv-app-dev")
	if c := checkByName(t, checks, "Private endpoint"); c.Status != CheckWarn {
		t.Fatalf("got %s: %s", c.Status, c.Detail)
	}
}

func TestDoctorUnknownVault(t *testing.T) {
	checks := runDoctor(t, NewFake(), stubResolver{addrs: ips("10.0.0.1")}, "kv-does-not-exist")
	if c := checkByName(t, checks, "Find vault"); c.Status != CheckFail {
		t.Fatalf("got %s", c.Status)
	}
	for _, name := range []string{"DNS", "Private endpoint", "List secrets"} {
		if c := checkByName(t, checks, name); c.Status != CheckSkip {
			t.Errorf("%s should be skipped after the failure, got %s", name, c.Status)
		}
	}
}

func TestDoctorVaultNameIsCaseInsensitive(t *testing.T) {
	checks := runDoctor(t, NewFake(), stubResolver{addrs: ips("10.0.0.1")}, "KV-APP-STG")
	if c := checkByName(t, checks, "Find vault"); c.Status != CheckPass {
		t.Fatalf("got %s: %s", c.Status, c.Detail)
	}
}

func TestDoctorDNSFailure(t *testing.T) {
	checks := runDoctor(t, NewFake(), stubResolver{err: &net.DNSError{Err: "no such host"}}, "kv-app-stg")
	c := checkByName(t, checks, "DNS")
	if c.Status != CheckFail || !strings.Contains(c.Hint, "privatelink") {
		t.Fatalf("got %s / %q", c.Status, c.Hint)
	}
	if checkByName(t, checks, "List secrets").Status != CheckSkip {
		t.Error("the list call should be skipped when DNS fails")
	}
}

func TestDoctorNotSignedIn(t *testing.T) {
	f := NewFake()
	f.Err = errors.New("DefaultAzureCredential: failed to acquire a token")
	checks := runDoctor(t, f, stubResolver{addrs: ips("10.0.0.1")}, "kv-app-stg")
	c := checkByName(t, checks, "Sign-in")
	if c.Status != CheckFail || !strings.Contains(c.Hint, "az login") {
		t.Fatalf("got %s / %q", c.Status, c.Hint)
	}
	if len(checks) != 5 {
		t.Fatalf("every later check should be reported as skipped, got %d", len(checks))
	}
}

// forbiddenLister answers vault listing but refuses the data plane.
type forbiddenLister struct{ *Fake }

func (forbiddenLister) ListSecrets(context.Context, string) ([]SecretMeta, error) {
	return nil, &azcore.ResponseError{StatusCode: 403, RawResponse: &http.Response{StatusCode: 403}}
}

func TestDoctorReportsMissingDataPlaneRole(t *testing.T) {
	checks := runDoctor(t, forbiddenLister{NewFake()}, stubResolver{addrs: ips("10.1.2.4")}, "kv-app-stg")
	c := checkByName(t, checks, "List secrets")
	if c.Status != CheckFail {
		t.Fatalf("got %s", c.Status)
	}
	if !strings.Contains(c.Hint, "Key Vault Secrets User") {
		t.Fatalf("hint should name the role, got %q", c.Hint)
	}
}

func TestCheckStatusString(t *testing.T) {
	for s, want := range map[CheckStatus]string{
		CheckPass: "ok", CheckWarn: "warn", CheckFail: "fail", CheckSkip: "skip",
	} {
		if got := s.String(); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}

// TestDoctorTreatsCGNATAsInternal guards against a false alarm on a correct
// setup: Azure VNets commonly use 100.64.0.0/10, which netip's IsPrivate
// does not cover.
func TestDoctorTreatsCGNATAsInternal(t *testing.T) {
	for _, addr := range []string{"100.64.0.1", "100.127.255.254"} {
		checks := runDoctor(t, NewFake(), stubResolver{addrs: ips(addr)}, "kv-app-stg")
		c := checkByName(t, checks, "Private endpoint")
		if c.Status != CheckPass {
			t.Fatalf("%s is VNet address space, got %s: %s", addr, c.Status, c.Detail)
		}
	}
}

func TestDoctorStillFlagsGenuinelyPublicAddresses(t *testing.T) {
	checks := runDoctor(t, NewFake(), stubResolver{addrs: ips("20.50.1.1")}, "kv-app-stg")
	if c := checkByName(t, checks, "Private endpoint"); c.Status != CheckFail {
		t.Fatalf("a real public address must still fail, got %s", c.Status)
	}
}

func TestDoctorSaysWhenItCannotReadAnySubscription(t *testing.T) {
	checks := runDoctor(t, noVaultAccess{NewFake()}, stubResolver{addrs: ips("10.0.0.1")}, "kv-app-dev")
	c := checkByName(t, checks, "Find vault")
	if c.Status != CheckFail {
		t.Fatalf("got %s", c.Status)
	}
	if !strings.Contains(c.Detail, "subscription") || strings.Contains(c.Detail, "no vault named") {
		t.Fatalf("a permissions problem must not read as a missing vault: %q", c.Detail)
	}
	if !strings.Contains(c.Hint, "Key Vault Reader") {
		t.Fatalf("hint should name the role, got %q", c.Hint)
	}
}

func TestDoctorStillSaysMissingWhenEverySubscriptionWasReadable(t *testing.T) {
	checks := runDoctor(t, NewFake(), stubResolver{addrs: ips("10.0.0.1")}, "kv-typo")
	c := checkByName(t, checks, "Find vault")
	if !strings.Contains(c.Detail, "no vault named") {
		t.Fatalf("with full access a missing vault is a missing vault: %q", c.Detail)
	}
}

// noVaultAccess can see subscriptions but not their vaults, as an identity
// without Key Vault Reader does.
type noVaultAccess struct{ *Fake }

func (noVaultAccess) ListVaults(context.Context, string) ([]Vault, error) {
	return nil, ErrForbidden
}
