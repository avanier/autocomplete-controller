package index

import (
	"sort"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/hbollon/go-edlib"
)

const (
	substringScore = 0.85
	fuzzyJWMin     = 0.75
	scoreFloor     = 0.4
)

// Index stores unique domains keyed by Kubernetes object identity for
// incremental add/update/delete, and serves ranked suggestions from an
// immutable published domain snapshot.
type Index struct {
	mu      sync.Mutex // writers only (byKey + publish)
	byKey   map[string]map[string]struct{}
	domains atomic.Pointer[[]string] // immutable published snapshot
}

// New creates an empty domain index.
func New() *Index {
	idx := &Index{
		byKey: make(map[string]map[string]struct{}),
	}
	empty := []string{}
	idx.domains.Store(&empty)
	return idx
}

// Set replaces all domains associated with the given object key.
func (idx *Index) Set(key string, hosts []string) {
	normalized := normalizeHosts(hosts)

	idx.mu.Lock()
	defer idx.mu.Unlock()

	if len(normalized) == 0 {
		if _, ok := idx.byKey[key]; ok {
			delete(idx.byKey, key)
			idx.publishLocked()
		}
		return
	}

	set := make(map[string]struct{}, len(normalized))
	for _, h := range normalized {
		set[h] = struct{}{}
	}
	idx.byKey[key] = set
	idx.publishLocked()
}

// Delete removes all domains associated with the given object key.
func (idx *Index) Delete(key string) {
	idx.mu.Lock()
	defer idx.mu.Unlock()
	if _, ok := idx.byKey[key]; !ok {
		return
	}
	delete(idx.byKey, key)
	idx.publishLocked()
}

// Len returns the number of unique domains.
func (idx *Index) Len() int {
	return len(idx.snapshot())
}

// Suggest returns up to limit domains ranked by left-biased fuzzy match.
func (idx *Index) Suggest(query string, limit int) []string {
	if limit <= 0 {
		return nil
	}
	query = strings.ToLower(strings.TrimSpace(query))
	if query == "" {
		return nil
	}

	domains := idx.snapshot()
	type scored struct {
		domain string
		score  float64
	}
	matches := make([]scored, 0)
	for _, d := range domains {
		s := scoreDomain(query, d)
		if s < scoreFloor {
			continue
		}
		matches = append(matches, scored{domain: d, score: s})
	}
	sort.SliceStable(matches, func(i, j int) bool {
		if matches[i].score != matches[j].score {
			return matches[i].score > matches[j].score
		}
		return matches[i].domain < matches[j].domain
	})
	if len(matches) > limit {
		matches = matches[:limit]
	}
	out := make([]string, len(matches))
	for i, m := range matches {
		out[i] = m.domain
	}
	return out
}

// Resolve returns an exact match, or the sole prefix match if there is exactly one.
func (idx *Index) Resolve(query string) (string, bool) {
	query = strings.ToLower(strings.TrimSpace(query))
	if query == "" {
		return "", false
	}

	domains := idx.snapshot()
	i := sort.SearchStrings(domains, query)
	if i < len(domains) && domains[i] == query {
		return domains[i], true
	}

	matches := prefixSuggest(domains, query, 2)
	if len(matches) == 1 {
		return matches[0], true
	}
	return "", false
}

func (idx *Index) snapshot() []string {
	p := idx.domains.Load()
	if p == nil {
		return nil
	}
	return *p
}

// publishLocked builds a new sorted unique domain slice from byKey and
// atomically publishes it. Must be called with idx.mu held.
func (idx *Index) publishLocked() {
	uniq := make(map[string]struct{})
	for _, set := range idx.byKey {
		for d := range set {
			uniq[d] = struct{}{}
		}
	}
	domains := make([]string, 0, len(uniq))
	for d := range uniq {
		domains = append(domains, d)
	}
	sort.Strings(domains)
	idx.domains.Store(&domains)
}

func prefixSuggest(domains []string, prefix string, limit int) []string {
	i := sort.Search(len(domains), func(i int) bool {
		return domains[i] >= prefix
	})
	out := make([]string, 0, limit)
	for ; i < len(domains) && len(out) < limit; i++ {
		d := domains[i]
		if !strings.HasPrefix(d, prefix) {
			break
		}
		out = append(out, d)
	}
	return out
}

func scoreDomain(query, fqdn string) float64 {
	labels := strings.Split(fqdn, ".")
	best := 0.0
	for i, label := range labels {
		sim := labelSimilarity(query, label)
		if sim <= 0 {
			continue
		}
		weighted := sim / float64(1+i)
		if weighted > best {
			best = weighted
		}
	}
	return best
}

func labelSimilarity(query, label string) float64 {
	if label == "" {
		return 0
	}
	if strings.HasPrefix(label, query) {
		return 1.0
	}
	if strings.Contains(label, query) {
		return substringScore
	}

	jw := float64(edlib.JaroWinklerSimilarity(query, label))
	if jw < fuzzyJWMin {
		return 0
	}
	maxDist := len(query) / 2
	if maxDist < 1 {
		maxDist = 1
	}
	if edlib.DamerauLevenshteinDistance(query, label) > maxDist {
		return 0
	}
	return jw
}

func normalizeHosts(hosts []string) []string {
	seen := make(map[string]struct{}, len(hosts))
	out := make([]string, 0, len(hosts))
	for _, h := range hosts {
		h = strings.ToLower(strings.Trim(strings.TrimSpace(h), "."))
		if h == "" || strings.Contains(h, "*") {
			continue
		}
		if _, ok := seen[h]; ok {
			continue
		}
		seen[h] = struct{}{}
		out = append(out, h)
	}
	return out
}
