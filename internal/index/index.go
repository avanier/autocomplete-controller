package index

import (
	"sort"
	"strings"
	"sync"
)

// Index stores unique domains keyed by Kubernetes object identity for
// incremental add/update/delete, and serves prefix suggestions.
type Index struct {
	mu      sync.RWMutex
	byKey   map[string]map[string]struct{} // object key -> set of domains
	domains []string                       // sorted unique domains
}

// New creates an empty domain index.
func New() *Index {
	return &Index{
		byKey: make(map[string]map[string]struct{}),
	}
}

// Set replaces all domains associated with the given object key.
func (idx *Index) Set(key string, hosts []string) {
	normalized := normalizeHosts(hosts)

	idx.mu.Lock()
	defer idx.mu.Unlock()

	if len(normalized) == 0 {
		if _, ok := idx.byKey[key]; ok {
			delete(idx.byKey, key)
			idx.rebuildLocked()
		}
		return
	}

	set := make(map[string]struct{}, len(normalized))
	for _, h := range normalized {
		set[h] = struct{}{}
	}
	idx.byKey[key] = set
	idx.rebuildLocked()
}

// Delete removes all domains associated with the given object key.
func (idx *Index) Delete(key string) {
	idx.mu.Lock()
	defer idx.mu.Unlock()
	if _, ok := idx.byKey[key]; !ok {
		return
	}
	delete(idx.byKey, key)
	idx.rebuildLocked()
}

// Len returns the number of unique domains.
func (idx *Index) Len() int {
	idx.mu.RLock()
	defer idx.mu.RUnlock()
	return len(idx.domains)
}

// Suggest returns up to limit domains that start with prefix (case-insensitive).
func (idx *Index) Suggest(prefix string, limit int) []string {
	if limit <= 0 {
		return nil
	}
	prefix = strings.ToLower(strings.TrimSpace(prefix))
	if prefix == "" {
		return nil
	}

	idx.mu.RLock()
	defer idx.mu.RUnlock()

	i := sort.Search(len(idx.domains), func(i int) bool {
		return idx.domains[i] >= prefix
	})

	out := make([]string, 0, limit)
	for ; i < len(idx.domains) && len(out) < limit; i++ {
		d := idx.domains[i]
		if !strings.HasPrefix(d, prefix) {
			break
		}
		out = append(out, d)
	}
	return out
}

// Resolve returns an exact match, or the sole prefix match if there is exactly one.
func (idx *Index) Resolve(query string) (string, bool) {
	query = strings.ToLower(strings.TrimSpace(query))
	if query == "" {
		return "", false
	}

	idx.mu.RLock()
	defer idx.mu.RUnlock()

	i := sort.SearchStrings(idx.domains, query)
	if i < len(idx.domains) && idx.domains[i] == query {
		return idx.domains[i], true
	}

	matches := idx.suggestLocked(query, 2)
	if len(matches) == 1 {
		return matches[0], true
	}
	return "", false
}

func (idx *Index) suggestLocked(prefix string, limit int) []string {
	i := sort.Search(len(idx.domains), func(i int) bool {
		return idx.domains[i] >= prefix
	})
	out := make([]string, 0, limit)
	for ; i < len(idx.domains) && len(out) < limit; i++ {
		d := idx.domains[i]
		if !strings.HasPrefix(d, prefix) {
			break
		}
		out = append(out, d)
	}
	return out
}

func (idx *Index) rebuildLocked() {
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
	idx.domains = domains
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
