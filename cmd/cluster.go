package cmd

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/1985epma/k8scli/internal/output"
)

type nodeInfo struct {
	Name  string `json:"name"`
	Ready string `json:"ready"`
}

type clusterInfo struct {
	Context    string     `json:"context,omitempty"`
	Version    string     `json:"version"`
	Platform   string     `json:"platform"`
	Nodes      []nodeInfo `json:"nodes"`
	Namespaces []string   `json:"namespaces"`
}

func newClusterCmd(app *App) *cobra.Command {
	cmd := &cobra.Command{
		Use:     "cluster",
		Short:   "Show cluster info",
		Example: "  k8scli cluster\n  k8scli cluster -o yaml",
		Args:    cobra.NoArgs,
		Annotations: map[string]string{
			requiresClusterAnnotation: "true",
		},
		RunE: func(cmd *cobra.Command, _ []string) error {
			return app.runCluster(cmd)
		},
	}

	app.addOutputFlag(cmd)
	return cmd
}

func (a *App) runCluster(cmd *cobra.Command) error {
	format, err := a.outputFormat()
	if err != nil {
		return err
	}
	if err := rejectName(cmd, format); err != nil {
		return err
	}

	ctx, cancel := a.requestContext(cmd)
	defer cancel()

	serverVersion, err := a.Client.Discovery().ServerVersion()
	if err != nil {
		return fmt.Errorf("failed to get cluster info: %w", err)
	}

	nodes, err := a.listNodes(ctx)
	if err != nil {
		return err
	}

	namespaces, err := a.listNamespaces(ctx)
	if err != nil {
		return err
	}

	info := clusterInfo{
		Context:    a.ContextName,
		Version:    serverVersion.GitVersion,
		Platform:   serverVersion.Platform,
		Nodes:      make([]nodeInfo, 0, len(nodes)),
		Namespaces: make([]string, 0, len(namespaces)),
	}
	for _, node := range nodes {
		info.Nodes = append(info.Nodes, nodeInfo{Name: node.Name, Ready: nodeReady(node)})
	}
	for _, namespace := range namespaces {
		info.Namespaces = append(info.Namespaces, namespace.Name)
	}

	if format.Structured() {
		return output.WriteStructured(a.Out, format, info)
	}

	out := a.Out
	fmt.Fprintf(out, "Cluster Info:\n")
	if info.Context != "" {
		fmt.Fprintf(out, "  Context:    %s\n", info.Context)
	}
	fmt.Fprintf(out, "  Version:    %s\n", info.Version)
	fmt.Fprintf(out, "  Platform:   %s\n", info.Platform)
	fmt.Fprintf(out, "  Nodes:      %d\n", len(info.Nodes))
	fmt.Fprintf(out, "  Namespaces: %d\n", len(info.Namespaces))

	fmt.Fprintf(out, "\nNodes:\n")
	for _, node := range info.Nodes {
		fmt.Fprintf(out, "  - %s: %s\n", node.Name, node.Ready)
	}

	fmt.Fprintf(out, "\nNamespaces:\n")
	for _, namespace := range info.Namespaces {
		fmt.Fprintf(out, "  - %s\n", namespace)
	}
	return nil
}

// listNodes pages through the node list so large clusters do not time out.
func (a *App) listNodes(ctx context.Context) ([]corev1.Node, error) {
	var nodes []corev1.Node
	options := metav1.ListOptions{Limit: defaultPageSize}
	for {
		list, err := a.Client.CoreV1().Nodes().List(ctx, options)
		if err != nil {
			return nil, fmt.Errorf("failed to list nodes: %w", err)
		}
		nodes = append(nodes, list.Items...)
		if list.Continue == "" {
			return nodes, nil
		}
		options.Continue = list.Continue
	}
}

// listNamespaces pages through the namespace list for the same reason.
func (a *App) listNamespaces(ctx context.Context) ([]corev1.Namespace, error) {
	var namespaces []corev1.Namespace
	options := metav1.ListOptions{Limit: defaultPageSize}
	for {
		list, err := a.Client.CoreV1().Namespaces().List(ctx, options)
		if err != nil {
			return nil, fmt.Errorf("failed to list namespaces: %w", err)
		}
		namespaces = append(namespaces, list.Items...)
		if list.Continue == "" {
			return namespaces, nil
		}
		options.Continue = list.Continue
	}
}

func nodeReady(node corev1.Node) string {
	for _, condition := range node.Status.Conditions {
		if condition.Type == corev1.NodeReady {
			return string(condition.Status)
		}
	}
	return string(corev1.ConditionUnknown)
}
