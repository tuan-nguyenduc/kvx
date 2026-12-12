package azure

import (
	"context"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore"
)

// Fake is an in-memory Client used by tests and --demo mode. All names and
// values are fabricated.
type Fake struct {
	mu      sync.Mutex
	subs    []Subscription
	vaults  map[string][]Vault         // subscription ID -> vaults
	secrets map[string][]SecretValue   // vault URI -> versions, newest last
	deleted map[string][]DeletedSecret // vault URI -> soft-deleted secrets
	Latency time.Duration              // optional artificial delay
	Err     error                      // if set, every call returns it
}

var _ Client = (*Fake)(nil)

func day(n int) *time.Time {
	t := time.Now().AddDate(0, 0, n)
	return &t
}

// NewFake builds a fake with 3 subscriptions, 4 vaults and ~15 secrets,
// including one expiring soon, one expired, one disabled and one with
// several versions.
func NewFake() *Fake {
	f := &Fake{
		subs: []Subscription{
			{ID: "00000000-0000-0000-0000-000000000001", Name: "contoso-dev"},
			{ID: "00000000-0000-0000-0000-000000000002", Name: "contoso-staging"},
			{ID: "00000000-0000-0000-0000-000000000003", Name: "contoso-prod"},
		},
		vaults:  map[string][]Vault{},
		secrets: map[string][]SecretValue{},
		deleted: map[string][]DeletedSecret{},
	}
	f.vaults["00000000-0000-0000-0000-000000000001"] = []Vault{
		{Name: "kv-app-dev", ResourceGroup: "rg-app-dev", URI: "https://kv-app-dev.vault.azure.net/", Location: "westeurope", PublicNetworkAccess: "Enabled"},
		{Name: "kv-data-dev", ResourceGroup: "rg-data-dev", URI: "https://kv-data-dev.vault.azure.net/", Location: "westeurope", PublicNetworkAccess: "Disabled"},
	}
	f.vaults["00000000-0000-0000-0000-000000000002"] = []Vault{
		{Name: "kv-app-stg", ResourceGroup: "rg-app-stg", URI: "https://kv-app-stg.vault.azure.net/", Location: "westeurope", PublicNetworkAccess: "Disabled"},
	}
	f.vaults["00000000-0000-0000-0000-000000000003"] = []Vault{
		{Name: "kv-shared", ResourceGroup: "rg-shared", URI: "https://kv-shared.vault.azure.net/", Location: "northeurope", PublicNetworkAccess: "Disabled"},
	}

	add := func(uri, name, value string, m func(*SecretValue)) {
		s := SecretValue{
			SecretMeta: SecretMeta{Name: name, Version: fmt.Sprintf("%08x", len(f.secrets[uri])*7919+len(name)), Enabled: true, Updated: day(-30)},
			Value:      value,
		}
		if m != nil {
			m(&s)
		}
		f.secrets[uri] = append(f.secrets[uri], s)
	}

	dev := "https://kv-app-dev.vault.azure.net/"
	add(dev, "db-connection-string", "Server=db.example.invalid;Database=app;User Id=app;Password=fake-dev-pw;", func(s *SecretValue) {
		s.ContentType = "text/plain"
		s.Updated = day(-11)
		s.Tags = map[string]string{"owner": "platform", "env": "dev"}
	})
	// Older versions of the same secret, newest last.
	f.secrets[dev] = append([]SecretValue{
		{SecretMeta: SecretMeta{Name: "db-connection-string", Version: "0a1b2c3d", Enabled: true, Updated: day(-200)}, Value: "Server=db.example.invalid;Database=app;User Id=app;Password=fake-old-1;"},
		{SecretMeta: SecretMeta{Name: "db-connection-string", Version: "4e5f6a7b", Enabled: true, Updated: day(-95)}, Value: "Server=db.example.invalid;Database=app;User Id=app;Password=fake-old-2;"},
	}, f.secrets[dev]...)
	add(dev, "db-admin-password", "fake-admin-pw-01", func(s *SecretValue) { s.Updated = day(-60) })
	add(dev, "storage-account-key", "ZmFrZS1zdG9yYWdlLWtleQ==", nil)
	add(dev, "api-gateway-token", "fake-token-expiring", func(s *SecretValue) { s.Expires = day(12) })
	add(dev, "legacy-smtp-password", "fake-smtp-pw", func(s *SecretValue) { s.Expires = day(-5) })
	add(dev, "retired-service-key", "fake-retired-key", func(s *SecretValue) { s.Enabled = false })
	add(dev, "redis-primary-key", "fake-redis-key", nil)
	// Longer than any terminal is wide: the worst case for copying by hand.
	add(dev, "service-account-json", `{"type":"service_account","project_id":"example-dev","private_key_id":"0000000000000000000000000000000000000000","client_email":"etl@example-dev.iam.example.invalid","token_uri":"https://oauth2.example.invalid/token"}`, func(s *SecretValue) {
		s.ContentType = "application/json"
	})

	data := "https://kv-data-dev.vault.azure.net/"
	add(data, "warehouse-password", "fake-warehouse-pw", nil)
	add(data, "etl-service-principal-secret", "fake-sp-secret", func(s *SecretValue) { s.Expires = day(45) })
	add(data, "lookup-api-key", "fake-lookup-key", nil)

	stg := "https://kv-app-stg.vault.azure.net/"
	add(stg, "db-connection-string", "Server=db-stg.example.invalid;Database=app;User Id=app;Password=fake-stg-pw;", nil)
	add(stg, "signing-certificate-password", "fake-cert-pw", nil)
	add(stg, "feature-flag-api-key", "fake-flag-key", nil)

	// A soft-deleted secret, so the recovery path has something to show.
	gone := time.Now().AddDate(0, 0, -3)
	purge := time.Now().AddDate(0, 0, 87)
	f.deleted[dev] = []DeletedSecret{{
		SecretMeta:     SecretMeta{Name: "old-api-key", Version: "deadbeef", Enabled: true, Updated: day(-120)},
		Deleted:        &gone,
		ScheduledPurge: &purge,
	}}

	shared := "https://kv-shared.vault.azure.net/"
	add(shared, "github-actions-pat", "fake-pat", func(s *SecretValue) { s.Expires = day(20) })
	add(shared, "monitoring-webhook-url", "https://hooks.example.invalid/fake", nil)
	add(shared, "docker-registry-password", "fake-registry-pw", nil)
	return f
}

func (f *Fake) begin(ctx context.Context) error {
	if f.Latency > 0 {
		select {
		case <-time.After(f.Latency):
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return f.Err
}

// ListSubscriptions implements Client.
func (f *Fake) ListSubscriptions(ctx context.Context) ([]Subscription, error) {
	if err := f.begin(ctx); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]Subscription(nil), f.subs...), nil
}

// ListVaults implements Client.
func (f *Fake) ListVaults(ctx context.Context, subscriptionID string) ([]Vault, error) {
	if err := f.begin(ctx); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]Vault(nil), f.vaults[subscriptionID]...), nil
}

// ListSecrets implements Client: the latest version of each secret, by name.
func (f *Fake) ListSecrets(ctx context.Context, vaultURI string) ([]SecretMeta, error) {
	if err := f.begin(ctx); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	latest := map[string]SecretMeta{}
	for _, s := range f.secrets[vaultURI] {
		latest[s.Name] = s.SecretMeta
	}
	out := make([]SecretMeta, 0, len(latest))
	for _, m := range latest {
		out = append(out, m)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// GetSecret implements Client. An empty version means the latest.
func (f *Fake) GetSecret(ctx context.Context, vaultURI, name, version string) (SecretValue, error) {
	if err := f.begin(ctx); err != nil {
		return SecretValue{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	var found *SecretValue
	for i, s := range f.secrets[vaultURI] {
		if s.Name != name || (version != "" && s.Version != version) {
			continue
		}
		found = &f.secrets[vaultURI][i]
	}
	if found == nil {
		return SecretValue{}, ErrNotFound
	}
	return *found, nil
}

// ListVersions implements Client, newest first.
func (f *Fake) ListVersions(ctx context.Context, vaultURI, name string) ([]SecretMeta, error) {
	if err := f.begin(ctx); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []SecretMeta
	for _, s := range f.secrets[vaultURI] {
		if s.Name == name {
			out = append(out, s.SecretMeta)
		}
	}
	if len(out) == 0 {
		return nil, ErrNotFound
	}
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out, nil
}

// DeleteSecret implements Client by moving every version into soft delete.
func (f *Fake) DeleteSecret(ctx context.Context, vaultURI, name string) error {
	if err := f.begin(ctx); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()

	var kept []SecretValue
	var latest *SecretMeta
	for _, s := range f.secrets[vaultURI] {
		if s.Name != name {
			kept = append(kept, s)
			continue
		}
		m := s.SecretMeta
		latest = &m
	}
	if latest == nil {
		return ErrNotFound
	}
	f.secrets[vaultURI] = kept

	now := time.Now()
	purge := now.AddDate(0, 0, 90)
	f.deleted[vaultURI] = append(f.deleted[vaultURI], DeletedSecret{
		SecretMeta: *latest, Deleted: &now, ScheduledPurge: &purge,
	})
	return nil
}

// SetSecret implements Client by appending a new version in memory.
func (f *Fake) SetSecret(ctx context.Context, vaultURI, name, value string, opts SetOptions) (SecretMeta, error) {
	if err := f.begin(ctx); err != nil {
		return SecretMeta{}, err
	}
	if strings.TrimSpace(name) == "" {
		return SecretMeta{}, fmt.Errorf("secret name must not be empty")
	}
	f.mu.Lock()
	defer f.mu.Unlock()

	// Key Vault keeps a deleted name reserved until it is purged, and answers
	// 409 for anyone trying to reuse it. The fake must do the same or the UI
	// is only ever tested against the easy path.
	for _, d := range f.deleted[vaultURI] {
		if d.Name == name {
			return SecretMeta{}, &azcore.ResponseError{
				StatusCode:  409,
				ErrorCode:   "ObjectIsDeletedButRecoverable",
				RawResponse: &http.Response{StatusCode: 409},
			}
		}
	}
	now := time.Now()
	s := SecretValue{
		SecretMeta: SecretMeta{
			Name:        name,
			Version:     fmt.Sprintf("%08x", now.UnixNano()&0xffffffff),
			ContentType: opts.ContentType,
			Enabled:     true,
			Updated:     &now,
			Expires:     opts.Expires,
			Tags:        opts.Tags,
		},
		Value: value,
	}
	f.secrets[vaultURI] = append(f.secrets[vaultURI], s)
	return s.SecretMeta, nil
}

// UpdateSecretProperties implements Client.
func (f *Fake) UpdateSecretProperties(ctx context.Context, vaultURI, name, version string, p PropsUpdate) error {
	if err := f.begin(ctx); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	for i, s := range f.secrets[vaultURI] {
		if s.Name != name || (version != "" && s.Version != version) {
			continue
		}
		if p.Enabled != nil {
			f.secrets[vaultURI][i].Enabled = *p.Enabled
		}
		if p.Expires != nil {
			f.secrets[vaultURI][i].Expires = p.Expires
		}
		return nil
	}
	return ErrNotFound
}

// ListDeletedSecrets implements Client.
func (f *Fake) ListDeletedSecrets(ctx context.Context, vaultURI string) ([]DeletedSecret, error) {
	if err := f.begin(ctx); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]DeletedSecret(nil), f.deleted[vaultURI]...), nil
}

// RecoverDeletedSecret implements Client by moving the secret back into the
// live set.
func (f *Fake) RecoverDeletedSecret(ctx context.Context, vaultURI, name string) error {
	if err := f.begin(ctx); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	for i, d := range f.deleted[vaultURI] {
		if d.Name != name {
			continue
		}
		f.deleted[vaultURI] = append(f.deleted[vaultURI][:i], f.deleted[vaultURI][i+1:]...)
		now := time.Now()
		meta := d.SecretMeta
		meta.Updated = &now
		f.secrets[vaultURI] = append(f.secrets[vaultURI], SecretValue{
			SecretMeta: meta,
			Value:      "fake-recovered-value",
		})
		return nil
	}
	return ErrNotFound
}
