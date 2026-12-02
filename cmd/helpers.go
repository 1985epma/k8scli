package cmd

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/1985epma/k8scli/internal/output"
)

// defaultPageSize keeps list requests small on large clusters; commands page
// through the API with it instead of pulling everything in one request.
const defaultPageSize = 500

// rejectName returns a usage error when the chosen format is `name`, which the
// aggregate commands (top, events, cluster) have no sensible rendering for.
func rejectName(cmd *cobra.Command, format output.Format) error {
	if format == output.Name {
		return usageError{fmt.Errorf("output format %q is not supported by %s", format, cmd.Name())}
	}
	return nil
}

// printTarget writes the "Context: X | Namespace: Y" banner used by the mutating
// commands so the user always sees what they are about to change.
func (a *App) printTarget() {
	contextName := a.ContextName
	if contextName == "" {
		contextName = "<none>"
	}
	a.info("Context: %s | Namespace: %s\n", contextName, a.Namespace)
}

// renderTable writes a header and pre-built rows through a kubectl-style
// tabwriter, flushing at the end.
func (a *App) renderTable(header string, rows []string) error {
	table := output.NewTable(a.Out)
	fmt.Fprintln(table, header)
	for _, row := range rows {
		fmt.Fprintln(table, row)
	}
	return table.Flush()
}

// confirmProduction asks the user to confirm a change when the target context
// looks like production and --yes was not passed. action is phrased as the verb
// clause, e.g. "Restart web" or "Scale web from 1 to 4 replicas".
func (a *App) confirmProduction(skip bool, action string) error {
	if skip || !looksLikeProduction(a.ContextName) {
		return nil
	}
	prompt := fmt.Sprintf("Context %q looks like production. %s? [y/N]: ", a.ContextName, action)
	if !a.confirm(prompt) {
		return fmt.Errorf("aborted (use --yes to skip this confirmation)")
	}
	return nil
}

// looksLikeProduction reports whether a context name looks like a production
// cluster. It matches on word-like tokens (split on non-alphanumerics) so
// "prod-main", "production" and "eks/prod" match while "reproduction" does not.
// Extra substrings can be supplied via K8SCLI_PRODUCTION_PATTERNS (comma
// separated) for sites whose naming the heuristic does not cover.
func looksLikeProduction(contextName string) bool {
	lower := strings.ToLower(contextName)

	for _, pattern := range strings.Split(os.Getenv("K8SCLI_PRODUCTION_PATTERNS"), ",") {
		if pattern = strings.TrimSpace(strings.ToLower(pattern)); pattern != "" && strings.Contains(lower, pattern) {
			return true
		}
	}

	// isSeparator splits the context name into word-like tokens (letters and
	// digits), so punctuation such as ':', '/', '-' and '.' delimit tokens.
	isSeparator := func(r rune) bool {
		return (r < 'a' || r > 'z') && (r < '0' || r > '9')
	}
	for _, token := range strings.FieldsFunc(lower, isSeparator) {
		if strings.HasPrefix(token, "prod") || token == "prd" || token == "live" {
			return true
		}
	}
	return false
}

// completeNames is the shared body of the resource-name completion funcs: it
// prepares the client, lists the names in the target namespace and keeps the
// ones matching toComplete.
func (a *App) completeNames(toComplete string, lister func(context.Context) ([]string, error)) ([]string, cobra.ShellCompDirective) {
	if err := a.prepare(); err != nil {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	ctx, cancel := context.WithTimeout(context.Background(), completionTimeout)
	defer cancel()

	all, err := lister(ctx)
	if err != nil {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	names := make([]string, 0, len(all))
	for _, name := range all {
		if strings.HasPrefix(name, toComplete) {
			names = append(names, name)
		}
	}
	return names, cobra.ShellCompDirectiveNoFileComp
}
