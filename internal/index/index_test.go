package index_test

import (
	"sync"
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

func TestSuggestLeftBiasedFuzzy(t *testing.T) {
	idx := index.New()
	idx.Set("k", []string{
		"motor.example.com",
		"matamo.example.com",
		"web.modem.example.com",
	})

	got := idx.Suggest("mo", 10)
	want := []string{
		"motor.example.com",
		"matamo.example.com",
		"web.modem.example.com",
	}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
}

func TestSuggestTypoFuzzy(t *testing.T) {
	idx := index.New()
	idx.Set("k", []string{"motor.example.com", "matamo.example.com"})

	got := idx.Suggest("motro", 10)
	if len(got) == 0 || got[0] != "motor.example.com" {
		t.Fatalf("expected motor.example.com first for typo, got %v", got)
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

func TestSuggestConcurrentWithSet(t *testing.T) {
	idx := index.New()
	idx.Set("seed", []string{"alpha.example.com", "beta.example.com", "gamma.example.com"})

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			for j := 0; j < 50; j++ {
				got := idx.Suggest("a", 10)
				if got == nil {
					continue
				}
				// Snapshot must be a coherent slice; length is non-negative and
				// entries are non-empty when present.
				for _, d := range got {
					if d == "" {
						t.Errorf("empty domain in suggestion set")
						return
					}
				}
				_ = n
			}
		}(i)
	}
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			for j := 0; j < 50; j++ {
				idx.Set("writer", []string{
					"alpha.example.com",
					"delta.example.com",
					"epsilon.example.com",
				})
				idx.Set("writer", []string{"zeta.example.com"})
				_ = n
			}
		}(i)
	}
	wg.Wait()
}
