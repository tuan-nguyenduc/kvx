// Package azure defines the data access boundary between the UI and Azure.
//
// The UI depends only on the interfaces here, never on the SDK, so every
// screen can be driven by the in-memory fake in fake.go.
package azure

import (
	"context"
	"time"
)

// Subscription is an Azure subscription the signed-in identity can see.
type Subscription struct {
	ID   string
	Name string
}

// Vault is a Key Vault in a subscription.
type Vault struct {
	Name                string
	ResourceGroup       string
	URI                 string
	Location            string
	PublicNetworkAccess string // "Enabled", "Disabled" or "" when unknown
}

// SecretMeta describes a secret version without its value.
type SecretMeta struct {
	Name        string
	Version     string
	ContentType string
	Enabled     bool
	Updated     *time.Time
	Expires     *time.Time
	Tags        map[string]string
}

// SecretValue is a secret version together with its value. Values must stay in
// memory only: never log, persist or embed one in an error.
type SecretValue struct {
	SecretMeta
	Value string
}

// DeletedSecret is a secret in the soft-delete state: still recoverable
// until its purge date.
type DeletedSecret struct {
	SecretMeta
	Deleted        *time.Time
	ScheduledPurge *time.Time
}

// SetOptions are the optional properties of a newly set secret value.
type SetOptions struct {
	ContentType string
	Expires     *time.Time
	Tags        map[string]string
}

// PropsUpdate changes properties of an existing secret version.
type PropsUpdate struct {
	Enabled *bool
	Expires *time.Time
}

// SubscriptionLister lists subscriptions visible to the credential.
type SubscriptionLister interface {
	ListSubscriptions(ctx context.Context) ([]Subscription, error)
}

// VaultLister lists key vaults in a subscription (control plane).
type VaultLister interface {
	ListVaults(ctx context.Context, subscriptionID string) ([]Vault, error)
}

// SecretStore reads and writes secrets in a vault (data plane).
type SecretStore interface {
	ListSecrets(ctx context.Context, vaultURI string) ([]SecretMeta, error)
	GetSecret(ctx context.Context, vaultURI, name, version string) (SecretValue, error)
	ListVersions(ctx context.Context, vaultURI, name string) ([]SecretMeta, error)
	SetSecret(ctx context.Context, vaultURI, name, value string, opts SetOptions) (SecretMeta, error)
	UpdateSecretProperties(ctx context.Context, vaultURI, name, version string, p PropsUpdate) error

	// DeleteSecret soft-deletes a secret. On a vault with soft delete, which
	// is the default, it stays recoverable until its purge date.
	DeleteSecret(ctx context.Context, vaultURI, name string) error
	// ListDeletedSecrets returns secrets still recoverable from soft delete.
	ListDeletedSecrets(ctx context.Context, vaultURI string) ([]DeletedSecret, error)
	// RecoverDeletedSecret restores a soft-deleted secret.
	RecoverDeletedSecret(ctx context.Context, vaultURI, name string) error
}

// Client is everything the UI needs from Azure.
type Client interface {
	SubscriptionLister
	VaultLister
	SecretStore
}
