package cmd

import (
	"context"
	"fmt"
	"sort"

	"github.com/spf13/cobra"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/duration"

	"github.com/1985epma/k8scli/internal/output"
)

type eventsOptions struct {
	allNamespaces bool
}

func newEventsCmd(app *App) *cobra.Command {
	var options eventsOptions

	cmd := &cobra.Command{
		Use:     "events",
		Short:   "List recent events in the namespace",
		Example: "  k8scli events\n  k8scli events -A\n  k8scli events -n kube-system -o json",
		Args:    cobra.NoArgs,
		Annotations: map[string]string{
			requiresClusterAnnotation: "true",
		},
		RunE: func(cmd *cobra.Command, _ []string) error {
			return app.runEvents(cmd, options)
		},
	}

	app.addOutputFlag(cmd)
	cmd.Flags().BoolVarP(&options.allNamespaces, "all-namespaces", "A", false, "list events across all namespaces")
	return cmd
}

func (a *App) runEvents(cmd *cobra.Command, options eventsOptions) error {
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

	events, err := a.listEvents(ctx, namespace)
	if err != nil {
		return err
	}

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
		if options.allNamespaces {
			a.info("No events found.\n")
		} else {
			a.info("No events found in namespace %q.\n", a.Namespace)
		}
		return nil
	}

	header := "LAST SEEN\tTYPE\tREASON\tOBJECT\tMESSAGE"
	if options.allNamespaces {
		header = "NAMESPACE\t" + header
	}
	rows := make([]string, 0, len(events))
	for i := range events {
		event := &events[i]
		object := fmt.Sprintf("%s/%s", event.InvolvedObject.Kind, event.InvolvedObject.Name)
		row := fmt.Sprintf("%s\t%s\t%s\t%s\t%s",
			duration.HumanDuration(timeSince(eventTime(event))),
			event.Type,
			event.Reason,
			object,
			event.Message,
		)
		if options.allNamespaces {
			row = event.Namespace + "\t" + row
		}
		rows = append(rows, row)
	}
	return a.renderTable(header, rows)
}

// listEvents pages through the API so busy namespaces do not time out.
func (a *App) listEvents(ctx context.Context, namespace string) ([]corev1.Event, error) {
	var events []corev1.Event
	options := metav1.ListOptions{Limit: defaultPageSize}

	for {
		list, err := a.Client.CoreV1().Events(namespace).List(ctx, options)
		if err != nil {
			return nil, fmt.Errorf("failed to list events: %w", err)
		}
		events = append(events, list.Items...)
		if list.Continue == "" {
			return events, nil
		}
		options.Continue = list.Continue
	}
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
