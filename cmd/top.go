package cmd

import (
	"fmt"
	"sort"

	"github.com/spf13/cobra"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	metricsv1beta1 "k8s.io/metrics/pkg/apis/metrics/v1beta1"

	"github.com/1985epma/k8scli/internal/output"
)

func newTopCmd(app *App) *cobra.Command {
	cmd := &cobra.Command{
		Use:     "top",
		Short:   "Show pod or node CPU/memory usage (Metrics API)",
		Example: "  k8scli top\n  k8scli top nodes\n  k8scli top -n kube-system -o json",
		Args:    cobra.NoArgs,
		Annotations: map[string]string{
			requiresClusterAnnotation: "true",
		},
		// Bare `top` shows pods, like `kubectl top` defaults to pods.
		RunE: func(cmd *cobra.Command, _ []string) error {
			return app.runTop(cmd)
		},
	}

	app.addOutputFlag(cmd)
	cmd.AddCommand(newTopPodsCmd(app), newTopNodesCmd(app))
	return cmd
}

func newTopPodsCmd(app *App) *cobra.Command {
	cmd := &cobra.Command{
		Use:     "pods",
		Short:   "Show pod CPU/memory usage",
		Example: "  k8scli top pods\n  k8scli top pods -n kube-system",
		Args:    cobra.NoArgs,
		Annotations: map[string]string{
			requiresClusterAnnotation: "true",
		},
		RunE: func(cmd *cobra.Command, _ []string) error {
			return app.runTop(cmd)
		},
	}
	app.addOutputFlag(cmd)
	return cmd
}

func newTopNodesCmd(app *App) *cobra.Command {
	cmd := &cobra.Command{
		Use:     "nodes",
		Short:   "Show node CPU/memory usage",
		Example: "  k8scli top nodes\n  k8scli top nodes -o json",
		Args:    cobra.NoArgs,
		Annotations: map[string]string{
			requiresClusterAnnotation: "true",
		},
		RunE: func(cmd *cobra.Command, _ []string) error {
			return app.runTopNodes(cmd)
		},
	}
	app.addOutputFlag(cmd)
	return cmd
}

func (a *App) runTop(cmd *cobra.Command) error {
	format, err := a.outputFormat()
	if err != nil {
		return err
	}
	if format == output.Name {
		return usageError{fmt.Errorf("output format %q is not supported by top", format)}
	}

	ctx, cancel := a.requestContext(cmd)
	defer cancel()

	list, err := a.MetricsClient.MetricsV1beta1().PodMetricses(a.Namespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		return fmt.Errorf("failed to get pod metrics (is metrics-server installed?): %w", err)
	}

	if format.Structured() {
		return output.WriteStructured(a.Out, format, list)
	}

	if len(list.Items) == 0 {
		a.info("No pod metrics found in namespace %q.\n", a.Namespace)
		return nil
	}

	sort.Slice(list.Items, func(i, j int) bool {
		return list.Items[i].Name < list.Items[j].Name
	})

	table := output.NewTable(a.Out)
	fmt.Fprintln(table, "NAME\tCPU(cores)\tMEMORY(bytes)")
	for i := range list.Items {
		pm := &list.Items[i]
		cpuMilli, memBytes := sumUsage(pm)
		fmt.Fprintf(table, "%s\t%s\t%s\n", pm.Name, formatCPU(cpuMilli), formatMemory(memBytes))
	}
	return table.Flush()
}

func (a *App) runTopNodes(cmd *cobra.Command) error {
	format, err := a.outputFormat()
	if err != nil {
		return err
	}
	if format == output.Name {
		return usageError{fmt.Errorf("output format %q is not supported by top", format)}
	}

	ctx, cancel := a.requestContext(cmd)
	defer cancel()

	list, err := a.MetricsClient.MetricsV1beta1().NodeMetricses().List(ctx, metav1.ListOptions{})
	if err != nil {
		return fmt.Errorf("failed to get node metrics (is metrics-server installed?): %w", err)
	}

	if format.Structured() {
		return output.WriteStructured(a.Out, format, list)
	}

	if len(list.Items) == 0 {
		a.info("No node metrics found.\n")
		return nil
	}

	sort.Slice(list.Items, func(i, j int) bool {
		return list.Items[i].Name < list.Items[j].Name
	})

	table := output.NewTable(a.Out)
	fmt.Fprintln(table, "NAME\tCPU(cores)\tMEMORY(bytes)")
	for i := range list.Items {
		node := &list.Items[i]
		cpuMilli := node.Usage.Cpu().MilliValue()
		memBytes := node.Usage.Memory().Value()
		fmt.Fprintf(table, "%s\t%s\t%s\n", node.Name, formatCPU(cpuMilli), formatMemory(memBytes))
	}
	return table.Flush()
}

// sumUsage adds up the CPU and memory reported for every container in the pod,
// matching how `kubectl top pod` aggregates a pod's usage.
func sumUsage(pm *metricsv1beta1.PodMetrics) (cpuMilli, memBytes int64) {
	for i := range pm.Containers {
		usage := pm.Containers[i].Usage
		if cpu, ok := usage[corev1.ResourceCPU]; ok {
			cpuMilli += cpu.MilliValue()
		}
		if mem, ok := usage[corev1.ResourceMemory]; ok {
			memBytes += mem.Value()
		}
	}
	return cpuMilli, memBytes
}

// formatCPU renders CPU like kubectl: whole millicores, e.g. "250m".
func formatCPU(milli int64) string {
	return fmt.Sprintf("%dm", milli)
}

// formatMemory renders memory like kubectl top: whole mebibytes, e.g. "128Mi".
func formatMemory(bytes int64) string {
	return fmt.Sprintf("%dMi", bytes/(1024*1024))
}
