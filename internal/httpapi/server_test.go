package httpapi_test

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rs/zerolog"

	"github.com/avanier/autocomplete-controller/internal/httpapi"
	"github.com/avanier/autocomplete-controller/internal/index"
)

func TestSuggestAndOpenSearch(t *testing.T) {
	idx := index.New()
	idx.Set("Ingress/default/demo", []string{"firewall.example.com", "firmware.example.com"})

	ready := false
	srv := httpapi.New(idx, httpapi.Options{
		PublicBaseURL:         "https://autocomplete.example.com",
		OpenSearchShortName:   "K8s Domains",
		OpenSearchDescription: "test",
		SuggestLimit:          10,
		Ready:                 func() bool { return ready },
	}, zerolog.Nop())

	t.Run("suggest", func(t *testing.T) {
		req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/suggest?q=fir", nil)
		rr := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rr, req)
		if rr.Code != http.StatusOK {
			t.Fatalf("status=%d", rr.Code)
		}
		ct := rr.Header().Get("Content-Type")
		if !strings.Contains(ct, "application/x-suggestions+json") {
			t.Fatalf("content-type=%q", ct)
		}
		var payload []any
		if err := json.Unmarshal(rr.Body.Bytes(), &payload); err != nil {
			t.Fatal(err)
		}
		if len(payload) < 2 {
			t.Fatalf("payload=%v", payload)
		}
		if payload[0] != "fir" {
			t.Fatalf("query echo=%v", payload[0])
		}
		suggestions, ok := payload[1].([]any)
		if !ok || len(suggestions) != 2 {
			t.Fatalf("suggestions=%v", payload[1])
		}
	})

	t.Run("index discovery page", func(t *testing.T) {
		req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil)
		rr := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rr, req)
		if rr.Code != http.StatusOK {
			t.Fatalf("status=%d", rr.Code)
		}
		body := rr.Body.String()
		if !strings.Contains(rr.Header().Get("Content-Type"), "text/html") {
			t.Fatalf("content-type=%q", rr.Header().Get("Content-Type"))
		}
		if !strings.Contains(body, `rel="search"`) {
			t.Fatalf("missing rel=search: %s", body)
		}
		if !strings.Contains(body, `type="application/opensearchdescription+xml"`) {
			t.Fatalf("missing opensearch type: %s", body)
		}
		if !strings.Contains(body, `href="https://autocomplete.example.com/opensearch.xml"`) {
			t.Fatalf("missing opensearch href: %s", body)
		}
		if !strings.Contains(body, `title="K8s Domains"`) {
			t.Fatalf("missing title: %s", body)
		}
	})

	t.Run("opensearch.xml", func(t *testing.T) {
		req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/opensearch.xml", nil)
		rr := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rr, req)
		if rr.Code != http.StatusOK {
			t.Fatalf("status=%d", rr.Code)
		}
		body, _ := io.ReadAll(rr.Body)
		if !strings.Contains(string(body), "application/x-suggestions+json") {
			t.Fatalf("missing suggestions url: %s", body)
		}
		if !strings.Contains(string(body), "https://autocomplete.example.com/suggest?q={searchTerms}") {
			t.Fatalf("missing suggest template: %s", body)
		}
		var doc struct {
			ShortName string `xml:"ShortName"`
		}
		if err := xml.Unmarshal(body, &doc); err != nil {
			t.Fatal(err)
		}
		if doc.ShortName != "K8s Domains" {
			t.Fatalf("shortname=%q", doc.ShortName)
		}
	})

	t.Run("search redirect", func(t *testing.T) {
		req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/search?q=firewall.example.com", nil)
		rr := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rr, req)
		if rr.Code != http.StatusFound {
			t.Fatalf("status=%d body=%s", rr.Code, rr.Body.String())
		}
		if loc := rr.Header().Get("Location"); loc != "https://firewall.example.com" {
			t.Fatalf("location=%q", loc)
		}
	})

	t.Run("readyz", func(t *testing.T) {
		req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/readyz", nil)
		rr := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rr, req)
		if rr.Code != http.StatusServiceUnavailable {
			t.Fatalf("expected 503, got %d", rr.Code)
		}
		ready = true
		rr = httptest.NewRecorder()
		srv.Handler().ServeHTTP(rr, req)
		if rr.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", rr.Code)
		}
	})
}
