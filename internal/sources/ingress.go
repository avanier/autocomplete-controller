package sources

import (
	networkingv1 "k8s.io/api/networking/v1"
)

// HostnamesFromIngress extracts hostnames from an Ingress (rules, TLS, annotations).
func HostnamesFromIngress(ing *networkingv1.Ingress, f Filter) []string {
	if ing == nil || !f.MatchesAnnotations(ing.Annotations) {
		return nil
	}

	var hosts []string
	for _, rule := range ing.Spec.Rules {
		if rule.Host != "" {
			hosts = append(hosts, rule.Host)
		}
	}
	for _, tls := range ing.Spec.TLS {
		hosts = append(hosts, tls.Hosts...)
	}
	hosts = append(hosts, AnnotationHostnames(ing.Annotations, f.IgnoreHostnameAnnotation)...)
	return f.ApplyFilter(mergeHosts(hosts))
}
