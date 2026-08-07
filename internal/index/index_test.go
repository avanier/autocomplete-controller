package index_test

import (
	"testing"

	"github.com/avanier/autocomplete-controller/internal/index"
)

func TestSuggestPrefix(t *testing.T) {
	idx := index.New()
	idx.Set("Ingress/default/a", []string{"firewall.example.com", "firmware.internal.example.com", "api.example.com"})
	idx.Set("Service/default/b", []string{"foo.example.com"})

	got := idx.Suggest("fir", 10)
	if len(got) != 2 {
		t.Fatalf("expected 2 suggestions, got %v", got)
	}
	if got[0] != "firewall.example.com" || got[1] != "firmware.internal.example.com" {
		t.Fatalf("unexpected order: %v", got)
	}

	got = idx.Suggest("FIR", 1)
	if len(got) != 1 || got[0] != "firewall.example.com" {
		t.Fatalf("limit/case failed: %v", got)
	}
}

func TestSetReplaceAndDelete(t *testing.T) {
	idx := index.New()
	idx.Set("Ingress/ns/a", []string{"a.example.com", "b.example.com"})
	if idx.Len() != 2 {
		t.Fatalf("len=%d", idx.Len())
	}

	idx.Set("Ingress/ns/a", []string{"c.example.com"})
	if idx.Len() != 1 {
		t.Fatalf("after replace len=%d", idx.Len())
	}
	if _, ok := idx.Resolve("a.example.com"); ok {
		t.Fatal("old host should be gone")
	}

	idx.Delete("Ingress/ns/a")
	if idx.Len() != 0 {
		t.Fatalf("after delete len=%d", idx.Len())
	}
}

func TestResolveExactAndSolePrefix(t *testing.T) {
	idx := index.New()
	idx.Set("k", []string{"app.example.com", "api.example.com"})

	if host, ok := idx.Resolve("app.example.com"); !ok || host != "app.example.com" {
		t.Fatalf("exact: %q %v", host, ok)
	}
	if host, ok := idx.Resolve("app"); !ok || host != "app.example.com" {
		t.Fatalf("sole prefix: %q %v", host, ok)
	}
	if _, ok := idx.Resolve("a"); ok {
		t.Fatal("ambiguous prefix should not resolve")
	}
}

func TestSkipsWildcards(t *testing.T) {
	idx := index.New()
	idx.Set("k", []string{"*.example.com", "www.example.com"})
	if idx.Len() != 1 {
		t.Fatalf("len=%d", idx.Len())
	}
}
