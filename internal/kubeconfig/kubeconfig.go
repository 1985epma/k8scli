// Package kubeconfig wraps client-go's kubeconfig handling so that every
// command resolves the file, the current context and the namespace the same way.
package kubeconfig

import (
	"fmt"
	"sort"

	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
	clientcmdapi "k8s.io/client-go/tools/clientcmd/api"
)

// DefaultNamespace is used when neither the flag nor the kubeconfig context set one.
const DefaultNamespace = "default"

// Loader resolves kubeconfig files following the kubectl rules: an explicit
// path wins, otherwise $KUBECONFIG (which may list several files) and finally
// ~/.kube/config.
type Loader struct {
	explicitPath    string
	overrideContext string
}

// New returns a Loader. An empty path means "use the default loading rules".
func New(explicitPath string) Loader {
	return Loader{explicitPath: explicitPath}
}

// WithContext returns a copy of the Loader that resolves the config, namespace
// and REST config against the named context instead of the file's current one.
// An empty name leaves the current context in place.
func (l Loader) WithContext(name string) Loader {
	l.overrideContext = name
	return l
}

func (l Loader) overrides() *clientcmd.ConfigOverrides {
	overrides := &clientcmd.ConfigOverrides{}
	if l.overrideContext != "" {
		overrides.CurrentContext = l.overrideContext
	}
	return overrides
}

func (l Loader) rules() *clientcmd.ClientConfigLoadingRules {
	rules := clientcmd.NewDefaultClientConfigLoadingRules()
	if l.explicitPath != "" {
		rules.ExplicitPath = l.explicitPath
	}
	return rules
}

func (l Loader) clientConfig() clientcmd.ClientConfig {
	return clientcmd.NewNonInteractiveDeferredLoadingClientConfig(l.rules(), l.overrides())
}

// Load reads the merged kubeconfig.
func (l Loader) Load() (*clientcmdapi.Config, error) {
	config, err := l.rules().Load()
	if err != nil {
		return nil, fmt.Errorf("failed to load kubeconfig: %w", err)
	}
	return config, nil
}

// RESTConfig builds a client configuration for the current context.
func (l Loader) RESTConfig() (*rest.Config, error) {
	config, err := l.clientConfig().ClientConfig()
	if err != nil {
		return nil, fmt.Errorf("failed to build config: %w", err)
	}
	return config, nil
}

// CurrentContext returns the name of the context in effect: the override when
// one is set, otherwise the file's current context, or "" when unknown.
func (l Loader) CurrentContext() string {
	if l.overrideContext != "" {
		return l.overrideContext
	}
	config, err := l.Load()
	if err != nil {
		return ""
	}
	return config.CurrentContext
}

// HasContext reports whether the named context exists in the merged config.
func (l Loader) HasContext(name string) (bool, error) {
	config, err := l.Load()
	if err != nil {
		return false, err
	}
	_, ok := config.Contexts[name]
	return ok, nil
}

// Namespace returns the namespace configured for the current context,
// falling back to DefaultNamespace.
func (l Loader) Namespace() string {
	namespace, _, err := l.clientConfig().Namespace()
	if err != nil || namespace == "" {
		return DefaultNamespace
	}
	return namespace
}

// ContextInfo describes one kubeconfig context.
type ContextInfo struct {
	Name      string `json:"name"`
	Current   bool   `json:"current"`
	Cluster   string `json:"cluster"`
	User      string `json:"user"`
	Namespace string `json:"namespace,omitempty"`
}

// Contexts lists the contexts sorted by name so the output is stable.
func (l Loader) Contexts() ([]ContextInfo, error) {
	config, err := l.Load()
	if err != nil {
		return nil, err
	}

	names := make([]string, 0, len(config.Contexts))
	for name := range config.Contexts {
		names = append(names, name)
	}
	sort.Strings(names)

	contexts := make([]ContextInfo, 0, len(names))
	for _, name := range names {
		ctx := config.Contexts[name]
		contexts = append(contexts, ContextInfo{
			Name:      name,
			Current:   name == config.CurrentContext,
			Cluster:   ctx.Cluster,
			User:      ctx.AuthInfo,
			Namespace: ctx.Namespace,
		})
	}
	return contexts, nil
}

// UseContext switches the current context. The write goes through
// clientcmd.ModifyConfig, which locks the file and only touches what changed.
func (l Loader) UseContext(name string) error {
	rules := l.rules()
	config, err := rules.Load()
	if err != nil {
		return fmt.Errorf("failed to load kubeconfig: %w", err)
	}

	if _, ok := config.Contexts[name]; !ok {
		return fmt.Errorf("context %q not found", name)
	}

	config.CurrentContext = name
	if err := clientcmd.ModifyConfig(rules, *config, true); err != nil {
		return fmt.Errorf("failed to save kubeconfig: %w", err)
	}
	return nil
}
