//go:build integration

// These tests talk to real Azure. They are excluded from the normal build and
// from CI: run them yourself against a vault you own.
//
//	KVX_IT_VAULT=kv-app-dev go test -tags integration ./internal/azure/ -v
//
// They are read-only unless KVX_IT_ALLOW_WRITE=1, and even then they only
// touch secrets whose name starts with kvx-it-.
package azure

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"
)

const itPrefix = "kvx-it-"

func itVault(t *testing.T) (Client, string) {
	t.Helper()
	name := os.Getenv("KVX_IT_VAULT")
	if name == "" {
		t.Skip("set KVX_IT_VAULT to the name of a vault you own")
	}
	c, err := NewSDK()
	if err != nil {
		t.Fatalf("DefaultAzureCredential: %v (run `az login`)", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	subs, err := c.ListSubscriptions(ctx)
	if err != nil {
		t.Fatalf("ListSubscriptions: %v", err)
	}
	for _, s := range subs {
		vaults, err := c.ListVaults(ctx, s.ID)
		if err != nil {
			continue
		}
		for _, v := range vaults {
			if strings.EqualFold(v.Name, name) {
				return c, v.URI
			}
		}
	}
	t.Fatalf("vault %q not found in any visible subscription", name)
	return nil, ""
}

// TestIntegrationReadPath exercises the calls kvx makes just to browse: the
// credential chain, the control plane and the data plane.
func TestIntegrationReadPath(t *testing.T) {
	c, uri := itVault(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	secrets, err := c.ListSecrets(ctx, uri)
	if err != nil {
		d := NewClassifier().Classify(ctx, uri, err)
		t.Fatalf("ListSecrets: %s %s", d.Message, d.Hint)
	}
	t.Logf("%d secrets", len(secrets))
	if len(secrets) == 0 {
		t.Skip("vault is empty; nothing further to check")
	}

	// Metadata must be populated, since the UI renders from it.
	s := secrets[0]
	if s.Name == "" || s.Version == "" {
		t.Fatalf("name/version not mapped: %+v", s)
	}

	versions, err := c.ListVersions(ctx, uri, s.Name)
	if err != nil {
		t.Fatalf("ListVersions: %v", err)
	}
	if len(versions) == 0 {
		t.Fatal("a live secret has at least one version")
	}

	got, err := c.GetSecret(ctx, uri, s.Name, "")
	if err != nil {
		t.Fatalf("GetSecret: %v", err)
	}
	if got.Name != s.Name {
		t.Fatalf("got %q, want %q", got.Name, s.Name)
	}
	// Never log the value, only whether there was one.
	t.Logf("fetched %s (value present: %v)", got.Name, got.Value != "")
}

func TestIntegrationListDeleted(t *testing.T) {
	c, uri := itVault(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	deleted, err := c.ListDeletedSecrets(ctx, uri)
	if err != nil {
		d := NewClassifier().Classify(ctx, uri, err)
		t.Fatalf("ListDeletedSecrets: %s %s", d.Message, d.Hint)
	}
	t.Logf("%d recoverable secrets", len(deleted))
}

// TestIntegrationDoctor runs the checklist against the real vault; this is
// the only place the private-endpoint diagnosis meets real DNS.
func TestIntegrationDoctor(t *testing.T) {
	name := os.Getenv("KVX_IT_VAULT")
	if name == "" {
		t.Skip("set KVX_IT_VAULT")
	}
	c, err := NewSDK()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	for _, check := range (Doctor{Client: c, Classifier: NewClassifier()}).Run(ctx, name) {
		t.Logf("%-18s %-5s %s", check.Name, check.Status, check.Detail)
		if check.Status == CheckFail {
			t.Errorf("%s failed: %s — %s", check.Name, check.Detail, check.Hint)
		}
	}
}

func TestIntegrationWrite(t *testing.T) {
	if os.Getenv("KVX_IT_ALLOW_WRITE") != "1" {
		t.Skip("set KVX_IT_ALLOW_WRITE=1 to exercise writes")
	}
	c, uri := itVault(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	name := itPrefix + time.Now().UTC().Format("20060102-150405")
	meta, err := c.SetSecret(ctx, uri, name, "kvx-integration-test-value", SetOptions{
		ContentType: "text/plain",
		Tags:        map[string]string{"created-by": "kvx-integration-test"},
	})
	if err != nil {
		t.Fatalf("SetSecret: %v", err)
	}
	t.Logf("created %s version %s", meta.Name, meta.Version)

	got, err := c.GetSecret(ctx, uri, name, "")
	if err != nil {
		t.Fatalf("GetSecret: %v", err)
	}
	if got.Value != "kvx-integration-test-value" {
		t.Fatal("the value read back does not match what was written")
	}

	off := false
	if err := c.UpdateSecretProperties(ctx, uri, name, meta.Version, PropsUpdate{Enabled: &off}); err != nil {
		t.Fatalf("UpdateSecretProperties: %v", err)
	}
	t.Logf("disabled %s; delete it yourself when you are done", name)
}
