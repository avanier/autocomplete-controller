package config

import (
	"strings"

	"github.com/spf13/pflag"
	"github.com/spf13/viper"
)

const envPrefix = "AUTOCOMPLETE"

// Config holds runtime configuration for the controller.
type Config struct {
	ListenAddress            string
	PublicBaseURL            string
	OpenSearchShortName      string
	OpenSearchDescription    string
	KubeConfig               string
	Namespace                string
	DomainFilter             []string
	ExcludeDomains           []string
	AnnotationFilter         string
	LabelSelector            string
	IgnoreHostnameAnnotation bool
	PublishInternal          bool
	SuggestLimit             int
	LogLevel                 string
	LogFormat                string
}

// BindFlags registers configuration flags on the given flag set and binds them to viper.
func BindFlags(fs *pflag.FlagSet) {
	fs.String("listen-address", ":8080", "HTTP listen address")
	fs.String("public-base-url", "http://localhost:8080", "Public base URL used in OpenSearch templates")
	fs.String("opensearch-short-name", "K8s Domains", "OpenSearch ShortName (max 16 chars recommended)")
	fs.String("opensearch-description", "Kubernetes cluster domain autocomplete", "OpenSearch Description")
	fs.String("kubeconfig", "", "Path to kubeconfig (empty uses in-cluster config)")
	fs.String("namespace", "", "Namespace to watch (empty = all namespaces)")
	fs.StringSlice("domain-filter", nil, "Only include domains matching these suffixes")
	fs.StringSlice("exclude-domains", nil, "Exclude domains matching these suffixes")
	fs.String("annotation-filter", "", "Require this annotation key[=value] on source objects")
	fs.String("label-selector", "", "Kubernetes label selector for source objects")
	fs.Bool("ignore-hostname-annotation", false, "Ignore external-dns hostname annotations; use spec hosts only")
	fs.Bool("publish-internal", false, "Also publish Service internal-hostname annotations")
	fs.Int("suggest-limit", 10, "Maximum number of suggestions to return")
	fs.String("log-level", "info", "Log level (trace, debug, info, warn, error)")
	fs.String("log-format", "json", "Log format (json or console)")

	_ = viper.BindPFlags(fs)
}

// InitViper configures env-based overrides (AUTOCOMPLETE_*).
func InitViper() {
	viper.SetEnvPrefix(envPrefix)
	viper.SetEnvKeyReplacer(strings.NewReplacer("-", "_"))
	viper.AutomaticEnv()
}

// Load reads the effective configuration from viper.
func Load() Config {
	return Config{
		ListenAddress:            viper.GetString("listen-address"),
		PublicBaseURL:            strings.TrimRight(viper.GetString("public-base-url"), "/"),
		OpenSearchShortName:      viper.GetString("opensearch-short-name"),
		OpenSearchDescription:    viper.GetString("opensearch-description"),
		KubeConfig:               viper.GetString("kubeconfig"),
		Namespace:                viper.GetString("namespace"),
		DomainFilter:             viper.GetStringSlice("domain-filter"),
		ExcludeDomains:           viper.GetStringSlice("exclude-domains"),
		AnnotationFilter:         viper.GetString("annotation-filter"),
		LabelSelector:            viper.GetString("label-selector"),
		IgnoreHostnameAnnotation: viper.GetBool("ignore-hostname-annotation"),
		PublishInternal:          viper.GetBool("publish-internal"),
		SuggestLimit:             viper.GetInt("suggest-limit"),
		LogLevel:                 viper.GetString("log-level"),
		LogFormat:                viper.GetString("log-format"),
	}
}
