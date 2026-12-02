package cmd

import (
	"bufio"
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
)

// restartedAtAnnotation matches kubectl's `rollout restart`, so a restart done
// here looks the same as one done with kubectl.
const restartedAtAnnotation = "kubectl.kubernetes.io/restartedAt"

// restartOptions extends the scale flags with the bulk-selection flags.
type restartOptions struct {
	scaleOptions
	selector      string
	all           bool
	allNamespaces bool
}

func (o *restartOptions) addFlags(cmd *cobra.Command) {
	o.scaleOptions.addFlags(cmd)
	cmd.Flags().StringVarP(&o.selector, "selector", "l", "", "restart deployments matching a label selector (e.g. app=web)")
	cmd.Flags().BoolVar(&o.all, "all", false, "restart all deployments in the namespace")
	cmd.Flags().BoolVarP(&o.allNamespaces, "all-namespaces", "A", false, "with --all/-l, restart across all namespaces (cluster-wide)")
}

func newRestartCmd(app *App) *cobra.Command {
	var options restartOptions

	cmd := &cobra.Command{
		Use:   "restart [<deployment> | pod <name> | deployment <name>]",
		Short: "Restart a deployment, a pod, or many at once",
		Long: "restart rolls out a restart of one or more deployments, or deletes a pod " +
			"so its controller recreates it. With no target it opens an interactive " +
			"picker. Bulk restarts (-l/--all) and cluster-wide restarts (-A) ask for " +
			"confirmation and support --dry-run.",
		Example: "  k8scli restart myapp\n" +
			"  k8scli restart pod myapp-abc123\n" +
			"  k8scli restart -l app=web\n" +
			"  k8scli restart --all\n" +
			"  k8scli restart --all -A --dry-run\n" +
			"  k8scli restart            # pick interactively",
		Args:              cobra.MaximumNArgs(2),
		ValidArgsFunction: app.completeRestartArgs,
		Annotations: map[string]string{
			requiresClusterAnnotation: "true",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if (options.all || options.selector != "") && len(args) > 0 {
				return usageError{fmt.Errorf("--all/-l cannot be combined with a named target")}
			}
			switch len(args) {
			case 2:
				return app.runRestartKind(cmd, args[0], args[1], options.scaleOptions)
			case 1:
				return app.restartDeployment(cmd, args[0], options.scaleOptions)
			default:
				return app.runRestartBulkOrInteractive(cmd, options)
			}
		},
	}

	options.addFlags(cmd)
	return cmd
}

// runRestartKind handles the explicit `restart <kind> <name>` form.
func (a *App) runRestartKind(cmd *cobra.Command, kindArg, name string, options scaleOptions) error {
	switch normalizeRestartKind(kindArg) {
	case "pod":
		return a.restartPod(cmd, name, options)
	case "deployment":
		return a.restartDeployment(cmd, name, options)
	default:
		return usageError{fmt.Errorf("unknown kind %q (use: pod or deployment)", kindArg)}
	}
}

// runRestartBulkOrInteractive handles `restart` with no positional target.
func (a *App) runRestartBulkOrInteractive(cmd *cobra.Command, options restartOptions) error {
	if options.all || options.selector != "" {
		return a.restartDeployments(cmd, options)
	}
	if options.allNamespaces {
		return usageError{fmt.Errorf("--all-namespaces (-A) needs --all or -l")}
	}
	return a.restartInteractive(cmd, options.scaleOptions)
}

func (a *App) restartDeployment(cmd *cobra.Command, name string, options scaleOptions) error {
	ctx, cancel := a.requestContext(cmd)
	defer cancel()

	a.printTarget()

	deployments := a.Client.AppsV1().Deployments(a.Namespace)

	// Confirm the deployment exists before announcing a restart.
	if _, err := deployments.Get(ctx, name, metav1.GetOptions{}); err != nil {
		return fmt.Errorf("failed to get deployment %s: %w", name, err)
	}

	if options.dryRun {
		fmt.Fprintf(a.Out, "Deployment %s would be restarted (dry-run)\n", name)
		return nil
	}

	if err := a.confirmProduction(options.yes, "Restart "+name); err != nil {
		return err
	}

	if _, err := deployments.Patch(ctx, name, types.StrategicMergePatchType, restartPatch(), metav1.PatchOptions{}); err != nil {
		return fmt.Errorf("failed to restart deployment: %w", err)
	}

	fmt.Fprintf(a.Out, "Deployment %s restarted\n", name)
	return nil
}

// restartPod deletes the pod so its controller recreates it. A pod with no
// controller will not come back, so that case is called out and confirmed.
func (a *App) restartPod(cmd *cobra.Command, name string, options scaleOptions) error {
	ctx, cancel := a.requestContext(cmd)
	defer cancel()

	a.printTarget()

	pods := a.Client.CoreV1().Pods(a.Namespace)
	pod, err := pods.Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		return fmt.Errorf("failed to get pod %s: %w", name, err)
	}
	managed := isManagedPod(pod)

	if options.dryRun {
		if managed {
			fmt.Fprintf(a.Out, "Pod %s would be deleted and recreated by its controller (dry-run)\n", name)
		} else {
			fmt.Fprintf(a.Out, "Pod %s would be deleted; it has no controller, so it would NOT be recreated (dry-run)\n", name)
		}
		return nil
	}

	if err := a.confirmProduction(options.yes, "Restart (delete) pod "+name); err != nil {
		return err
	}
	if !managed && !options.yes {
		prompt := fmt.Sprintf("Pod %s is not managed by a controller and will NOT be recreated. Delete it anyway? [y/N]: ", name)
		if !a.confirm(prompt) {
			return fmt.Errorf("aborted (use --yes to delete an unmanaged pod)")
		}
	}

	if err := pods.Delete(ctx, name, metav1.DeleteOptions{}); err != nil {
		return fmt.Errorf("failed to delete pod %s: %w", name, err)
	}

	if managed {
		fmt.Fprintf(a.Out, "Pod %s deleted; its controller will recreate it\n", name)
	} else {
		fmt.Fprintf(a.Out, "Pod %s deleted\n", name)
	}
	return nil
}

// restartInteractive lets the user pick a deployment to restart.
func (a *App) restartInteractive(cmd *cobra.Command, options scaleOptions) error {
	ctx, cancel := a.requestContext(cmd)
	defer cancel()

	names, err := a.deploymentNames(ctx, a.Namespace, "")
	if err != nil {
		return err
	}
	if len(names) == 0 {
		a.info("No deployments found in namespace %q.\n", a.Namespace)
		return nil
	}

	choice, err := a.selectOne(names)
	if err != nil {
		return err
	}
	return a.restartDeployment(cmd, choice, options)
}

// restartDeployments rolls out a restart of every deployment matching the
// options (a label selector and/or every namespace).
func (a *App) restartDeployments(cmd *cobra.Command, options restartOptions) error {
	ctx, cancel := a.requestContext(cmd)
	defer cancel()

	namespace := a.Namespace
	if options.allNamespaces {
		namespace = metav1.NamespaceAll
	}

	deployments, err := a.listDeployments(ctx, namespace, options.selector)
	if err != nil {
		return err
	}
	scope := restartScope(namespace, options.selector)
	if len(deployments) == 0 {
		a.info("No deployments found %s.\n", scope)
		return nil
	}

	a.printTarget()
	a.info("About to restart %d deployment(s) %s.\n", len(deployments), scope)

	if options.dryRun {
		for i := range deployments {
			fmt.Fprintf(a.Out, "Deployment %s would be restarted (dry-run)\n", deploymentLabel(&deployments[i], options.allNamespaces))
		}
		return nil
	}

	if options.allNamespaces {
		if err := a.confirmClusterWide(options.yes, len(deployments)); err != nil {
			return err
		}
	} else if err := a.confirmProduction(options.yes, fmt.Sprintf("Restart %d deployment(s) %s", len(deployments), scope)); err != nil {
		return err
	}

	patch := restartPatch()
	failed := 0
	for i := range deployments {
		d := &deployments[i]
		if _, err := a.Client.AppsV1().Deployments(d.Namespace).Patch(ctx, d.Name, types.StrategicMergePatchType, patch, metav1.PatchOptions{}); err != nil {
			fmt.Fprintf(a.ErrOut, "failed to restart %s: %v\n", deploymentLabel(d, options.allNamespaces), err)
			failed++
			continue
		}
		fmt.Fprintf(a.Out, "Deployment %s restarted\n", deploymentLabel(d, options.allNamespaces))
	}
	if failed > 0 {
		return fmt.Errorf("%d of %d deployment(s) failed to restart", failed, len(deployments))
	}
	return nil
}

// confirmClusterWide guards a cluster-wide restart behind typing the context
// name, so it cannot happen on a single stray keystroke.
func (a *App) confirmClusterWide(yes bool, count int) error {
	if yes {
		return nil
	}
	name := a.ContextName
	if name == "" {
		if !a.confirm(fmt.Sprintf("Restart %d deployment(s) across ALL namespaces? [y/N]: ", count)) {
			return fmt.Errorf("aborted (use --yes to skip this confirmation)")
		}
		return nil
	}

	fmt.Fprintf(a.ErrOut, "This will restart %d deployment(s) across ALL namespaces in context %q.\n", count, name)
	fmt.Fprintf(a.ErrOut, "Type the context name to confirm: ")
	line, err := bufio.NewReader(a.In).ReadString('\n')
	if err != nil && line == "" {
		return fmt.Errorf("aborted")
	}
	if strings.TrimSpace(line) != name {
		return fmt.Errorf("aborted (context name did not match)")
	}
	return nil
}

// listDeployments pages through the deployments in a namespace (or all of them),
// optionally filtered by a label selector.
func (a *App) listDeployments(ctx context.Context, namespace, selector string) ([]appsv1.Deployment, error) {
	var deployments []appsv1.Deployment
	options := metav1.ListOptions{Limit: defaultPageSize, LabelSelector: selector}
	for {
		list, err := a.Client.AppsV1().Deployments(namespace).List(ctx, options)
		if err != nil {
			return nil, fmt.Errorf("failed to list deployments: %w", err)
		}
		deployments = append(deployments, list.Items...)
		if list.Continue == "" {
			return deployments, nil
		}
		options.Continue = list.Continue
	}
}

// deploymentNames returns the sorted deployment names, for the interactive picker.
func (a *App) deploymentNames(ctx context.Context, namespace, selector string) ([]string, error) {
	deployments, err := a.listDeployments(ctx, namespace, selector)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(deployments))
	for i := range deployments {
		names = append(names, deployments[i].Name)
	}
	return sorted(names), nil
}

func (a *App) completeRestartArgs(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
	switch len(args) {
	case 0:
		names, directive := a.completeDeployments(cmd, args, toComplete)
		for _, kind := range []string{"pod", "deployment"} {
			if strings.HasPrefix(kind, toComplete) {
				names = append(names, kind)
			}
		}
		return names, directive
	case 1:
		switch normalizeRestartKind(args[0]) {
		case "pod":
			return a.completePods(cmd, nil, toComplete)
		case "deployment":
			return a.completeDeployments(cmd, nil, toComplete)
		}
		return nil, cobra.ShellCompDirectiveNoFileComp
	default:
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
}

func normalizeRestartKind(kind string) string {
	switch strings.ToLower(kind) {
	case "pod", "pods", "po":
		return "pod"
	case "deploy", "deploys", "deployment", "deployments":
		return "deployment"
	default:
		return ""
	}
}

func isManagedPod(pod *corev1.Pod) bool {
	for i := range pod.OwnerReferences {
		if ref := pod.OwnerReferences[i]; ref.Controller != nil && *ref.Controller {
			return true
		}
	}
	return false
}

func deploymentLabel(d *appsv1.Deployment, withNamespace bool) string {
	if withNamespace {
		return d.Namespace + "/" + d.Name
	}
	return d.Name
}

func restartScope(namespace, selector string) string {
	where := fmt.Sprintf("in namespace %q", namespace)
	if namespace == metav1.NamespaceAll {
		where = "across all namespaces"
	}
	if selector != "" {
		return fmt.Sprintf("matching %q %s", selector, where)
	}
	return where
}

func restartPatch() []byte {
	return []byte(fmt.Sprintf(
		`{"spec":{"template":{"metadata":{"annotations":{%q:%q}}}}}`,
		restartedAtAnnotation, now().UTC().Format(time.RFC3339),
	))
}
