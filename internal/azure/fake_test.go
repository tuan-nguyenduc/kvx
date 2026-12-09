package azure

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestFakeReadPath(t *testing.T) {
	ctx := context.Background()
	f := NewFake()

	subs, err := f.ListSubscriptions(ctx)
	if err != nil || len(subs) != 3 {
		t.Fatalf("subs = %d, err = %v", len(subs), err)
	}

	vaults, err := f.ListVaults(ctx, subs[0].ID)
	if err != nil || len(vaults) == 0 {
		t.Fatalf("vaults = %d, err = %v", len(vaults), err)
	}
	uri := vaults[0].URI

	secrets, err := f.ListSecrets(ctx, uri)
	if err != nil {
		t.Fatal(err)
	}
	if len(secrets) < 5 {
		t.Fatalf("want a useful demo set, got %d secrets", len(secrets))
	}
	for i := 1; i < len(secrets); i++ {
		if secrets[i-1].Name > secrets[i].Name {
			t.Fatal("ListSecrets must be sorted by name")
		}
		if secrets[i-1].Name == secrets[i].Name {
			t.Fatal("ListSecrets must return the latest version of each name once")
		}
	}

	// The demo set must exercise the UI's visual states.
	var expiring, expired, disabled bool
	for _, s := range secrets {
		switch {
		case !s.Enabled:
			disabled = true
		case s.Expires != nil && s.Expires.Before(time.Now()):
			expired = true
		case s.Expires != nil && s.Expires.Before(time.Now().AddDate(0, 0, 30)):
			expiring = true
		}
	}
	if !expiring || !expired || !disabled {
		t.Fatalf("demo data missing states: expiring=%v expired=%v disabled=%v", expiring, expired, disabled)
	}

	versions, err := f.ListVersions(ctx, uri, "db-connection-string")
	if err != nil || len(versions) < 3 {
		t.Fatalf("versions = %d, err = %v", len(versions), err)
	}
	if versions[0].Updated.Before(*versions[len(versions)-1].Updated) {
		t.Fatal("ListVersions must be newest first")
	}

	latest, err := f.GetSecret(ctx, uri, "db-connection-string", "")
	if err != nil {
		t.Fatal(err)
	}
	if latest.Value == "" || latest.Version != versions[0].Version {
		t.Fatalf("empty version must return the latest, got %q", latest.Version)
	}

	old, err := f.GetSecret(ctx, uri, "db-connection-string", versions[2].Version)
	if err != nil {
		t.Fatal(err)
	}
	if old.Value == latest.Value {
		t.Fatal("older version should hold a different value")
	}

	if _, err := f.GetSecret(ctx, uri, "nope", ""); !errors.Is(err, ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
}

func TestFakeWrites(t *testing.T) {
	ctx := context.Background()
	f := NewFake()
	uri := "https://kv-app-dev.vault.azure.net/"

	m, err := f.SetSecret(ctx, uri, "new-secret", "v1", SetOptions{ContentType: "text/plain"})
	if err != nil {
		t.Fatal(err)
	}
	got, err := f.GetSecret(ctx, uri, "new-secret", "")
	if err != nil || got.Value != "v1" || got.Version != m.Version {
		t.Fatalf("got %+v, err %v", got.SecretMeta, err)
	}

	if _, err := f.SetSecret(ctx, uri, "  ", "v", SetOptions{}); err == nil {
		t.Fatal("empty name must be rejected")
	}

	off := false
	if err := f.UpdateSecretProperties(ctx, uri, "new-secret", m.Version, PropsUpdate{Enabled: &off}); err != nil {
		t.Fatal(err)
	}
	got, _ = f.GetSecret(ctx, uri, "new-secret", m.Version)
	if got.Enabled {
		t.Fatal("secret should be disabled")
	}

	if err := f.UpdateSecretProperties(ctx, uri, "ghost", "", PropsUpdate{Enabled: &off}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
}

func TestFakeRespectsContextAndError(t *testing.T) {
	f := NewFake()
	f.Err = errors.New("boom")
	if _, err := f.ListSubscriptions(context.Background()); err == nil {
		t.Fatal("Err must be returned")
	}

	f = NewFake()
	f.Latency = time.Second
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := f.ListSubscriptions(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("want context.Canceled, got %v", err)
	}
}
