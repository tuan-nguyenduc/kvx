package azure

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore"
	"github.com/Azure/azure-sdk-for-go/sdk/azcore/policy"
	"github.com/Azure/azure-sdk-for-go/sdk/security/keyvault/azsecrets"
)

// fakeTransport answers requests from a routing table keyed by a substring of
// the URL path, so these tests cover the request/response mapping in sdk.go
// without touching Azure.
type fakeTransport struct {
	routes map[string]string // path substring -> JSON body
	status int
	last   []*http.Request
	bodies []string // request bodies, captured before the pipeline closes them
}

func (f *fakeTransport) Do(req *http.Request) (*http.Response, error) {
	f.last = append(f.last, req)
	// The pipeline rewinds request bodies for retries, so read through
	// GetBody rather than consuming req.Body.
	body := ""
	if req.GetBody != nil {
		if r, err := req.GetBody(); err == nil && r != nil {
			raw, _ := io.ReadAll(r)
			body = string(raw)
		}
	} else if req.Body != nil {
		raw, _ := io.ReadAll(req.Body)
		body = string(raw)
	}
	f.bodies = append(f.bodies, body)
	status := f.status
	if status == 0 {
		status = http.StatusOK
	}
	for frag, body := range f.routes {
		if strings.Contains(req.URL.Path, frag) {
			return &http.Response{
				StatusCode: status,
				Body:       io.NopCloser(strings.NewReader(body)),
				Header:     http.Header{"Content-Type": []string{"application/json"}},
				Request:    req,
			}, nil
		}
	}
	return &http.Response{
		StatusCode: http.StatusNotFound,
		Body:       io.NopCloser(strings.NewReader(`{"error":{"code":"NotFound"}}`)),
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Request:    req,
	}, nil
}

// staticCredential hands out a token without contacting Entra ID.
type staticCredential struct{}

func (staticCredential) GetToken(context.Context, policy.TokenRequestOptions) (azcore.AccessToken, error) {
	return azcore.AccessToken{Token: "fake", ExpiresOn: time.Now().Add(time.Hour)}, nil
}

func newTestSDK(routes map[string]string) (*SDK, *fakeTransport) {
	tr := &fakeTransport{routes: routes}
	return &SDK{cred: staticCredential{}, transport: tr, secrets: map[string]*azsecrets.Client{}}, tr
}

func TestSDKListSubscriptions(t *testing.T) {
	s, _ := newTestSDK(map[string]string{
		"/subscriptions": `{"value":[
			{"subscriptionId":"sub-1","displayName":"contoso-dev"},
			{"subscriptionId":"sub-2","displayName":"contoso-prod"},
			{"displayName":"no-id-skipped"}
		]}`,
	})
	got, err := s.ListSubscriptions(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := []Subscription{{ID: "sub-1", Name: "contoso-dev"}, {ID: "sub-2", Name: "contoso-prod"}}
	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %+v, want %+v", got, want)
		}
	}
}

func TestSDKListVaults(t *testing.T) {
	s, _ := newTestSDK(map[string]string{
		"/vaults": `{"value":[{
			"id":"/subscriptions/sub-1/resourceGroups/rg-app-dev/providers/Microsoft.KeyVault/vaults/kv-app-dev",
			"name":"kv-app-dev","location":"westeurope",
			"properties":{"vaultUri":"https://kv-app-dev.vault.azure.net/","publicNetworkAccess":"Disabled"}
		}]}`,
	})
	got, err := s.ListVaults(context.Background(), "sub-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("got %+v", got)
	}
	want := Vault{
		Name: "kv-app-dev", ResourceGroup: "rg-app-dev",
		URI: "https://kv-app-dev.vault.azure.net/", Location: "westeurope",
		PublicNetworkAccess: "Disabled",
	}
	if got[0] != want {
		t.Fatalf("got %+v, want %+v", got[0], want)
	}
}

func TestSDKListSecretsAndVersions(t *testing.T) {
	body := `{"value":[
		{"id":"https://kv.vault.azure.net/secrets/db-password/v1","contentType":"text/plain",
		 "attributes":{"enabled":true,"updated":1764288000,"exp":1766880000}},
		{"id":"https://kv.vault.azure.net/secrets/retired/v9","attributes":{"enabled":false}}
	]}`
	s, _ := newTestSDK(map[string]string{"/secrets": body})

	got, err := s.ListSecrets(context.Background(), "https://kv.vault.azure.net/")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("got %+v", got)
	}
	if got[0].Name != "db-password" || got[0].Version != "v1" || !got[0].Enabled {
		t.Fatalf("got %+v", got[0])
	}
	if got[0].Updated == nil || got[0].Expires == nil {
		t.Fatalf("timestamps not mapped: %+v", got[0])
	}
	if got[1].Enabled {
		t.Fatalf("disabled secret mapped as enabled: %+v", got[1])
	}

	versions, err := s.ListVersions(context.Background(), "https://kv.vault.azure.net/", "db-password")
	if err != nil || len(versions) != 2 {
		t.Fatalf("versions = %+v, err = %v", versions, err)
	}
}

func TestSDKGetSecret(t *testing.T) {
	s, tr := newTestSDK(map[string]string{
		"/secrets": `{"id":"https://kv.vault.azure.net/secrets/db-password/v1",
			"value":"fake-value","contentType":"text/plain",
			"tags":{"owner":"platform"},"attributes":{"enabled":true}}`,
	})
	got, err := s.GetSecret(context.Background(), "https://kv.vault.azure.net/", "db-password", "v1")
	if err != nil {
		t.Fatal(err)
	}
	if got.Value != "fake-value" || got.Name != "db-password" || got.Version != "v1" {
		t.Fatalf("got %+v", got.SecretMeta)
	}
	if got.Tags["owner"] != "platform" {
		t.Fatalf("tags = %+v", got.Tags)
	}
	if !strings.Contains(tr.last[0].URL.Path, "/secrets/db-password/v1") {
		t.Fatalf("requested %q", tr.last[0].URL.Path)
	}
}

func TestSDKSetSecretSendsValueAndOptions(t *testing.T) {
	s, tr := newTestSDK(map[string]string{
		"/secrets": `{"id":"https://kv.vault.azure.net/secrets/new/v1","attributes":{"enabled":true}}`,
	})
	exp := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	m, err := s.SetSecret(context.Background(), "https://kv.vault.azure.net/", "new", "fake-new-value",
		SetOptions{ContentType: "text/plain", Expires: &exp, Tags: map[string]string{"env": "dev"}})
	if err != nil {
		t.Fatal(err)
	}
	if m.Name != "new" || m.Version != "v1" {
		t.Fatalf("got %+v", m)
	}

	var sent map[string]any
	if err := json.Unmarshal([]byte(tr.bodies[0]), &sent); err != nil {
		t.Fatal(err)
	}
	if sent["value"] != "fake-new-value" || sent["contentType"] != "text/plain" {
		t.Fatalf("request body = %v", sent)
	}
	if tags, ok := sent["tags"].(map[string]any); !ok || tags["env"] != "dev" {
		t.Fatalf("tags not sent: %v", sent["tags"])
	}
}

func TestSDKUpdateSecretProperties(t *testing.T) {
	s, tr := newTestSDK(map[string]string{
		"/secrets": `{"id":"https://kv.vault.azure.net/secrets/x/v1","attributes":{"enabled":false}}`,
	})
	off := false
	if err := s.UpdateSecretProperties(context.Background(), "https://kv.vault.azure.net/", "x", "v1",
		PropsUpdate{Enabled: &off}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(tr.bodies[0], `"enabled":false`) {
		t.Fatalf("request body = %s", tr.bodies[0])
	}
}

func TestSDKPropagatesHTTPErrors(t *testing.T) {
	s, tr := newTestSDK(map[string]string{"/secrets": `{"error":{"code":"Forbidden"}}`})
	tr.status = http.StatusForbidden

	_, err := s.ListSecrets(context.Background(), "https://kv.vault.azure.net/")
	var respErr *azcore.ResponseError
	if !errors.As(err, &respErr) || respErr.StatusCode != http.StatusForbidden {
		t.Fatalf("want a 403 ResponseError, got %v", err)
	}

	// The classifier must turn that into a permission message.
	c := &Classifier{Resolver: stubResolver{addrs: ips("10.0.0.4")}}
	d := c.Classify(context.Background(), "https://kv.vault.azure.net/", err)
	if !errors.Is(d, ErrForbidden) {
		t.Fatalf("classified as %v", d.Class)
	}
}

func TestSDKReusesSecretClientPerVault(t *testing.T) {
	s, _ := newTestSDK(map[string]string{"/secrets": `{"value":[]}`})
	a, err := s.secretClient("https://kv-a.vault.azure.net/")
	if err != nil {
		t.Fatal(err)
	}
	again, _ := s.secretClient("https://kv-a.vault.azure.net/")
	b, _ := s.secretClient("https://kv-b.vault.azure.net/")
	if a != again {
		t.Fatal("the client for one vault should be cached")
	}
	if a == b {
		t.Fatal("different vaults need different clients")
	}
}
