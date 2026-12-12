package azure

import (
	"context"
	"sort"
	"sync"
	"time"
)

// Expiring is one secret that expires within the window asked for.
type Expiring struct {
	Subscription string
	Vault        string
	Secret       SecretMeta
}

// Expired reports whether the secret has already expired.
func (e Expiring) Expired() bool {
	return e.Secret.Expires != nil && e.Secret.Expires.Before(time.Now())
}

// Unreadable is a vault the sweep could not list, with why. The reason is
// classified from the failure rather than assumed: a vault can refuse for
// RBAC, for network, or because its private endpoint is not reachable from
// here, and telling someone to ask for a role they already have wastes a day.
type Unreadable struct {
	Vault  string
	Reason string
	Hint   string
}

// ExpiringReport is the result of a sweep, including the vaults that could
// not be read so an empty list is never mistaken for "nothing expiring".
type ExpiringReport struct {
	Items      []Expiring
	Scanned    int
	Unreadable []Unreadable
}

// FindExpiring sweeps every vault the identity can read in the given
// subscriptions and returns the secrets expiring within d, soonest first.
// Secrets with no expiry date are ignored; a vault that refuses is recorded
// rather than failing the sweep.
func FindExpiring(ctx context.Context, c Client, subs []Subscription, d time.Duration, class *Classifier) (ExpiringReport, error) {
	cutoff := time.Now().Add(d)
	if class == nil {
		class = NewClassifier()
	}

	var rep ExpiringReport
	var mu sync.Mutex
	var wg sync.WaitGroup
	// ponytail: 8 at a time; raise it only if a tenant is big enough to care.
	sem := make(chan struct{}, 8)

	for _, sub := range subs {
		vaults, err := c.ListVaults(ctx, sub.ID)
		if err != nil {
			return rep, err
		}
		for _, v := range vaults {
			if v.URI == "" {
				continue
			}
			wg.Add(1)
			go func(sub Subscription, v Vault) {
				defer wg.Done()
				sem <- struct{}{}
				defer func() { <-sem }()

				secrets, err := c.ListSecrets(ctx, v.URI)
				mu.Lock()
				defer mu.Unlock()
				rep.Scanned++
				if err != nil {
					diag := class.Classify(ctx, v.URI, err)
					rep.Unreadable = append(rep.Unreadable, Unreadable{
						Vault: v.Name, Reason: diag.Message, Hint: diag.Hint,
					})
					return
				}
				for _, s := range secrets {
					if s.Expires == nil || s.Expires.After(cutoff) {
						continue
					}
					rep.Items = append(rep.Items, Expiring{
						Subscription: sub.Name, Vault: v.Name, Secret: s,
					})
				}
			}(sub, v)
		}
	}
	wg.Wait()

	sort.Slice(rep.Items, func(i, j int) bool {
		return rep.Items[i].Secret.Expires.Before(*rep.Items[j].Secret.Expires)
	})
	sort.Slice(rep.Unreadable, func(i, j int) bool {
		return rep.Unreadable[i].Vault < rep.Unreadable[j].Vault
	})
	return rep, nil
}
