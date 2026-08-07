package sources_test

import (
	"testing"

	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	gatewayv1 "sigs.k8s.io/gateway-api/apis/v1"

	"github.com/avanier/autocomplete-controller/internal/sources"
)

func TestHostnamesFromIngress(t *testing.T) {
	ing := &networkingv1.Ingress{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "demo",
			Namespace: "default",
			Annotations: map[string]string{
				sources.HostnameAnnotation: "extra.example.com, other.example.com",
			},
		},
		Spec: networkingv1.IngressSpec{
			Rules: []networkingv1.IngressRule{
				{Host: "app.example.com"},
				{Host: "*.wild.example.com"},
			},
			TLS: []networkingv1.IngressTLS{
				{Hosts: []string{"tls.example.com"}},
			},
		},
	}

	got := sources.HostnamesFromIngress(ing, sources.Filter{})
	want := map[string]bool{
		"app.example.com":   true,
		"tls.example.com":   true,
		"extra.example.com": true,
		"other.example.com": true,
	}
	if len(got) != len(want) {
		t.Fatalf("got %v", got)
	}
	for _, h := range got {
		if !want[h] {
			t.Fatalf("unexpected host %q in %v", h, got)
		}
	}
}

func TestHostnamesFromIngressDomainFilter(t *testing.T) {
	ing := &networkingv1.Ingress{
		Spec: networkingv1.IngressSpec{
			Rules: []networkingv1.IngressRule{
				{Host: "app.example.com"},
				{Host: "app.other.com"},
			},
		},
	}
	got := sources.HostnamesFromIngress(ing, sources.Filter{
		DomainFilter:   []string{"example.com"},
		ExcludeDomains: []string{"app.example.com"},
	})
	if len(got) != 0 {
		t.Fatalf("expected empty after exclude, got %v", got)
	}

	got = sources.HostnamesFromIngress(ing, sources.Filter{DomainFilter: []string{"example.com"}})
	if len(got) != 1 || got[0] != "app.example.com" {
		t.Fatalf("got %v", got)
	}
}

func TestHostnamesFromService(t *testing.T) {
	svc := &corev1.Service{
		ObjectMeta: metav1.ObjectMeta{
			Annotations: map[string]string{
				sources.HostnameAnnotation:         "svc.example.com",
				sources.InternalHostnameAnnotation: "svc.internal.example.com",
			},
		},
	}

	got := sources.HostnamesFromService(svc, sources.Filter{})
	if len(got) != 1 || got[0] != "svc.example.com" {
		t.Fatalf("default: %v", got)
	}

	got = sources.HostnamesFromService(svc, sources.Filter{PublishInternal: true})
	if len(got) != 2 {
		t.Fatalf("publish internal: %v", got)
	}

	got = sources.HostnamesFromService(svc, sources.Filter{IgnoreHostnameAnnotation: true})
	if len(got) != 0 {
		t.Fatalf("ignore annotation: %v", got)
	}
}

func TestHostnamesFromHTTPRoute(t *testing.T) {
	h1 := gatewayv1.Hostname("route.example.com")
	h2 := gatewayv1.Hostname("api.example.com")
	route := &gatewayv1.HTTPRoute{
		ObjectMeta: metav1.ObjectMeta{
			Annotations: map[string]string{
				sources.HostnameAnnotation: "anno.example.com",
			},
		},
		Spec: gatewayv1.HTTPRouteSpec{
			Hostnames: []gatewayv1.Hostname{h1, h2},
		},
	}

	got := sources.HostnamesFromHTTPRoute(route, sources.Filter{})
	if len(got) != 3 {
		t.Fatalf("got %v", got)
	}
}

func TestAnnotationFilter(t *testing.T) {
	f := sources.Filter{AnnotationFilter: "team=platform"}
	ing := &networkingv1.Ingress{
		ObjectMeta: metav1.ObjectMeta{
			Annotations: map[string]string{"team": "platform"},
		},
		Spec: networkingv1.IngressSpec{
			Rules: []networkingv1.IngressRule{{Host: "ok.example.com"}},
		},
	}
	if len(sources.HostnamesFromIngress(ing, f)) != 1 {
		t.Fatal("expected match")
	}
	ing.Annotations["team"] = "other"
	if len(sources.HostnamesFromIngress(ing, f)) != 0 {
		t.Fatal("expected reject")
	}
}
