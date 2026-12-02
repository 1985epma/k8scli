package cmd

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/1985epma/k8scli/internal/kubeconfig"
	"github.com/1985epma/k8scli/internal/output"
)

func newContextsCmd(app *App) *cobra.Command {
	cmd := &cobra.Command{
		Use:     "contexts",
		Short:   "List available contexts",
		Example: "  k8scli contexts\n  k8scli contexts -o json",
		Args:    cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			return app.runContexts()
		},
	}

	app.addOutputFlag(cmd)
	return cmd
}

func (a *App) runContexts() error {
	format, err := a.outputFormat()
	if err != nil {
		return err
	}

	contexts, err := kubeconfig.New(a.Kubeconfig).Contexts()
	if err != nil {
		return err
	}

	if format.Structured() {
		return output.WriteStructured(a.Out, format, contexts)
	}

	if format == output.Name {
		for _, ctx := range contexts {
			fmt.Fprintln(a.Out, ctx.Name)
		}
		return nil
	}

	rows := make([]string, 0, len(contexts))
	for _, ctx := range contexts {
		marker := ""
		if ctx.Current {
			marker = "*"
		}
		rows = append(rows, fmt.Sprintf("%s\t%s\t%s\t%s\t%s", marker, ctx.Name, ctx.Cluster, ctx.User, ctx.Namespace))
	}
	return a.renderTable("CURRENT\tNAME\tCLUSTER\tAUTHINFO\tNAMESPACE", rows)
}

func newUseCmd(app *App) *cobra.Command {
	return &cobra.Command{
		Use:   "use <context>",
		Short: "Switch to a context (docker-desktop, eks, minikube, ...)",
		Example: "  k8scli use docker-desktop\n" +
			"  k8scli use arn:aws:eks:us-east-1:123456789:cluster/my-cluster",
		Args:              cobra.ExactArgs(1),
		ValidArgsFunction: app.completeContexts,
		RunE: func(_ *cobra.Command, args []string) error {
			if err := kubeconfig.New(app.Kubeconfig).UseContext(args[0]); err != nil {
				return err
			}
			_, err := fmt.Fprintf(app.Out, "Switched to context: %s\n", args[0])
			return err
		},
	}
}
