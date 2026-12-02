package cmd

import (
	"bufio"
	"context"
	"fmt"
	"os/exec"
	"sort"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/1985epma/k8scli/internal/kubeconfig"
)

// pickKinds are the resource kinds `pick` can choose from, in the order shown
// to the user by completion.
var pickKinds = []string{"pod", "deployment", "namespace", "context"}

// lookFzf finds fzf on the PATH. Test seam: a package var reassigned only in
// tests (see CONTRIBUTING.md) to force the built-in menu instead of launching
// the real fzf; production never changes it.
var lookFzf = func() (string, bool) {
	path, err := exec.LookPath("fzf")
	return path, err == nil
}

func newPickCmd(app *App) *cobra.Command {
	return &cobra.Command{
		Use:   "pick <pod|deployment|namespace|context>",
		Short: "Interactively pick a resource name (fuzzy with fzf, else a menu)",
		Long: "pick lists the chosen resource and lets you select one interactively, " +
			"printing the name to stdout so it composes with other commands. It uses " +
			"fzf when it is installed, otherwise a numbered menu.",
		Example: "  k8scli pick pod\n" +
			"  kubectl describe pod $(k8scli pick pod)\n" +
			"  k8scli use \"$(k8scli pick context)\"",
		Args:              cobra.ExactArgs(1),
		ValidArgsFunction: completePickKinds,
		RunE: func(cmd *cobra.Command, args []string) error {
			return app.runPick(cmd, args[0])
		},
	}
}

func completePickKinds(_ *cobra.Command, args []string, _ string) ([]string, cobra.ShellCompDirective) {
	if len(args) > 0 {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	return pickKinds, cobra.ShellCompDirectiveNoFileComp
}

func (a *App) runPick(cmd *cobra.Command, kind string) error {
	candidates, err := a.pickCandidates(cmd, kind)
	if err != nil {
		return err
	}
	if len(candidates) == 0 {
		a.info("Nothing to pick.\n")
		return nil
	}

	selection, err := a.selectOne(candidates)
	if err != nil {
		return err
	}
	fmt.Fprintln(a.Out, selection)
	return nil
}

// pickCandidates gathers the sorted list of names for the kind. Contexts come
// straight from the kubeconfig; the cluster kinds need a client, so they
// prepare it the same way shell completion does.
func (a *App) pickCandidates(cmd *cobra.Command, kind string) ([]string, error) {
	switch normalizePickKind(kind) {
	case "context":
		contexts, err := kubeconfig.New(a.Kubeconfig).Contexts()
		if err != nil {
			return nil, err
		}
		names := make([]string, 0, len(contexts))
		for _, ctx := range contexts {
			names = append(names, ctx.Name)
		}
		return sorted(names), nil

	case "pod", "deployment", "namespace":
		if err := a.prepare(); err != nil {
			return nil, err
		}
		ctx, cancel := a.requestContext(cmd)
		defer cancel()
		return a.clusterCandidates(ctx, normalizePickKind(kind))

	default:
		return nil, usageError{fmt.Errorf("unknown kind %q (use: %s)", kind, strings.Join(pickKinds, ", "))}
	}
}

func (a *App) clusterCandidates(ctx context.Context, kind string) ([]string, error) {
	switch kind {
	case "pod":
		pods, err := a.listPods(ctx, a.Namespace, "")
		if err != nil {
			return nil, err
		}
		names := make([]string, 0, len(pods))
		for i := range pods {
			names = append(names, pods[i].Name)
		}
		return sorted(names), nil

	case "deployment":
		list, err := a.Client.AppsV1().Deployments(a.Namespace).List(ctx, metav1.ListOptions{})
		if err != nil {
			return nil, fmt.Errorf("failed to list deployments: %w", err)
		}
		names := make([]string, 0, len(list.Items))
		for i := range list.Items {
			names = append(names, list.Items[i].Name)
		}
		return sorted(names), nil

	default: // namespace
		namespaces, err := a.listNamespaces(ctx)
		if err != nil {
			return nil, err
		}
		names := make([]string, 0, len(namespaces))
		for i := range namespaces {
			names = append(names, namespaces[i].Name)
		}
		return sorted(names), nil
	}
}

// selectOne returns the single candidate directly, or asks the user to choose
// between several via fzf (when installed) or the built-in menu.
func (a *App) selectOne(candidates []string) (string, error) {
	if len(candidates) == 1 {
		return candidates[0], nil
	}
	if path, ok := lookFzf(); ok {
		return a.selectWithFzf(path, candidates)
	}
	return a.selectFromMenu(candidates)
}

func (a *App) selectWithFzf(path string, candidates []string) (string, error) {
	cmd := exec.Command(path, "--height=40%", "--reverse", "--prompt", "k8scli> ")
	cmd.Stdin = strings.NewReader(strings.Join(candidates, "\n"))
	cmd.Stderr = a.ErrOut // fzf draws its UI on /dev/tty; keep our stream for messages

	out, err := cmd.Output()
	if err != nil {
		// fzf exits non-zero when the user cancels (Esc / Ctrl-C).
		return "", fmt.Errorf("no selection made")
	}
	selection := strings.TrimSpace(string(out))
	if selection == "" {
		return "", fmt.Errorf("no selection made")
	}
	return selection, nil
}

// selectFromMenu prints a numbered list on stderr and reads the choice from the
// input stream, so it works without fzf and is scriptable in tests.
func (a *App) selectFromMenu(candidates []string) (string, error) {
	for i, candidate := range candidates {
		fmt.Fprintf(a.ErrOut, "%3d  %s\n", i+1, candidate)
	}
	fmt.Fprintf(a.ErrOut, "Select 1-%d: ", len(candidates))

	line, err := bufio.NewReader(a.In).ReadString('\n')
	if err != nil && line == "" {
		return "", fmt.Errorf("no selection made")
	}
	choice, err := strconv.Atoi(strings.TrimSpace(line))
	if err != nil || choice < 1 || choice > len(candidates) {
		return "", usageError{fmt.Errorf("invalid selection %q (enter 1-%d)", strings.TrimSpace(line), len(candidates))}
	}
	return candidates[choice-1], nil
}

func normalizePickKind(kind string) string {
	switch strings.ToLower(kind) {
	case "pod", "pods", "po":
		return "pod"
	case "deployment", "deployments", "deploy", "deploys":
		return "deployment"
	case "namespace", "namespaces", "ns":
		return "namespace"
	case "context", "contexts", "ctx":
		return "context"
	default:
		return ""
	}
}

func sorted(names []string) []string {
	sort.Strings(names)
	return names
}
