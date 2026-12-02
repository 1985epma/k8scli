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

type topOptions struct {
	allNamespaces bool
}

func (o *topOptions) addFlags(cmd *cobra.Command) {
	cmd.Flags().BoolVarP(&o.allNamespaces, "all-namespaces", "A", false, "show pods across all namespaces")
}

func newTopCmd(app *App) *cobra.Command {
	var options topOptions

	cmd := &cobra.Command{
		Use:     "top",
		Short:   "Show pod or node CPU/memory usage (Metrics API)",
		Example: "  k8scli top\n  k8scli top nodes\n  k8scli top -A -o json",
		Args:    cobra.NoArgs,
		Annotations: map[string]string{
			requiresClusterAnnotation: "true",
		},
		// Bare `top` shows pods, like `kubectl top` defaults to pods.
		RunE: func(cmd *cobra.Command, _ []string) error {
			return app.runTop(cmd, options)
		},
	}

	app.addOutputFlag(cmd)
	options.addFlags(cmd)
	cmd.AddCommand(newTopPodsCmd(app), newTopNodesCmd(app))
	return cmd
}

func newTopPodsCmd(app *App) *cobra.Command {
	var options topOptions

	cmd := &cobra.Command{
		Use:     "pods",
		Short:   "Show pod CPU/memory usage",
		Example: "  k8scli top pods\n  k8scli top pods -A\n  k8scli top pods -n kube-system",
		Args:    cobra.NoArgs,
		Annotations: map[string]string{
			requiresClusterAnnotation: "true",
		},
		RunE: func(cmd *cobra.Command, _ []string) error {
			return app.runTop(cmd, options)
		},
	}
	app.addOutputFlag(cmd)
	options.addFlags(cmd)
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

// usageRow is one rendered line of `top`, shared by the pod and node views.
type usageRow struct {
	namespace string
	name      string
	cpuMilli  int64
	memBytes  int64
}

func (a *App) runTop(cmd *cobra.Command, options topOptions) error {
	format, err := a.outputFormat()
	if err != nil {
		return err
	}
	if err := rejectName(cmd, format); err != nil {
		return err
	}

	ctx, cancel := a.requestContext(cmd)
	defer cancel()

	namespace := a.Namespace
	if options.allNamespaces {
		namespace = metav1.NamespaceAll
	}

	// The metrics.k8s.io API is served by an aggregated API server that does not
	// support chunked list pagination, so this is a plain List.
	list, err := a.MetricsClient.MetricsV1beta1().PodMetricses(namespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		return fmt.Errorf("failed to get pod metrics (is metrics-server installed?): %w", err)
	}

	if format.Structured() {
		return output.WriteStructured(a.Out, format, list)
	}

	if len(list.Items) == 0 {
		if options.allNamespaces {
			a.info("No pod metrics found.\n")
		} else {
			a.info("No pod metrics found in namespace %q.\n", a.Namespace)
		}
		return nil
	}

	rows := make([]usageRow, 0, len(list.Items))
	for i := range list.Items {
		pm := &list.Items[i]
		cpuMilli, memBytes := sumUsage(pm)
		rows = append(rows, usageRow{namespace: pm.Namespace, name: pm.Name, cpuMilli: cpuMilli, memBytes: memBytes})
	}
	return a.renderUsage(options.allNamespaces, rows)
}

func (a *App) runTopNodes(cmd *cobra.Command) error {
	format, err := a.outputFormat()
	if err != nil {
		return err
	}
	if err := rejectName(cmd, format); err != nil {
		return err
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

	rows := make([]usageRow, 0, len(list.Items))
	for i := range list.Items {
		node := &list.Items[i]
		rows = append(rows, usageRow{
			name:     node.Name,
			cpuMilli: node.Usage.Cpu().MilliValue(),
			memBytes: node.Usage.Memory().Value(),
		})
	}
	return a.renderUsage(false, rows)
}

// renderUsage sorts the rows (by namespace then name) and prints the shared
// CPU/memory table used by both `top pods` and `top nodes`.
func (a *App) renderUsage(showNamespace bool, rows []usageRow) error {
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].namespace != rows[j].namespace {
			return rows[i].namespace < rows[j].namespace
		}
		return rows[i].name < rows[j].name
	})

	header := "NAME\tCPU(cores)\tMEMORY(bytes)"
	if showNamespace {
		header = "NAMESPACE\t" + header
	}

	lines := make([]string, 0, len(rows))
	for _, row := range rows {
		line := fmt.Sprintf("%s\t%s\t%s", row.name, formatCPU(row.cpuMilli), formatMemory(row.memBytes))
		if showNamespace {
			line = row.namespace + "\t" + line
		}
		lines = append(lines, line)
	}
	return a.renderTable(header, lines)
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

// formatMemory renders memory like kubectl top: mebibytes rounded to the
// nearest whole unit, so sub-Mi usage shows "1Mi" rather than "0Mi".
func formatMemory(bytes int64) string {
	const mib = 1024 * 1024
	return fmt.Sprintf("%dMi", (bytes+mib/2)/mib)
}
