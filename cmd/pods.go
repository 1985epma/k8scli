package cmd

import (
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/spf13/cobra"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/duration"
	"k8s.io/apimachinery/pkg/watch"

	"github.com/1985epma/k8scli/internal/output"
	"github.com/1985epma/k8scli/internal/podstatus"
)

// watchRetryBackoff spaces out watch reconnects so a server that keeps closing
// the stream does not turn into a busy loop. Test seam: a package var reassigned
// only in tests (see CONTRIBUTING.md) to shorten the wait; production never
// changes it.
var watchRetryBackoff = 500 * time.Millisecond

type podsOptions struct {
	selector string
	sortBy   string
	watch    bool
}

func (o *podsOptions) addFlags(cmd *cobra.Command) {
	cmd.Flags().StringVarP(&o.selector, "selector", "l", "", "label selector to filter on (e.g. app=web,tier=frontend)")
	cmd.Flags().StringVar(&o.sortBy, "sort-by", "", "sort rows by: name, age (oldest first) or restarts (most first)")
	cmd.Flags().BoolVarP(&o.watch, "watch", "w", false, "watch for changes instead of listing once")
	_ = cmd.RegisterFlagCompletionFunc("sort-by", staticValues("name", "age", "restarts"))
}

func newPodsCmd(app *App) *cobra.Command {
	var options podsOptions

	cmd := &cobra.Command{
		Use:     "pods",
		Short:   "List pods in namespace",
		Example: "  k8scli pods\n  k8scli pods -l app=web -o wide\n  k8scli pods -w",
		Args:    cobra.NoArgs,
		Annotations: map[string]string{
			requiresClusterAnnotation: "true",
		},
		RunE: func(cmd *cobra.Command, _ []string) error {
			return app.runPods(cmd, app.Namespace, false, options)
		},
	}

	app.addOutputFlag(cmd)
	options.addFlags(cmd)
	return cmd
}

func newPodsAllCmd(app *App) *cobra.Command {
	var options podsOptions

	cmd := &cobra.Command{
		Use:     "pods-all",
		Short:   "List pods across all namespaces",
		Example: "  k8scli pods-all\n  k8scli pods-all -l app=web -o json",
		Args:    cobra.NoArgs,
		Annotations: map[string]string{
			requiresClusterAnnotation: "true",
		},
		RunE: func(cmd *cobra.Command, _ []string) error {
			return app.runPods(cmd, metav1.NamespaceAll, true, options)
		},
	}

	app.addOutputFlag(cmd)
	options.addFlags(cmd)
	return cmd
}

func (a *App) runPods(cmd *cobra.Command, namespace string, showNamespace bool, options podsOptions) error {
	format, err := a.outputFormat()
	if err != nil {
		return err
	}

	if options.watch {
		if format.Structured() || format == output.Name {
			return usageError{fmt.Errorf("--watch cannot be combined with -o %s", format)}
		}
		return a.watchPods(cmd, namespace, showNamespace, options)
	}

	ctx, cancel := a.requestContext(cmd)
	defer cancel()

	pods, err := a.listPods(ctx, namespace, options.selector)
	if err != nil {
		return err
	}

	if err := sortPods(pods, options.sortBy); err != nil {
		return err
	}

	if format.Structured() {
		return output.WriteStructured(a.Out, format, &corev1.PodList{
			TypeMeta: metav1.TypeMeta{Kind: "PodList", APIVersion: "v1"},
			Items:    pods,
		})
	}

	if format == output.Name {
		for i := range pods {
			fmt.Fprintf(a.Out, "pod/%s\n", pods[i].Name)
		}
		return nil
	}

	if len(pods) == 0 {
		if showNamespace {
			a.info("No pods found.\n")
		} else {
			a.info("No pods found in namespace %q.\n", namespace)
		}
		return nil
	}

	wide := format == output.Wide
	rows := make([]string, 0, len(pods))
	for i := range pods {
		rows = append(rows, a.podRow(&pods[i], showNamespace, wide))
	}
	return a.renderTable(podHeader(showNamespace, wide), rows)
}

func podHeader(showNamespace, wide bool) string {
	header := "NAME\tREADY\tSTATUS\tRESTARTS\tAGE"
	if showNamespace {
		header = "NAMESPACE\t" + header
	}
	if wide {
		header += "\tIP\tNODE"
	}
	return header
}

func (a *App) podRow(pod *corev1.Pod, showNamespace, wide bool) string {
	row := fmt.Sprintf("%s\t%s\t%s\t%d\t%s",
		pod.Name,
		podstatus.Ready(pod),
		a.colorStatus(podstatus.Status(pod)),
		podstatus.Restarts(pod),
		duration.HumanDuration(timeSince(pod.CreationTimestamp)),
	)
	if showNamespace {
		row = pod.Namespace + "\t" + row
	}
	if wide {
		row += fmt.Sprintf("\t%s\t%s", valueOrDash(pod.Status.PodIP), valueOrDash(pod.Spec.NodeName))
	}
	return row
}

// sortPods orders the slice in place by the chosen key. An empty key keeps the
// order the API returned.
func sortPods(pods []corev1.Pod, sortBy string) error {
	switch sortBy {
	case "":
		return nil
	case "name":
		sort.Slice(pods, func(i, j int) bool { return pods[i].Name < pods[j].Name })
	case "age":
		sort.Slice(pods, func(i, j int) bool {
			return pods[i].CreationTimestamp.Before(&pods[j].CreationTimestamp)
		})
	case "restarts":
		sort.Slice(pods, func(i, j int) bool {
			return podstatus.Restarts(&pods[i]) > podstatus.Restarts(&pods[j])
		})
	default:
		return usageError{fmt.Errorf("invalid --sort-by %q (use: name, age or restarts)", sortBy)}
	}
	return nil
}

// listPods pages through the API so very large namespaces do not time out.
func (a *App) listPods(ctx context.Context, namespace, selector string) ([]corev1.Pod, error) {
	var pods []corev1.Pod
	options := metav1.ListOptions{Limit: defaultPageSize, LabelSelector: selector}

	for {
		list, err := a.Client.CoreV1().Pods(namespace).List(ctx, options)
		if err != nil {
			return nil, fmt.Errorf("failed to list pods: %w", err)
		}
		pods = append(pods, list.Items...)
		if list.Continue == "" {
			return pods, nil
		}
		options.Continue = list.Continue
	}
}

// watchPods streams pod changes until the context is cancelled (Ctrl-C), one
// line per event, so it is safe to pipe to grep/awk. The API server ends a
// watch after its own timeout, so the stream is re-established from the last
// seen resourceVersion to keep long-running watches alive.
func (a *App) watchPods(cmd *cobra.Command, namespace string, showNamespace bool, options podsOptions) error {
	ctx := cmd.Context()
	if ctx == nil {
		ctx = context.Background()
	}

	// A live stream prints one tab-separated line per event as it arrives;
	// columns are not aligned across lines because rows come in over time.
	a.info("Watching pods (Ctrl-C to stop)...\n")
	fmt.Fprintln(a.Out, "EVENT\t"+podHeader(showNamespace, false))

	var resourceVersion string
	for {
		watcher, err := a.Client.CoreV1().Pods(namespace).Watch(ctx, metav1.ListOptions{
			LabelSelector:   options.selector,
			ResourceVersion: resourceVersion,
		})
		if err != nil {
			return fmt.Errorf("failed to watch pods: %w", err)
		}

		resourceVersion = a.streamPodEvents(ctx, watcher.ResultChan(), showNamespace, resourceVersion)
		watcher.Stop()

		if ctx.Err() != nil {
			return nil
		}

		// The server closed the stream; wait a moment, then reconnect so a
		// flapping server does not spin this loop.
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(watchRetryBackoff):
		}
	}
}

// streamPodEvents prints pod events until the stream closes or the context is
// cancelled, returning the resourceVersion to resume from. A watch error (such
// as an expired resourceVersion) resets it so the next watch starts fresh.
func (a *App) streamPodEvents(ctx context.Context, events <-chan watch.Event, showNamespace bool, resourceVersion string) string {
	for {
		select {
		case <-ctx.Done():
			return resourceVersion
		case event, ok := <-events:
			if !ok {
				return resourceVersion
			}
			if event.Type == watch.Error {
				return ""
			}
			pod, isPod := event.Object.(*corev1.Pod)
			if !isPod {
				continue
			}
			resourceVersion = pod.ResourceVersion
			fmt.Fprintln(a.Out, string(event.Type)+"\t"+a.podRow(pod, showNamespace, false))
		}
	}
}

func valueOrDash(value string) string {
	if value == "" {
		return "<none>"
	}
	return value
}
