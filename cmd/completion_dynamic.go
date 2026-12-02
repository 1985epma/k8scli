package cmd

import (
	"context"
	"strings"
	"time"

	"github.com/spf13/cobra"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/1985epma/k8scli/internal/kubeconfig"
)

// completionTimeout bounds the cluster lookups shell completion makes, so a
// slow or unreachable cluster never hangs the user's terminal.
const completionTimeout = 5 * time.Second

// completeContexts completes kubeconfig context names (for --context and `use`).
func (a *App) completeContexts(_ *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
	if len(args) > 0 {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	contexts, err := kubeconfig.New(a.Kubeconfig).Contexts()
	if err != nil {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	names := make([]string, 0, len(contexts))
	for _, ctx := range contexts {
		if strings.HasPrefix(ctx.Name, toComplete) {
			names = append(names, ctx.Name)
		}
	}
	return names, cobra.ShellCompDirectiveNoFileComp
}

// completeDeployments completes deployment names in the target namespace.
func (a *App) completeDeployments(_ *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
	if len(args) > 0 {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	return a.completeNames(toComplete, func(ctx context.Context) ([]string, error) {
		list, err := a.Client.AppsV1().Deployments(a.Namespace).List(ctx, metav1.ListOptions{})
		if err != nil {
			return nil, err
		}
		names := make([]string, 0, len(list.Items))
		for i := range list.Items {
			names = append(names, list.Items[i].Name)
		}
		return names, nil
	})
}

// completePods completes pod names in the target namespace (for `logs`).
func (a *App) completePods(_ *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
	if len(args) > 0 {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	return a.completeNames(toComplete, func(ctx context.Context) ([]string, error) {
		list, err := a.Client.CoreV1().Pods(a.Namespace).List(ctx, metav1.ListOptions{})
		if err != nil {
			return nil, err
		}
		names := make([]string, 0, len(list.Items))
		for i := range list.Items {
			names = append(names, list.Items[i].Name)
		}
		return names, nil
	})
}

// completeNamespaces completes namespace names for the -n/--namespace flag.
func (a *App) completeNamespaces(_ *cobra.Command, _ []string, toComplete string) ([]string, cobra.ShellCompDirective) {
	return a.completeNames(toComplete, func(ctx context.Context) ([]string, error) {
		namespaces, err := a.listNamespaces(ctx)
		if err != nil {
			return nil, err
		}
		names := make([]string, 0, len(namespaces))
		for i := range namespaces {
			names = append(names, namespaces[i].Name)
		}
		return names, nil
	})
}

// staticValues returns a flag-completion function offering a fixed set of
// values, filtered by what the user has typed so far.
func staticValues(values ...string) func(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
	return func(_ *cobra.Command, _ []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		matches := make([]string, 0, len(values))
		for _, value := range values {
			if strings.HasPrefix(value, toComplete) {
				matches = append(matches, value)
			}
		}
		return matches, cobra.ShellCompDirectiveNoFileComp
	}
}
