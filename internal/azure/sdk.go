package azure

import (
	"context"
	"strings"
	"sync"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore"
	"github.com/Azure/azure-sdk-for-go/sdk/azcore/arm"
	"github.com/Azure/azure-sdk-for-go/sdk/azcore/policy"
	"github.com/Azure/azure-sdk-for-go/sdk/azidentity"
	"github.com/Azure/azure-sdk-for-go/sdk/resourcemanager/keyvault/armkeyvault"
	"github.com/Azure/azure-sdk-for-go/sdk/resourcemanager/resources/armsubscriptions"
	"github.com/Azure/azure-sdk-for-go/sdk/security/keyvault/azsecrets"
)

// SDK is the real Client, backed by the Azure SDK and DefaultAzureCredential.
type SDK struct {
	cred azcore.TokenCredential
	// transport, when set, replaces the default HTTP pipeline. Tests use it;
	// in production it is nil and the SDK's own transport is used.
	transport policy.Transporter

	mu      sync.Mutex
	secrets map[string]*azsecrets.Client // vault URI -> client
}

func (s *SDK) armOptions() *arm.ClientOptions {
	if s.transport == nil {
		return nil
	}
	return &arm.ClientOptions{ClientOptions: azcore.ClientOptions{Transport: s.transport}}
}

func (s *SDK) kvOptions() *azsecrets.ClientOptions {
	if s.transport == nil {
		return nil
	}
	return &azsecrets.ClientOptions{ClientOptions: azcore.ClientOptions{Transport: s.transport}}
}

var _ Client = (*SDK)(nil)

// NewSDK builds a Client using DefaultAzureCredential (az login, managed
// identity, environment variables).
func NewSDK() (*SDK, error) {
	cred, err := azidentity.NewDefaultAzureCredential(nil)
	if err != nil {
		return nil, err
	}
	return &SDK{cred: cred, secrets: map[string]*azsecrets.Client{}}, nil
}

// ListSubscriptions implements Client.
func (s *SDK) ListSubscriptions(ctx context.Context) ([]Subscription, error) {
	c, err := armsubscriptions.NewClient(s.cred, s.armOptions())
	if err != nil {
		return nil, err
	}
	var out []Subscription
	pager := c.NewListPager(nil)
	for pager.More() {
		page, err := pager.NextPage(ctx)
		if err != nil {
			return nil, err
		}
		for _, sub := range page.Value {
			if sub == nil || sub.SubscriptionID == nil {
				continue
			}
			out = append(out, Subscription{ID: *sub.SubscriptionID, Name: deref(sub.DisplayName)})
		}
	}
	return out, nil
}

// ListVaults implements Client.
func (s *SDK) ListVaults(ctx context.Context, subscriptionID string) ([]Vault, error) {
	c, err := armkeyvault.NewVaultsClient(subscriptionID, s.cred, s.armOptions())
	if err != nil {
		return nil, err
	}
	var out []Vault
	pager := c.NewListBySubscriptionPager(nil)
	for pager.More() {
		page, err := pager.NextPage(ctx)
		if err != nil {
			return nil, err
		}
		for _, v := range page.Value {
			if v == nil {
				continue
			}
			kv := Vault{
				Name:          deref(v.Name),
				Location:      deref(v.Location),
				ResourceGroup: resourceGroupFromID(deref(v.ID)),
			}
			if v.Properties != nil {
				kv.URI = deref(v.Properties.VaultURI)
				kv.PublicNetworkAccess = deref(v.Properties.PublicNetworkAccess)
			}
			out = append(out, kv)
		}
	}
	return out, nil
}

func (s *SDK) secretClient(vaultURI string) (*azsecrets.Client, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if c, ok := s.secrets[vaultURI]; ok {
		return c, nil
	}
	c, err := azsecrets.NewClient(vaultURI, s.cred, s.kvOptions())
	if err != nil {
		return nil, err
	}
	s.secrets[vaultURI] = c
	return c, nil
}

// ListSecrets implements Client.
func (s *SDK) ListSecrets(ctx context.Context, vaultURI string) ([]SecretMeta, error) {
	c, err := s.secretClient(vaultURI)
	if err != nil {
		return nil, err
	}
	var out []SecretMeta
	pager := c.NewListSecretPropertiesPager(nil)
	for pager.More() {
		page, err := pager.NextPage(ctx)
		if err != nil {
			return nil, err
		}
		for _, p := range page.Value {
			if p == nil {
				continue
			}
			out = append(out, metaFromProperties(p))
		}
	}
	return out, nil
}

// GetSecret implements Client. An empty version means the latest.
func (s *SDK) GetSecret(ctx context.Context, vaultURI, name, version string) (SecretValue, error) {
	c, err := s.secretClient(vaultURI)
	if err != nil {
		return SecretValue{}, err
	}
	resp, err := c.GetSecret(ctx, name, version, nil)
	if err != nil {
		return SecretValue{}, err
	}
	sv := SecretValue{Value: deref(resp.Value)}
	sv.Name = name
	sv.ContentType = deref(resp.ContentType)
	sv.Tags = derefTags(resp.Tags)
	if resp.ID != nil {
		sv.Name = resp.ID.Name()
		sv.Version = resp.ID.Version()
	}
	applyAttributes(&sv.SecretMeta, resp.Attributes)
	return sv, nil
}

// ListVersions implements Client.
func (s *SDK) ListVersions(ctx context.Context, vaultURI, name string) ([]SecretMeta, error) {
	c, err := s.secretClient(vaultURI)
	if err != nil {
		return nil, err
	}
	var out []SecretMeta
	pager := c.NewListSecretPropertiesVersionsPager(name, nil)
	for pager.More() {
		page, err := pager.NextPage(ctx)
		if err != nil {
			return nil, err
		}
		for _, p := range page.Value {
			if p == nil {
				continue
			}
			out = append(out, metaFromProperties(p))
		}
	}
	return out, nil
}

// SetSecret implements Client by creating a new version.
func (s *SDK) SetSecret(ctx context.Context, vaultURI, name, value string, opts SetOptions) (SecretMeta, error) {
	c, err := s.secretClient(vaultURI)
	if err != nil {
		return SecretMeta{}, err
	}
	params := azsecrets.SetSecretParameters{Value: &value}
	if opts.ContentType != "" {
		params.ContentType = &opts.ContentType
	}
	if opts.Expires != nil {
		params.SecretAttributes = &azsecrets.SecretAttributes{Expires: opts.Expires}
	}
	if len(opts.Tags) > 0 {
		params.Tags = refTags(opts.Tags)
	}
	resp, err := c.SetSecret(ctx, name, params, nil)
	if err != nil {
		return SecretMeta{}, err
	}
	m := SecretMeta{Name: name, ContentType: deref(resp.ContentType), Tags: derefTags(resp.Tags)}
	if resp.ID != nil {
		m.Name = resp.ID.Name()
		m.Version = resp.ID.Version()
	}
	applyAttributes(&m, resp.Attributes)
	return m, nil
}

// UpdateSecretProperties implements Client.
func (s *SDK) UpdateSecretProperties(ctx context.Context, vaultURI, name, version string, p PropsUpdate) error {
	c, err := s.secretClient(vaultURI)
	if err != nil {
		return err
	}
	attrs := &azsecrets.SecretAttributes{Enabled: p.Enabled, Expires: p.Expires}
	_, err = c.UpdateSecretProperties(ctx, name, version,
		azsecrets.UpdateSecretPropertiesParameters{SecretAttributes: attrs}, nil)
	return err
}

func metaFromProperties(p *azsecrets.SecretProperties) SecretMeta {
	m := SecretMeta{ContentType: deref(p.ContentType), Tags: derefTags(p.Tags), Enabled: true}
	if p.ID != nil {
		m.Name = p.ID.Name()
		m.Version = p.ID.Version()
	}
	applyAttributes(&m, p.Attributes)
	return m
}

func applyAttributes(m *SecretMeta, a *azsecrets.SecretAttributes) {
	if a == nil {
		return
	}
	m.Enabled = a.Enabled == nil || *a.Enabled
	m.Updated = a.Updated
	m.Expires = a.Expires
}

// resourceGroupFromID pulls the resource group out of an ARM resource ID.
func resourceGroupFromID(id string) string {
	parts := strings.Split(id, "/")
	for i, p := range parts {
		if strings.EqualFold(p, "resourceGroups") && i+1 < len(parts) {
			return parts[i+1]
		}
	}
	return ""
}

func deref[T any](p *T) T {
	var zero T
	if p == nil {
		return zero
	}
	return *p
}

func derefTags(t map[string]*string) map[string]string {
	if len(t) == 0 {
		return nil
	}
	out := make(map[string]string, len(t))
	for k, v := range t {
		out[k] = deref(v)
	}
	return out
}

func refTags(t map[string]string) map[string]*string {
	out := make(map[string]*string, len(t))
	for k, v := range t {
		out[k] = &v
	}
	return out
}

// ListDeletedSecrets implements Client.
func (s *SDK) ListDeletedSecrets(ctx context.Context, vaultURI string) ([]DeletedSecret, error) {
	c, err := s.secretClient(vaultURI)
	if err != nil {
		return nil, err
	}
	var out []DeletedSecret
	pager := c.NewListDeletedSecretPropertiesPager(nil)
	for pager.More() {
		page, err := pager.NextPage(ctx)
		if err != nil {
			return nil, err
		}
		for _, p := range page.Value {
			if p == nil {
				continue
			}
			d := DeletedSecret{
				SecretMeta:     SecretMeta{ContentType: deref(p.ContentType), Tags: derefTags(p.Tags), Enabled: true},
				Deleted:        p.DeletedDate,
				ScheduledPurge: p.ScheduledPurgeDate,
			}
			if p.ID != nil {
				d.Name = p.ID.Name()
				d.Version = p.ID.Version()
			}
			applyAttributes(&d.SecretMeta, p.Attributes)
			out = append(out, d)
		}
	}
	return out, nil
}

// RecoverDeletedSecret implements Client.
func (s *SDK) RecoverDeletedSecret(ctx context.Context, vaultURI, name string) error {
	c, err := s.secretClient(vaultURI)
	if err != nil {
		return err
	}
	_, err = c.RecoverDeletedSecret(ctx, name, nil)
	return err
}

// DeleteSecret implements Client. On a soft-delete vault the secret remains
// recoverable; this never purges.
func (s *SDK) DeleteSecret(ctx context.Context, vaultURI, name string) error {
	c, err := s.secretClient(vaultURI)
	if err != nil {
		return err
	}
	_, err = c.DeleteSecret(ctx, name, nil)
	return err
}
