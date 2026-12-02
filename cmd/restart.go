package cmd

import (
	"fmt"
	"time"

	"github.com/spf13/cobra"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
)

// restartedAtAnnotation matches kubectl's `rollout restart`, so a restart done
// here looks the same as one done with kubectl.
const restartedAtAnnotation = "kubectl.kubernetes.io/restartedAt"

func newRestartCmd(app *App) *cobra.Command {
	var options scaleOptions

	cmd := &cobra.Command{
		Use:               "restart <deployment>",
		Short:             "Roll out a restart of a deployment",
		Example:           "  k8scli restart myapp\n  k8scli restart myapp --dry-run",
		Args:              cobra.ExactArgs(1),
		ValidArgsFunction: app.completeDeployments,
		Annotations: map[string]string{
			requiresClusterAnnotation: "true",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			return app.restartDeployment(cmd, args[0], options)
		},
	}

	options.addFlags(cmd)
	return cmd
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

	patch := fmt.Sprintf(
		`{"spec":{"template":{"metadata":{"annotations":{%q:%q}}}}}`,
		restartedAtAnnotation, now().UTC().Format(time.RFC3339),
	)
	if _, err := deployments.Patch(ctx, name, types.StrategicMergePatchType, []byte(patch), metav1.PatchOptions{}); err != nil {
		return fmt.Errorf("failed to restart deployment: %w", err)
	}

	fmt.Fprintf(a.Out, "Deployment %s restarted\n", name)
	return nil
}
