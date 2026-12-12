package azure

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"strings"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore"
)

// Error classes returned by Classify. They are sentinel errors so callers can
// use errors.Is; the human-readable text lives in Diagnosis.
var (
	ErrAuth            = errors.New("not signed in")
	ErrForbidden       = errors.New("permission denied")
	ErrPrivateEndpoint = errors.New("vault reachable only over a private endpoint")
	ErrNetwork         = errors.New("network error")
	ErrNotFound        = errors.New("not found")
	ErrConflict        = errors.New("name is in use by a deleted secret")
	ErrUnknown         = errors.New("unexpected error")
)

// Diagnosis is a classified failure rendered for humans. Message and Hint are
// safe to show in the UI; Raw is only shown with --debug.
type Diagnosis struct {
	Class   error
	Message string
	Hint    string
	Raw     error
}

func (d Diagnosis) Error() string { return d.Message }

// Unwrap lets errors.Is(err, ErrForbidden) work on a Diagnosis.
func (d Diagnosis) Unwrap() error { return d.Class }

// Resolver looks up a host. net.DefaultResolver satisfies it; tests stub it.
type Resolver interface {
	LookupIPAddr(ctx context.Context, host string) ([]net.IPAddr, error)
}

// Classifier turns SDK errors into a Diagnosis, consulting DNS when a
// data-plane call fails so it can spot a private-endpoint misconfiguration.
type Classifier struct {
	Resolver Resolver
}

// NewClassifier returns a Classifier using the system resolver.
func NewClassifier() *Classifier { return &Classifier{Resolver: net.DefaultResolver} }

// statusCode extracts the HTTP status from an Azure SDK error, or 0.
func statusCode(err error) int {
	var re *azcore.ResponseError
	if errors.As(err, &re) {
		return re.StatusCode
	}
	return 0
}

func isAuthError(err error) bool {
	s := strings.ToLower(err.Error())
	return strings.Contains(s, "defaultazurecredential") ||
		strings.Contains(s, "authenticationfailed") ||
		strings.Contains(s, "failed to acquire a token") ||
		strings.Contains(s, "no credential was provided") ||
		strings.Contains(s, "please run \"az login\"")
}

// VaultHost extracts the host from a vault URI.
func VaultHost(vaultURI string) string {
	u, err := url.Parse(vaultURI)
	if err != nil || u.Host == "" {
		return strings.TrimSuffix(strings.TrimPrefix(vaultURI, "https://"), "/")
	}
	return u.Hostname()
}

// cgnat is RFC 6598 shared address space. Azure VNets use it routinely — AKS
// node pools and large address plans both land here — so treating it as
// public would call a perfectly normal private endpoint "public".
var cgnat = netip.MustParsePrefix("100.64.0.0/10")

// looksInternal reports whether an address is one a VNet plausibly uses.
//
// It is a heuristic and deliberately errs towards "internal": a VNet may be
// built on any address space at all, including public ranges, so a false
// "this is public" would accuse a correct setup of being broken.
func looksInternal(ip netip.Addr) bool {
	ip = ip.Unmap()
	return ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() ||
		ip.IsUnspecified() || cgnat.Contains(ip)
}

// publicIP reports whether the host resolves and, if so, whether any address
// is a public one. A resolution failure returns (false, err).
func (c *Classifier) publicIP(ctx context.Context, host string) (public bool, err error) {
	r := c.Resolver
	if r == nil {
		r = net.DefaultResolver
	}
	addrs, err := r.LookupIPAddr(ctx, host)
	if err != nil {
		return false, err
	}
	for _, a := range addrs {
		ip, ok := netip.AddrFromSlice(a.IP)
		if !ok {
			continue
		}
		if !looksInternal(ip) {
			return true, nil
		}
	}
	return false, nil
}

// Classify diagnoses err from a call against vaultURI (which may be empty for
// control-plane calls).
func (c *Classifier) Classify(ctx context.Context, vaultURI string, err error) *Diagnosis {
	if err == nil {
		return nil
	}
	host := VaultHost(vaultURI)

	if errors.Is(err, ErrNotFound) {
		return &Diagnosis{Class: ErrNotFound, Message: "Secret not found (it may have been deleted).", Raw: err}
	}
	if isAuthError(err) {
		return &Diagnosis{
			Class:   ErrAuth,
			Message: "Not signed in.",
			Hint:    "Run `az login`, or check that the managed identity is assigned to this host.",
			Raw:     err,
		}
	}

	switch statusCode(err) {
	case 409:
		// Key Vault keeps a deleted name reserved until it is purged, so
		// recreating one fails here rather than at the name's own request.
		return &Diagnosis{
			Class:   ErrConflict,
			Message: "That name belongs to a secret that is deleted but still recoverable.",
			Hint:    "Press D to recover it, or purge it first with `az keyvault secret purge`.",
			Raw:     err,
		}
	case 404:
		return &Diagnosis{Class: ErrNotFound, Message: "Secret not found (it may have been deleted).", Raw: err}
	case 401:
		return &Diagnosis{Class: ErrAuth, Message: "Azure rejected the token.", Hint: "Run `az login` again.", Raw: err}
	case 403:
		if d := c.privateEndpointDiagnosis(ctx, host, err); d != nil {
			return d
		}
		return &Diagnosis{
			Class:   ErrForbidden,
			Message: "You don't have permission for this operation.",
			Hint:    "Needed role: Key Vault Secrets User (read) or Key Vault Secrets Officer (write).",
			Raw:     err,
		}
	}

	if netErr := networkReason(err); netErr != "" {
		if host != "" {
			if d := c.privateEndpointDiagnosis(ctx, host, err); d != nil {
				return d
			}
			return &Diagnosis{Class: ErrNetwork, Message: fmt.Sprintf("Can't reach `%s`: %s.", host, netErr), Raw: err}
		}
		return &Diagnosis{Class: ErrNetwork, Message: fmt.Sprintf("Network error: %s.", netErr), Raw: err}
	}

	return &Diagnosis{Class: ErrUnknown, Message: firstLine(err.Error()), Hint: "Run with --debug for details.", Raw: err}
}

// privateEndpointDiagnosis returns a diagnosis when the vault host looks like
// it is being reached from outside the VNet, or nil when it doesn't apply.
func (c *Classifier) privateEndpointDiagnosis(ctx context.Context, host string, err error) *Diagnosis {
	if host == "" {
		return nil
	}
	s := strings.ToLower(err.Error())
	forbiddenByConnection := strings.Contains(s, "forbiddenbyconnection") ||
		strings.Contains(s, "public network access is disabled")

	public, lookupErr := c.publicIP(ctx, host)
	if lookupErr != nil {
		return &Diagnosis{
			Class:   ErrNetwork,
			Message: fmt.Sprintf("Can't resolve `%s`.", host),
			Hint:    "If the vault uses a private endpoint, this host needs the private DNS zone `privatelink.vaultcore.azure.net` linked to its VNet.",
			Raw:     err,
		}
	}
	if !public && !forbiddenByConnection {
		return nil
	}
	if public {
		return &Diagnosis{
			Class:   ErrPrivateEndpoint,
			Message: fmt.Sprintf("`%s` resolves to an address outside the usual private ranges, and the vault only accepts private traffic.", host),
			Hint:    "Most likely you are outside the VNet: check that `privatelink.vaultcore.azure.net` is linked to it. If your VNet uses public address space, this reading can be wrong — `kvx doctor` shows the address.",
			Raw:     err,
		}
	}
	return &Diagnosis{
		Class:   ErrPrivateEndpoint,
		Message: fmt.Sprintf("The vault rejected the connection: `%s` only accepts traffic from its private endpoint.", host),
		Hint:    "Check the vault's firewall and private endpoint configuration.",
		Raw:     err,
	}
}

// networkReason returns a short reason for transport-level failures, or "".
func networkReason(err error) string {
	if errors.Is(err, context.DeadlineExceeded) {
		return "timed out"
	}
	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) {
		return "DNS lookup failed"
	}
	var opErr *net.OpError
	if errors.As(err, &opErr) {
		return firstLine(opErr.Err.Error())
	}
	s := strings.ToLower(err.Error())
	switch {
	case strings.Contains(s, "connection refused"):
		return "connection refused"
	case strings.Contains(s, "no such host"):
		return "DNS lookup failed"
	case strings.Contains(s, "i/o timeout"), strings.Contains(s, "context deadline exceeded"):
		return "timed out"
	}
	return ""
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	return strings.TrimSpace(s)
}
