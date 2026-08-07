package metrics

import (
	"net/http"

	vmmetrics "github.com/VictoriaMetrics/metrics"
)

var (
	// IndexedDomains is the current number of unique domains in the index.
	IndexedDomains = vmmetrics.NewGauge(`autocomplete_indexed_domains`, nil)

	// SourceEvents counts informer add/update/delete events by source kind.
	SourceEvents = func(kind, action string) *vmmetrics.Counter {
		return vmmetrics.GetOrCreateCounter(`autocomplete_source_events_total{kind="` + kind + `",action="` + action + `"}`)
	}

	// SuggestRequests counts suggestion requests.
	SuggestRequests = vmmetrics.NewCounter(`autocomplete_suggest_requests_total`)

	// SuggestDuration tracks suggestion handler latency in seconds.
	SuggestDuration = vmmetrics.NewHistogram(`autocomplete_suggest_duration_seconds`)

	// SearchRequests counts search redirect requests.
	SearchRequests = vmmetrics.NewCounter(`autocomplete_search_requests_total`)
)

// Handler writes Prometheus-format metrics including process metrics.
func Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		vmmetrics.WritePrometheus(w, true)
	})
}

// SetIndexedDomains updates the gauge for unique indexed domains.
func SetIndexedDomains(n int) {
	IndexedDomains.Set(float64(n))
}
