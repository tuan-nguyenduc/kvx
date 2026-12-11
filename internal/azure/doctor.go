package azure

import (
	"context"
	"fmt"
	"net"
	"net/netip"
	"strings"
)

// CheckStatus is the outcome of one doctor check.
type CheckStatus int

// Check outcomes.
const (
	CheckPass CheckStatus = iota
	CheckWarn
	CheckFail
	CheckSkip
)

// String renders the status as a one-word label.
func (s CheckStatus) String() string {
	switch s {
	case CheckPass:
		return "ok"
	case CheckWarn:
		return "warn"
	case CheckFail:
		return "fail"
	case CheckSkip:
		return "skip"
	default:
		return "?"
	}
}

// Check is one line of the doctor report.
type Check struct {
	Name   string
	Status CheckStatus
	Detail string
	Hint   string
}

// Doctor runs connectivity and permission checks against one vault.
type Doctor struct {
	Client     Client
	Classifier *Classifier
}

// Run checks auth, vault lookup, DNS, public/private IP and a list call for
// the named vault. Checks after a hard failure are skipped, and the report is
// returned in the order it was produced.
func (d Doctor) Run(ctx context.Context, vaultName string) []Check {
	var out []Check

	subs, err := d.Client.ListSubscriptions(ctx)
	if err != nil {
		diag := d.Classifier.Classify(ctx, "", err)
		return append(out,
			Check{Name: "Sign-in", Status: CheckFail, Detail: diag.Message, Hint: diag.Hint},
			skip("Find vault"), skip("DNS"), skip("Private endpoint"), skip("List secrets"))
	}
	out = append(out, Check{
		Name:   "Sign-in",
		Status: CheckPass,
		Detail: fmt.Sprintf("%d subscription(s) visible", len(subs)),
	})

	vault, sub, unreadable, found := d.findVault(ctx, subs, vaultName)
	if !found {
		// Not finding a vault and not being allowed to look are different
		// problems, and only one of them is the user's typo.
		detail := fmt.Sprintf("no vault named %q in any visible subscription", vaultName)
		hint := "Check the name, or that your identity has the Key Vault Reader role on it."
		if unreadable > 0 {
			detail = fmt.Sprintf("%d of %d subscription(s) could not be listed, and %q was not in the rest",
				unreadable, len(subs), vaultName)
			hint = "Needed role: Key Vault Reader. Until it is granted, kvx cannot tell a missing vault from a hidden one."
			if unreadable == len(subs) {
				detail = fmt.Sprintf("none of the %d visible subscription(s) could be listed", len(subs))
			}
		}
		return append(out,
			Check{Name: "Find vault", Status: CheckFail, Detail: detail, Hint: hint},
			skip("DNS"), skip("Private endpoint"), skip("List secrets"))
	}
	access := vault.PublicNetworkAccess
	if access == "" {
		access = "unknown"
	}
	out = append(out, Check{
		Name:   "Find vault",
		Status: CheckPass,
		Detail: fmt.Sprintf("%s in %s (%s), public access: %s", vault.Name, sub.Name, vault.Location, access),
	})

	host := VaultHost(vault.URI)
	addrs, err := d.lookup(ctx, host)
	if err != nil {
		return append(out,
			Check{
				Name:   "DNS",
				Status: CheckFail,
				Detail: fmt.Sprintf("%s does not resolve from this machine", host),
				Hint:   "Link the private DNS zone `privatelink.vaultcore.azure.net` to this VNet, or check the host's resolver.",
			},
			skip("Private endpoint"), skip("List secrets"))
	}
	out = append(out, Check{
		Name:   "DNS",
		Status: CheckPass,
		Detail: fmt.Sprintf("%s → %s", host, strings.Join(addrStrings(addrs), ", ")),
	})

	out = append(out, privateEndpointCheck(vault, addrs))

	if _, err := d.Client.ListSecrets(ctx, vault.URI); err != nil {
		diag := d.Classifier.Classify(ctx, vault.URI, err)
		return append(out, Check{
			Name:   "List secrets",
			Status: CheckFail,
			Detail: diag.Message,
			Hint:   diag.Hint,
		})
	}
	return append(out, Check{
		Name:   "List secrets",
		Status: CheckPass,
		Detail: "the data plane answered; names are readable",
		Hint:   "",
	})
}

// privateEndpointCheck compares the vault's network setting with where its
// name actually resolves from this machine.
func privateEndpointCheck(v Vault, addrs []net.IPAddr) Check {
	host := VaultHost(v.URI)
	public := hasPublicAddr(addrs)
	privateOnly := strings.EqualFold(v.PublicNetworkAccess, "Disabled")

	switch {
	case privateOnly && public:
		return Check{
			Name:   "Private endpoint",
			Status: CheckFail,
			Detail: fmt.Sprintf("%s only accepts private traffic, but resolves outside the usual private ranges here", host),
			Hint: "You are probably outside the VNet: check `privatelink.vaultcore.azure.net` is linked to it. " +
				"If your VNet is built on public address space this check reads wrong — compare the address above with your VNet's range.",
		}
	case privateOnly:
		return Check{
			Name:   "Private endpoint",
			Status: CheckPass,
			Detail: "resolves to a private address, as expected for a private endpoint",
		}
	case public:
		return Check{
			Name:   "Private endpoint",
			Status: CheckPass,
			Detail: "the vault allows public access and resolves publicly",
		}
	default:
		return Check{
			Name:   "Private endpoint",
			Status: CheckWarn,
			Detail: "the vault allows public access but resolves to a private address",
			Hint:   "Harmless, but the vault could be locked down to private traffic only.",
		}
	}
}

// findVault looks for the vault across every subscription, and reports how
// many could not be read so the caller can tell "absent" from "forbidden".
func (d Doctor) findVault(ctx context.Context, subs []Subscription, name string) (Vault, Subscription, int, bool) {
	unreadable := 0
	for _, s := range subs {
		vaults, err := d.Client.ListVaults(ctx, s.ID)
		if err != nil {
			unreadable++ // not a reason to stop, but the user must be told
			continue
		}
		for _, v := range vaults {
			if strings.EqualFold(v.Name, name) {
				return v, s, unreadable, true
			}
		}
	}
	return Vault{}, Subscription{}, unreadable, false
}

func (d Doctor) lookup(ctx context.Context, host string) ([]net.IPAddr, error) {
	if d.Classifier != nil && d.Classifier.Resolver != nil {
		return d.Classifier.Resolver.LookupIPAddr(ctx, host)
	}
	return net.DefaultResolver.LookupIPAddr(ctx, host)
}

// hasPublicAddr reports whether any address is outside the ranges a VNet
// plausibly uses. See looksInternal: this is a heuristic, not a fact.
func hasPublicAddr(addrs []net.IPAddr) bool {
	for _, a := range addrs {
		ip, ok := netip.AddrFromSlice(a.IP)
		if !ok {
			continue
		}
		if !looksInternal(ip) {
			return true
		}
	}
	return false
}

func addrStrings(addrs []net.IPAddr) []string {
	out := make([]string, 0, len(addrs))
	for _, a := range addrs {
		out = append(out, a.IP.String())
	}
	return out
}

func skip(name string) Check {
	return Check{Name: name, Status: CheckSkip, Detail: "skipped after the failure above"}
}
