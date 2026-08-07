package controller

import (
	"context"
	"fmt"
	"strings"
	"sync/atomic"
	"time"

	"github.com/rs/zerolog"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	utilruntime "k8s.io/apimachinery/pkg/util/runtime"
	"k8s.io/client-go/informers"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/tools/cache"
	gatewayv1 "sigs.k8s.io/gateway-api/apis/v1"
	gatewayclientset "sigs.k8s.io/gateway-api/pkg/client/clientset/versioned"
	gatewayinformers "sigs.k8s.io/gateway-api/pkg/client/informers/externalversions"

	"github.com/avanier/autocomplete-controller/internal/config"
	"github.com/avanier/autocomplete-controller/internal/index"
	"github.com/avanier/autocomplete-controller/internal/metrics"
	"github.com/avanier/autocomplete-controller/internal/sources"
)

const (
	kindService   = "Service"
	kindIngress   = "Ingress"
	kindHTTPRoute = "HTTPRoute"
)

// Controller watches Kubernetes sources and updates the domain index.
type Controller struct {
	cfg           config.Config
	filter        sources.Filter
	idx           *index.Index
	logger        zerolog.Logger
	kubeClient    kubernetes.Interface
	gatewayClient gatewayclientset.Interface
	ready         atomic.Bool
}

// New creates a controller.
func New(
	cfg config.Config,
	idx *index.Index,
	kubeClient kubernetes.Interface,
	gatewayClient gatewayclientset.Interface,
	logger zerolog.Logger,
) *Controller {
	return &Controller{
		cfg:           cfg,
		idx:           idx,
		logger:        logger,
		kubeClient:    kubeClient,
		gatewayClient: gatewayClient,
		filter: sources.Filter{
			DomainFilter:             cfg.DomainFilter,
			ExcludeDomains:           cfg.ExcludeDomains,
			AnnotationFilter:         cfg.AnnotationFilter,
			IgnoreHostnameAnnotation: cfg.IgnoreHostnameAnnotation,
			PublishInternal:          cfg.PublishInternal,
		},
	}
}

// Ready reports whether informers have synced.
func (c *Controller) Ready() bool {
	return c.ready.Load()
}

// Run starts informers and blocks until ctx is cancelled.
func (c *Controller) Run(ctx context.Context) error {
	namespace := c.cfg.Namespace
	if namespace == "" {
		namespace = metav1.NamespaceAll
	}

	opts := []informers.SharedInformerOption{
		informers.WithNamespace(namespace),
	}
	if c.cfg.LabelSelector != "" {
		opts = append(opts, informers.WithTweakListOptions(func(lo *metav1.ListOptions) {
			lo.LabelSelector = c.cfg.LabelSelector
		}))
	}

	factory := informers.NewSharedInformerFactoryWithOptions(c.kubeClient, 10*time.Minute, opts...)
	svcInformer := factory.Core().V1().Services().Informer()
	ingInformer := factory.Networking().V1().Ingresses().Informer()

	if _, err := svcInformer.AddEventHandler(c.serviceHandlers()); err != nil {
		return fmt.Errorf("service handlers: %w", err)
	}
	if _, err := ingInformer.AddEventHandler(c.ingressHandlers()); err != nil {
		return fmt.Errorf("ingress handlers: %w", err)
	}

	syncs := []cache.InformerSynced{
		svcInformer.HasSynced,
		ingInformer.HasSynced,
	}

	var gatewayFactory gatewayinformers.SharedInformerFactory
	if c.gatewayClient != nil {
		available, err := c.httpRoutesAvailable(ctx)
		if err != nil {
			c.logger.Warn().Err(err).Msg("failed to probe HTTPRoute availability; continuing without Gateway API")
		} else if available {
			gwOpts := []gatewayinformers.SharedInformerOption{
				gatewayinformers.WithNamespace(namespace),
			}
			if c.cfg.LabelSelector != "" {
				gwOpts = append(gwOpts, gatewayinformers.WithTweakListOptions(func(lo *metav1.ListOptions) {
					lo.LabelSelector = c.cfg.LabelSelector
				}))
			}
			gatewayFactory = gatewayinformers.NewSharedInformerFactoryWithOptions(c.gatewayClient, 10*time.Minute, gwOpts...)
			routeInformer := gatewayFactory.Gateway().V1().HTTPRoutes().Informer()
			if _, err := routeInformer.AddEventHandler(c.httpRouteHandlers()); err != nil {
				return fmt.Errorf("httproute handlers: %w", err)
			}
			syncs = append(syncs, routeInformer.HasSynced)
			c.logger.Info().Msg("watching HTTPRoute resources")
		} else {
			c.logger.Info().Msg("HTTPRoute CRD not available; skipping Gateway API source")
		}
	}

	factory.Start(ctx.Done())
	if gatewayFactory != nil {
		gatewayFactory.Start(ctx.Done())
	}

	c.logger.Info().Str("namespace", namespace).Msg("waiting for informer caches to sync")
	if !cache.WaitForCacheSync(ctx.Done(), syncs...) {
		return fmt.Errorf("timed out waiting for caches to sync")
	}
	c.ready.Store(true)
	metrics.SetIndexedDomains(c.idx.Len())
	c.logger.Info().Int("domains", c.idx.Len()).Msg("informers synced")

	<-ctx.Done()
	return nil
}

func (c *Controller) httpRoutesAvailable(ctx context.Context) (bool, error) {
	_, err := c.gatewayClient.GatewayV1().HTTPRoutes(metav1.NamespaceAll).List(ctx, metav1.ListOptions{Limit: 1})
	if err != nil {
		if apierrors.IsNotFound(err) {
			return false, nil
		}
		msg := err.Error()
		if strings.Contains(msg, "no matches for kind") ||
			strings.Contains(msg, "the server could not find the requested resource") ||
			strings.Contains(msg, "failed to get API group resources") {
			return false, nil
		}
		// Prefer treating discovery/list errors as unavailable rather than failing startup.
		c.logger.Debug().Err(err).Msg("HTTPRoute list probe failed")
		return false, nil
	}
	return true, nil
}

func (c *Controller) serviceHandlers() cache.ResourceEventHandler {
	return cache.ResourceEventHandlerFuncs{
		AddFunc: func(obj any) {
			svc, ok := obj.(*corev1.Service)
			if !ok {
				return
			}
			c.applyService(svc, "add")
		},
		UpdateFunc: func(_, newObj any) {
			svc, ok := newObj.(*corev1.Service)
			if !ok {
				return
			}
			c.applyService(svc, "update")
		},
		DeleteFunc: func(obj any) {
			svc, ok := obj.(*corev1.Service)
			if !ok {
				tombstone, ok := obj.(cache.DeletedFinalStateUnknown)
				if !ok {
					utilruntime.HandleError(fmt.Errorf("unexpected service delete object %T", obj))
					return
				}
				svc, ok = tombstone.Obj.(*corev1.Service)
				if !ok {
					utilruntime.HandleError(fmt.Errorf("unexpected service tombstone %T", tombstone.Obj))
					return
				}
			}
			key := sources.ObjectKey(kindService, svc.Namespace, svc.Name)
			c.idx.Delete(key)
			metrics.SourceEvents(kindService, "delete").Inc()
			metrics.SetIndexedDomains(c.idx.Len())
		},
	}
}

func (c *Controller) applyService(svc *corev1.Service, action string) {
	key := sources.ObjectKey(kindService, svc.Namespace, svc.Name)
	hosts := sources.HostnamesFromService(svc, c.filter)
	c.idx.Set(key, hosts)
	metrics.SourceEvents(kindService, action).Inc()
	metrics.SetIndexedDomains(c.idx.Len())
}

func (c *Controller) ingressHandlers() cache.ResourceEventHandler {
	return cache.ResourceEventHandlerFuncs{
		AddFunc: func(obj any) {
			ing, ok := obj.(*networkingv1.Ingress)
			if !ok {
				return
			}
			c.applyIngress(ing, "add")
		},
		UpdateFunc: func(_, newObj any) {
			ing, ok := newObj.(*networkingv1.Ingress)
			if !ok {
				return
			}
			c.applyIngress(ing, "update")
		},
		DeleteFunc: func(obj any) {
			ing, ok := obj.(*networkingv1.Ingress)
			if !ok {
				tombstone, ok := obj.(cache.DeletedFinalStateUnknown)
				if !ok {
					utilruntime.HandleError(fmt.Errorf("unexpected ingress delete object %T", obj))
					return
				}
				ing, ok = tombstone.Obj.(*networkingv1.Ingress)
				if !ok {
					utilruntime.HandleError(fmt.Errorf("unexpected ingress tombstone %T", tombstone.Obj))
					return
				}
			}
			key := sources.ObjectKey(kindIngress, ing.Namespace, ing.Name)
			c.idx.Delete(key)
			metrics.SourceEvents(kindIngress, "delete").Inc()
			metrics.SetIndexedDomains(c.idx.Len())
		},
	}
}

func (c *Controller) applyIngress(ing *networkingv1.Ingress, action string) {
	key := sources.ObjectKey(kindIngress, ing.Namespace, ing.Name)
	hosts := sources.HostnamesFromIngress(ing, c.filter)
	c.idx.Set(key, hosts)
	metrics.SourceEvents(kindIngress, action).Inc()
	metrics.SetIndexedDomains(c.idx.Len())
}

func (c *Controller) httpRouteHandlers() cache.ResourceEventHandler {
	return cache.ResourceEventHandlerFuncs{
		AddFunc: func(obj any) {
			route, ok := obj.(*gatewayv1.HTTPRoute)
			if !ok {
				return
			}
			c.applyHTTPRoute(route, "add")
		},
		UpdateFunc: func(_, newObj any) {
			route, ok := newObj.(*gatewayv1.HTTPRoute)
			if !ok {
				return
			}
			c.applyHTTPRoute(route, "update")
		},
		DeleteFunc: func(obj any) {
			route, ok := obj.(*gatewayv1.HTTPRoute)
			if !ok {
				tombstone, ok := obj.(cache.DeletedFinalStateUnknown)
				if !ok {
					utilruntime.HandleError(fmt.Errorf("unexpected httproute delete object %T", obj))
					return
				}
				route, ok = tombstone.Obj.(*gatewayv1.HTTPRoute)
				if !ok {
					utilruntime.HandleError(fmt.Errorf("unexpected httproute tombstone %T", tombstone.Obj))
					return
				}
			}
			key := sources.ObjectKey(kindHTTPRoute, route.Namespace, route.Name)
			c.idx.Delete(key)
			metrics.SourceEvents(kindHTTPRoute, "delete").Inc()
			metrics.SetIndexedDomains(c.idx.Len())
		},
	}
}

func (c *Controller) applyHTTPRoute(route *gatewayv1.HTTPRoute, action string) {
	key := sources.ObjectKey(kindHTTPRoute, route.Namespace, route.Name)
	hosts := sources.HostnamesFromHTTPRoute(route, c.filter)
	c.idx.Set(key, hosts)
	metrics.SourceEvents(kindHTTPRoute, action).Inc()
	metrics.SetIndexedDomains(c.idx.Len())
}
