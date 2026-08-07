package sources

import (
	"strings"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"
)

const (
	// HostnameAnnotation is the external-dns hostname annotation.
	HostnameAnnotation = "external-dns.alpha.kubernetes.io/hostname"
	// InternalHostnameAnnotation is the external-dns internal hostname annotation.
	InternalHostnameAnnotation = "external-dns.alpha.kubernetes.io/internal-hostname"
)

// Filter controls which hostnames are accepted from Kubernetes objects.
type Filter struct {
	DomainFilter             []string
	ExcludeDomains           []string
	AnnotationFilter         string
	IgnoreHostnameAnnotation bool
	PublishInternal          bool
}

// ObjectKey builds a stable key for an object in the domain index.
func ObjectKey(kind, namespace, name string) string {
	return kind + "/" + namespace + "/" + name
}

// SplitHostnames splits a comma-separated hostname annotation value.
func SplitHostnames(value string) []string {
	if value == "" {
		return nil
	}
	parts := strings.Split(value, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

// AnnotationHostnames returns hostnames from the external-dns hostname annotation.
func AnnotationHostnames(annotations map[string]string, ignore bool) []string {
	if ignore || annotations == nil {
		return nil
	}
	return SplitHostnames(annotations[HostnameAnnotation])
}

// InternalAnnotationHostnames returns hostnames from the internal-hostname annotation.
func InternalAnnotationHostnames(annotations map[string]string, publishInternal bool) []string {
	if !publishInternal || annotations == nil {
		return nil
	}
	return SplitHostnames(annotations[InternalHostnameAnnotation])
}

// ApplyFilter keeps hostnames that pass domain include/exclude filters.
func (f Filter) ApplyFilter(hosts []string) []string {
	if len(hosts) == 0 {
		return nil
	}
	out := make([]string, 0, len(hosts))
	for _, h := range hosts {
		h = strings.ToLower(strings.Trim(strings.TrimSpace(h), "."))
		if h == "" || strings.Contains(h, "*") {
			continue
		}
		if !matchSuffixList(h, f.DomainFilter, true) {
			continue
		}
		if matchSuffixList(h, f.ExcludeDomains, false) {
			continue
		}
		out = append(out, h)
	}
	return out
}

// MatchesAnnotations returns true if the object satisfies the annotation filter.
// Filter format: "key" or "key=value".
func (f Filter) MatchesAnnotations(annotations map[string]string) bool {
	if f.AnnotationFilter == "" {
		return true
	}
	key, value, hasValue := strings.Cut(f.AnnotationFilter, "=")
	key = strings.TrimSpace(key)
	if key == "" {
		return true
	}
	if annotations == nil {
		return false
	}
	actual, ok := annotations[key]
	if !ok {
		return false
	}
	if !hasValue {
		return true
	}
	return actual == strings.TrimSpace(value)
}

// MatchesLabels returns true if object labels satisfy the configured label selector.
func MatchesLabels(selector string, objectLabels map[string]string) bool {
	if selector == "" {
		return true
	}
	sel, err := metav1.ParseToLabelSelector(selector)
	if err != nil {
		return false
	}
	ls, err := metav1.LabelSelectorAsSelector(sel)
	if err != nil {
		return false
	}
	return ls.Matches(labels.Set(objectLabels))
}

func matchSuffixList(host string, suffixes []string, allowEmpty bool) bool {
	if len(suffixes) == 0 {
		return allowEmpty
	}
	for _, s := range suffixes {
		s = strings.ToLower(strings.Trim(strings.TrimSpace(s), "."))
		if s == "" {
			continue
		}
		if host == s || strings.HasSuffix(host, "."+s) {
			return true
		}
	}
	return false
}

func mergeHosts(parts ...[]string) []string {
	seen := make(map[string]struct{})
	var out []string
	for _, part := range parts {
		for _, h := range part {
			h = strings.ToLower(strings.Trim(strings.TrimSpace(h), "."))
			if h == "" {
				continue
			}
			if _, ok := seen[h]; ok {
				continue
			}
			seen[h] = struct{}{}
			out = append(out, h)
		}
	}
	return out
}
