package ui

import (
	"reflect"
	"strings"
	"testing"
)

var secrets = []string{
	"db-connection-string",
	"db-admin-password",
	"storage-account-key",
	"api-gateway-token",
	"redis-primary-key",
}

func names(ms []Match, src []string) []string {
	out := make([]string, len(ms))
	for i, m := range ms {
		out[i] = src[m.Index]
	}
	return out
}

func TestFilterEmptyKeepsOrder(t *testing.T) {
	got := names(Filter("", secrets), secrets)
	if !reflect.DeepEqual(got, secrets) {
		t.Fatalf("got %v", got)
	}
}

func TestFilterSubsequence(t *testing.T) {
	got := names(Filter("db", secrets), secrets)
	if len(got) != 2 {
		t.Fatalf("want 2 matches, got %v", got)
	}
	// "dbc" is a subsequence of db-connection-string but not db-admin-password.
	got = names(Filter("dbc", secrets), secrets)
	if !reflect.DeepEqual(got, []string{"db-connection-string"}) {
		t.Fatalf("got %v", got)
	}
}

func TestFilterIsCaseInsensitive(t *testing.T) {
	if len(Filter("DB", secrets)) != 2 {
		t.Fatal("filter must ignore case")
	}
}

func TestFilterRanksWordStartsFirst(t *testing.T) {
	src := []string{"legacy-smtp-password", "db-admin-password"}
	got := names(Filter("pass", src), src)
	if len(got) != 2 {
		t.Fatalf("got %v", got)
	}
	src = []string{"unrelated-apex-item", "api-gateway-token"}
	if got := names(Filter("api", src), src); got[0] != "api-gateway-token" {
		t.Fatalf("word-start match should rank first, got %v", got)
	}
}

func TestFilterNoMatch(t *testing.T) {
	if got := Filter("zzz", secrets); len(got) != 0 {
		t.Fatalf("got %v", got)
	}
}

func TestFilterPositionsPointAtMatchedRunes(t *testing.T) {
	ms := Filter("dbc", secrets)
	m := ms[0]
	name := []rune(secrets[m.Index])
	var got string
	for _, p := range m.Positions {
		got += string(name[p])
	}
	if strings.ToLower(got) != "dbc" {
		t.Fatalf("positions spell %q", got)
	}
}

func TestHighlight(t *testing.T) {
	got := Highlight("abc", []int{0, 2}, func(s string) string { return "[" + s + "]" })
	if got != "[a]b[c]" {
		t.Fatalf("got %q", got)
	}
	if got := Highlight("abc", nil, strings.ToUpper); got != "abc" {
		t.Fatalf("got %q", got)
	}
}
