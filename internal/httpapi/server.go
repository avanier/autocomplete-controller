package httpapi

import (
	"encoding/json"
	"encoding/xml"
	"fmt"
	"html"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/rs/zerolog"

	"github.com/avanier/autocomplete-controller/internal/index"
	"github.com/avanier/autocomplete-controller/internal/metrics"
)

// Options configures the HTTP API.
type Options struct {
	PublicBaseURL         string
	OpenSearchShortName   string
	OpenSearchDescription string
	SuggestLimit          int
	Ready                 func() bool
}

// Server serves OpenSearch and health endpoints backed by a domain index.
type Server struct {
	idx    *index.Index
	opts   Options
	logger zerolog.Logger
	mux    *http.ServeMux
}

// New creates an HTTP API server.
func New(idx *index.Index, opts Options, logger zerolog.Logger) *Server {
	if opts.SuggestLimit <= 0 {
		opts.SuggestLimit = 10
	}
	if opts.OpenSearchShortName == "" {
		opts.OpenSearchShortName = "K8s Domains"
	}
	if opts.OpenSearchDescription == "" {
		opts.OpenSearchDescription = "Kubernetes cluster domain autocomplete"
	}
	if opts.PublicBaseURL == "" {
		opts.PublicBaseURL = "http://localhost:8080"
	}
	if opts.Ready == nil {
		opts.Ready = func() bool { return true }
	}

	s := &Server{idx: idx, opts: opts, logger: logger, mux: http.NewServeMux()}
	s.mux.HandleFunc("GET /{$}", s.handleIndex)
	s.mux.HandleFunc("GET /opensearch.xml", s.handleOpenSearch)
	s.mux.HandleFunc("GET /suggest", s.handleSuggest)
	s.mux.HandleFunc("GET /search", s.handleSearch)
	s.mux.Handle("GET /metrics", metrics.Handler())
	s.mux.HandleFunc("GET /healthz", s.handleHealthz)
	s.mux.HandleFunc("GET /readyz", s.handleReadyz)
	return s
}

// Handler returns the root HTTP handler.
func (s *Server) Handler() http.Handler {
	return s.mux
}

func (s *Server) handleIndex(w http.ResponseWriter, _ *http.Request) {
	base := strings.TrimRight(s.opts.PublicBaseURL, "/")
	name := html.EscapeString(s.opts.OpenSearchShortName)
	desc := html.EscapeString(s.opts.OpenSearchDescription)
	osd := html.EscapeString(base + "/opensearch.xml")

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = fmt.Fprintf(w, `<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <title>%s</title>
  <meta name="description" content="%s">
  <link rel="search"
        type="application/opensearchdescription+xml"
        title="%s"
        href="%s">
</head>
<body>
  <h1>%s</h1>
  <p>%s</p>
  <p>OpenSearch: <a href="%s">%s</a></p>
  <p>Visit this page in Chromium-based browsers (e.g. Brave/Chrome) so the engine
  can be discovered with suggestions, then enable it as site search (a keyword
  alias is enough; it does not need to be the default search engine). Turn on
  search suggestions in the browser (Brave: Improve search suggestions;
  Chrome: Autocomplete searches and URLs).</p>
</body>
</html>
`, name, desc, name, osd, name, desc, osd, osd)
}

func (s *Server) handleHealthz(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("ok"))
}

func (s *Server) handleReadyz(w http.ResponseWriter, _ *http.Request) {
	if !s.opts.Ready() {
		http.Error(w, "not ready", http.StatusServiceUnavailable)
		return
	}
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("ok"))
}

func (s *Server) handleSuggest(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	metrics.SuggestRequests.Inc()
	defer func() {
		metrics.SuggestDuration.Update(time.Since(start).Seconds())
	}()

	q := r.URL.Query().Get("q")
	if q == "" {
		q = r.URL.Query().Get("searchTerms")
	}

	suggestions := s.idx.Suggest(q, s.opts.SuggestLimit)
	descriptions := make([]string, len(suggestions))
	urls := make([]string, len(suggestions))
	for i, d := range suggestions {
		descriptions[i] = "Kubernetes domain"
		urls[i] = "https://" + d
	}

	payload := []any{q, suggestions, descriptions, urls}
	w.Header().Set("Content-Type", "application/x-suggestions+json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if err := json.NewEncoder(w).Encode(payload); err != nil {
		s.logger.Error().Err(err).Msg("encode suggest response")
	}
}

func (s *Server) handleSearch(w http.ResponseWriter, r *http.Request) {
	metrics.SearchRequests.Inc()
	q := r.URL.Query().Get("q")
	if q == "" {
		q = r.URL.Query().Get("searchTerms")
	}

	host, ok := s.idx.Resolve(q)
	if !ok {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusNotFound)
		_, _ = fmt.Fprintf(w, "<!doctype html><title>No match</title><p>No domain matched %s.</p>", html.EscapeString(q))
		return
	}
	target := url.URL{Scheme: "https", Host: host}
	http.Redirect(w, r, target.String(), http.StatusFound)
}

type openSearchDescription struct {
	XMLName       xml.Name        `xml:"OpenSearchDescription"`
	XMLNS         string          `xml:"xmlns,attr"`
	ShortName     string          `xml:"ShortName"`
	Description   string          `xml:"Description"`
	InputEncoding string          `xml:"InputEncoding"`
	URLs          []openSearchURL `xml:"Url"`
}

type openSearchURL struct {
	Type     string `xml:"type,attr"`
	Method   string `xml:"method,attr"`
	Template string `xml:"template,attr"`
}

func (s *Server) handleOpenSearch(w http.ResponseWriter, _ *http.Request) {
	base := strings.TrimRight(s.opts.PublicBaseURL, "/")
	doc := openSearchDescription{
		XMLNS:         "http://a9.com/-/spec/opensearch/1.1/",
		ShortName:     s.opts.OpenSearchShortName,
		Description:   s.opts.OpenSearchDescription,
		InputEncoding: "UTF-8",
		URLs: []openSearchURL{
			{Type: "text/html", Method: "GET", Template: base + "/search?q={searchTerms}"},
			{Type: "application/x-suggestions+json", Method: "GET", Template: base + "/suggest?q={searchTerms}"},
		},
	}

	w.Header().Set("Content-Type", "application/opensearchdescription+xml; charset=utf-8")
	_, _ = w.Write([]byte(xml.Header))
	enc := xml.NewEncoder(w)
	enc.Indent("", "  ")
	if err := enc.Encode(doc); err != nil {
		s.logger.Error().Err(err).Msg("encode opensearch.xml")
	}
}
