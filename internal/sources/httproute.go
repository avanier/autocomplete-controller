package sources

import (
	gatewayv1 "sigs.k8s.io/gateway-api/apis/v1"
)

// HostnamesFromHTTPRoute extracts hostnames from an HTTPRoute (spec + annotations).
func HostnamesFromHTTPRoute(route *gatewayv1.HTTPRoute, f Filter) []string {
	if route == nil || !f.MatchesAnnotations(route.Annotations) {
		return nil
	}

	var hosts []string
	for _, h := range route.Spec.Hostnames {
		hosts = append(hosts, string(h))
	}
	hosts = append(hosts, AnnotationHostnames(route.Annotations, f.IgnoreHostnameAnnotation)...)
	return f.ApplyFilter(mergeHosts(hosts))
}
