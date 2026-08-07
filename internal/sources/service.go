package sources

import (
	corev1 "k8s.io/api/core/v1"
)

// HostnamesFromService extracts hostnames from Service annotations.
func HostnamesFromService(svc *corev1.Service, f Filter) []string {
	if svc == nil || !f.MatchesAnnotations(svc.Annotations) {
		return nil
	}
	hosts := AnnotationHostnames(svc.Annotations, f.IgnoreHostnameAnnotation)
	hosts = append(hosts, InternalAnnotationHostnames(svc.Annotations, f.PublishInternal)...)
	return f.ApplyFilter(mergeHosts(hosts))
}
