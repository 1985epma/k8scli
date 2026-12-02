package cmd

import (
	"fmt"
	"sort"

	"github.com/spf13/cobra"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/duration"

	"github.com/1985epma/k8scli/internal/output"
)

func newEventsCmd(app *App) *cobra.Command {
	cmd := &cobra.Command{
		Use:     "events",
		Short:   "List recent events in the namespace",
		Example: "  k8scli events\n  k8scli events -n kube-system -o json",
		Args:    cobra.NoArgs,
		Annotations: map[string]string{
			requiresClusterAnnotation: "true",
		},
		RunE: func(cmd *cobra.Command, _ []string) error {
			return app.runEvents(cmd)
		},
	}

	app.addOutputFlag(cmd)
	return cmd
}

func (a *App) runEvents(cmd *cobra.Command) error {
	format, err := a.outputFormat()
	if err != nil {
		return err
	}
	if format == output.Name {
		return usageError{fmt.Errorf("output format %q is not supported by events", format)}
	}

	ctx, cancel := a.requestContext(cmd)
	defer cancel()

	list, err := a.Client.CoreV1().Events(a.Namespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		return fmt.Errorf("failed to list events: %w", err)
	}

	events := list.Items
	sort.Slice(events, func(i, j int) bool {
		ti, tj := eventTime(&events[i]), eventTime(&events[j])
		return ti.Before(&tj)
	})

	if format.Structured() {
		return output.WriteStructured(a.Out, format, &corev1.EventList{
			TypeMeta: metav1.TypeMeta{Kind: "EventList", APIVersion: "v1"},
			Items:    events,
		})
	}

	if len(events) == 0 {
		a.info("No events found in namespace %q.\n", a.Namespace)
		return nil
	}

	table := output.NewTable(a.Out)
	fmt.Fprintln(table, "LAST SEEN\tTYPE\tREASON\tOBJECT\tMESSAGE")
	for i := range events {
		event := &events[i]
		object := fmt.Sprintf("%s/%s", event.InvolvedObject.Kind, event.InvolvedObject.Name)
		fmt.Fprintf(table, "%s\t%s\t%s\t%s\t%s\n",
			duration.HumanDuration(timeSince(eventTime(event))),
			event.Type,
			event.Reason,
			object,
			event.Message,
		)
	}
	return table.Flush()
}

// eventTime returns the most recent time known for an event, preferring the
// legacy LastTimestamp, then the newer EventTime, then the creation time.
func eventTime(event *corev1.Event) metav1.Time {
	if !event.LastTimestamp.IsZero() {
		return event.LastTimestamp
	}
	if !event.EventTime.IsZero() {
		return metav1.Time{Time: event.EventTime.Time}
	}
	return event.CreationTimestamp
}
