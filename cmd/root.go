// Package cmd wires the k8scli commands.
package cmd

import (
	"context"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/spf13/cobra"
	"k8s.io/client-go/kubernetes"
	metricsclient "k8s.io/metrics/pkg/client/clientset/versioned"

	"github.com/1985epma/k8scli/internal/kubeconfig"
	"github.com/1985epma/k8scli/internal/output"
)

const (
	requiresClusterAnnotation = "requires-cluster"
	defaultRequestTimeout     = 30 * time.Second
)

// App holds the state shared by the commands. Commands depend on the
// kubernetes.Interface instead of a concrete clientset so tests can inject
// a fake one.
type App struct {
	In     io.Reader
	Out    io.Writer
	ErrOut io.Writer

	// Flags.
	Kubeconfig     string
	Namespace      string
	Context        string
	Output         string
	RequestTimeout time.Duration
	Quiet          bool
	Verbose        bool
	NoColor        bool

	// Client is built lazily from the kubeconfig unless a test provides one.
	Client kubernetes.Interface
	// MetricsClient talks to the metrics.k8s.io API (used by `top`). It is
	// built lazily alongside Client unless a test provides one.
	MetricsClient metricsclient.Interface
	// ContextName is the kubeconfig context the commands talk to.
	ContextName string
}

// NewApp returns an App wired to the process streams.
func NewApp() *App {
	return &App{In: os.Stdin, Out: os.Stdout, ErrOut: os.Stderr}
}

// Execute runs the CLI with the given context and returns the exit error.
func Execute(ctx context.Context) error {
	return NewRootCmd(NewApp()).ExecuteContext(ctx)
}

// NewRootCmd builds the command tree for app.
func NewRootCmd(app *App) *cobra.Command {
	rootCmd := &cobra.Command{
		Use:           "k8scli",
		Short:         "Kubernetes CLI helper",
		Long:          "k8scli is a small helper for everyday Kubernetes work: switch contexts, inspect pods and scale deployments.",
		Version:       versionString(),
		SilenceErrors: true,
		PersistentPreRunE: func(cmd *cobra.Command, _ []string) error {
			// Arguments are already validated here, so from now on errors are
			// runtime errors and do not deserve a usage dump.
			cmd.SilenceUsage = true

			app.applyEnvDefaults(cmd)

			if cmd.Annotations[requiresClusterAnnotation] != "true" {
				return nil
			}
			return app.prepare()
		},
	}

	// Flag parsing errors are user mistakes: surface them with exit code 2.
	rootCmd.SetFlagErrorFunc(func(_ *cobra.Command, err error) error {
		return usageError{err}
	})

	rootCmd.SetIn(app.In)
	rootCmd.SetOut(app.Out)
	rootCmd.SetErr(app.ErrOut)
	rootCmd.SetVersionTemplate("{{.Version}}\n")
	rootCmd.CompletionOptions.DisableDefaultCmd = true

	rootCmd.PersistentFlags().StringVar(&app.Kubeconfig, "kubeconfig", "", "path to kubeconfig file (default: $KUBECONFIG or ~/.kube/config)")
	rootCmd.PersistentFlags().StringVarP(&app.Namespace, "namespace", "n", "", "namespace (default: the current context's namespace, or \"default\")")
	rootCmd.PersistentFlags().StringVar(&app.Context, "context", "", "kubeconfig context to use for this command (default: the current context)")
	rootCmd.PersistentFlags().DurationVar(&app.RequestTimeout, "request-timeout", defaultRequestTimeout, "timeout for requests to the cluster (0 disables it)")
	rootCmd.PersistentFlags().BoolVarP(&app.Quiet, "quiet", "q", false, "suppress informational messages on stderr")
	rootCmd.PersistentFlags().BoolVar(&app.Verbose, "verbose", false, "print the resolved context, namespace and kubeconfig to stderr")
	rootCmd.PersistentFlags().BoolVar(&app.NoColor, "no-color", false, "disable coloured output (also honoured via the NO_COLOR env var)")

	_ = rootCmd.RegisterFlagCompletionFunc("context", app.completeContexts)
	_ = rootCmd.RegisterFlagCompletionFunc("namespace", app.completeNamespaces)

	rootCmd.AddCommand(
		newCompletionCmd(rootCmd),
		newPodsCmd(app),
		newPodsAllCmd(app),
		newTopCmd(app),
		newClusterCmd(app),
		newEventsCmd(app),
		newScaleCmd(app),
		newSetCmd(app),
		newRestartCmd(app),
		newCanICmd(app),
		newLogsCmd(app),
		newUseCmd(app),
		newContextsCmd(app),
		newPickCmd(app),
		newVersionCmd(app),
	)

	// Report wrong arguments as usage errors (exit code 2) across every command.
	wrapUsageArgs(rootCmd)

	return rootCmd
}

// prepare resolves the kubeconfig, builds the client and picks the namespace.
func (a *App) prepare() error {
	loader := kubeconfig.New(a.Kubeconfig).WithContext(a.Context)

	if a.Client == nil {
		if a.Context != "" {
			ok, err := loader.HasContext(a.Context)
			if err != nil {
				return err
			}
			if !ok {
				return usageError{fmt.Errorf("context %q not found in kubeconfig", a.Context)}
			}
		}

		config, err := loader.RESTConfig()
		if err != nil {
			return err
		}
		client, err := kubernetes.NewForConfig(config)
		if err != nil {
			return fmt.Errorf("failed to create clientset: %w", err)
		}
		a.Client = client

		metrics, err := metricsclient.NewForConfig(config)
		if err != nil {
			return fmt.Errorf("failed to create metrics clientset: %w", err)
		}
		a.MetricsClient = metrics

		if a.ContextName == "" {
			a.ContextName = loader.CurrentContext()
		}
		if a.Namespace == "" {
			a.Namespace = loader.Namespace()
		}
	}

	if a.Namespace == "" {
		a.Namespace = kubeconfig.DefaultNamespace
	}

	if a.Verbose {
		kubeconfigPath := a.Kubeconfig
		if kubeconfigPath == "" {
			kubeconfigPath = "$KUBECONFIG or ~/.kube/config"
		}
		fmt.Fprintf(a.ErrOut, "context=%s namespace=%s kubeconfig=%s\n", a.ContextName, a.Namespace, kubeconfigPath)
	}
	return nil
}

// applyEnvDefaults fills flags the user did not set from K8SCLI_* environment
// variables (and NO_COLOR), keeping precedence flags > env > defaults.
func (a *App) applyEnvDefaults(cmd *cobra.Command) {
	if !cmd.Flags().Changed("namespace") && a.Namespace == "" {
		a.Namespace = os.Getenv("K8SCLI_NAMESPACE")
	}
	if !cmd.Flags().Changed("context") && a.Context == "" {
		a.Context = os.Getenv("K8SCLI_CONTEXT")
	}
	if out := cmd.Flags().Lookup("output"); out != nil && !out.Changed {
		if env := os.Getenv("K8SCLI_OUTPUT"); env != "" {
			a.Output = env
		}
	}
	if !cmd.Flags().Changed("no-color") && os.Getenv("NO_COLOR") != "" {
		a.NoColor = true
	}
}

// info writes an informational message to stderr unless --quiet is set.
func (a *App) info(format string, args ...any) {
	if a.Quiet {
		return
	}
	fmt.Fprintf(a.ErrOut, format, args...)
}

// requestContext returns a context bounded by --request-timeout.
func (a *App) requestContext(cmd *cobra.Command) (context.Context, context.CancelFunc) {
	ctx := cmd.Context()
	if ctx == nil {
		ctx = context.Background()
	}
	if a.RequestTimeout > 0 {
		return context.WithTimeout(ctx, a.RequestTimeout)
	}
	return ctx, func() {}
}

// outputFormat parses the --output flag.
func (a *App) outputFormat() (output.Format, error) {
	return output.ParseFormat(a.Output)
}

// addOutputFlag registers -o/--output on cmd.
func (a *App) addOutputFlag(cmd *cobra.Command) {
	cmd.Flags().StringVarP(&a.Output, "output", "o", string(output.Table), "output format: table, wide, json, yaml or name")
	_ = cmd.RegisterFlagCompletionFunc("output", staticValues(
		string(output.Table), string(output.Wide), string(output.JSON), string(output.YAML), string(output.Name),
	))
}
