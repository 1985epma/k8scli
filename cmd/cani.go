package cmd

import (
	"fmt"
	"sort"
	"strings"

	"github.com/spf13/cobra"
	authorizationv1 "k8s.io/api/authorization/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/1985epma/k8scli/internal/output"
)

// caniVerbs and caniResources are the common values offered by completion. The
// API accepts any string (including "*"), so these are a convenience, not a
// closed set.
var (
	caniVerbs     = []string{"get", "list", "watch", "create", "update", "patch", "delete", "deletecollection", "*"}
	caniResources = []string{"pods", "pods/log", "deployments", "services", "configmaps", "secrets", "nodes", "namespaces", "events", "*"}
)

type caniOptions struct {
	allNamespaces bool
	subresource   string
	list          bool
}

func (o *caniOptions) addFlags(cmd *cobra.Command) {
	cmd.Flags().BoolVarP(&o.allNamespaces, "all-namespaces", "A", false, "check cluster-wide (across all namespaces) instead of the current namespace")
	cmd.Flags().StringVar(&o.subresource, "subresource", "", "subresource to check, e.g. log, exec or scale")
	cmd.Flags().BoolVar(&o.list, "list", false, "list every action you may perform in the namespace instead of checking one")
	_ = cmd.RegisterFlagCompletionFunc("subresource", staticValues("log", "exec", "status", "scale", "portforward"))
}

func newCanICmd(app *App) *cobra.Command {
	var options caniOptions

	cmd := &cobra.Command{
		Use:   "can-i <verb> <resource> [name]",
		Short: "Check whether your credentials may perform an action",
		Long: "can-i asks the API server (SelfSubjectAccessReview) whether your " +
			"credentials are allowed to perform an action, like `kubectl auth can-i`. " +
			"It prints \"yes\" or \"no\" and exits 0 when allowed, 1 when not, so it " +
			"composes in scripts. With --list it prints every action you may take in " +
			"the namespace (SelfSubjectRulesReview).",
		Example: "  k8scli can-i get pods\n" +
			"  k8scli can-i delete pod my-pod\n" +
			"  k8scli can-i get pods --subresource log\n" +
			"  k8scli can-i create deployments.apps -A\n" +
			"  k8scli can-i --list\n" +
			"  k8scli can-i get secrets -o json",
		Args:              cobra.MaximumNArgs(3),
		ValidArgsFunction: completeCanIArgs,
		Annotations: map[string]string{
			requiresClusterAnnotation: "true",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			return app.runCanI(cmd, args, options)
		},
	}

	app.addOutputFlag(cmd)
	options.addFlags(cmd)
	return cmd
}

func (a *App) runCanI(cmd *cobra.Command, args []string, options caniOptions) error {
	format, err := a.outputFormat()
	if err != nil {
		return err
	}
	if err := rejectName(cmd, format); err != nil {
		return err
	}

	if options.list {
		if len(args) > 0 {
			return usageError{fmt.Errorf("--list does not take a verb or resource")}
		}
		if options.allNamespaces {
			return usageError{fmt.Errorf("--all-namespaces (-A) cannot be combined with --list; --list is per-namespace")}
		}
		return a.caniList(cmd, format)
	}

	if len(args) < 2 {
		return usageError{fmt.Errorf("can-i needs a verb and a resource (e.g. can-i get pods), or --list")}
	}
	name := ""
	if len(args) == 3 {
		name = args[2]
	}
	return a.caniCheck(cmd, format, args[0], args[1], name, options)
}

// caniResult is the JSON/YAML shape of a single access check.
type caniResult struct {
	Allowed         bool   `json:"allowed"`
	Denied          bool   `json:"denied,omitempty"`
	Reason          string `json:"reason,omitempty"`
	EvaluationError string `json:"evaluationError,omitempty"`
}

func (a *App) caniCheck(cmd *cobra.Command, format output.Format, verb, resourceArg, name string, options caniOptions) error {
	ctx, cancel := a.requestContext(cmd)
	defer cancel()

	resource, subresource, group := parseResourceArg(resourceArg)
	if options.subresource != "" {
		subresource = options.subresource
	}

	// An empty namespace asks the API server about the resource across all
	// namespaces (and is what cluster-scoped resources expect anyway).
	namespace := a.Namespace
	if options.allNamespaces {
		namespace = ""
	}

	review := &authorizationv1.SelfSubjectAccessReview{
		Spec: authorizationv1.SelfSubjectAccessReviewSpec{
			ResourceAttributes: &authorizationv1.ResourceAttributes{
				Namespace:   namespace,
				Verb:        verb,
				Group:       group,
				Resource:    resource,
				Subresource: subresource,
				Name:        name,
			},
		},
	}

	result, err := a.Client.AuthorizationV1().SelfSubjectAccessReviews().Create(ctx, review, metav1.CreateOptions{})
	if err != nil {
		return fmt.Errorf("failed to check access: %w", err)
	}
	status := result.Status

	if format.Structured() {
		return output.WriteStructured(a.Out, format, caniResult{
			Allowed:         status.Allowed && !status.Denied,
			Denied:          status.Denied,
			Reason:          status.Reason,
			EvaluationError: status.EvaluationError,
		})
	}

	allowed := status.Allowed && !status.Denied
	// --quiet suppresses the yes/no line (like `kubectl auth can-i -q`); the
	// exit code still carries the answer, so scripts can test it silently.
	if !a.Quiet {
		if allowed {
			fmt.Fprintln(a.Out, "yes")
		} else {
			fmt.Fprintln(a.Out, "no")
		}
	}
	if status.Reason != "" {
		a.info("%s\n", status.Reason)
	}
	if status.EvaluationError != "" {
		a.info("warning: %s\n", status.EvaluationError)
	}
	if !allowed {
		// Exit 1 like `kubectl auth can-i`, but without a stderr "Error:" line:
		// the answer is already on stdout.
		return silentError{code: 1}
	}
	return nil
}

// caniRules is the JSON/YAML shape of the --list output.
type caniRules struct {
	Namespace        string                            `json:"namespace"`
	Incomplete       bool                              `json:"incomplete"`
	ResourceRules    []authorizationv1.ResourceRule    `json:"resourceRules"`
	NonResourceRules []authorizationv1.NonResourceRule `json:"nonResourceRules"`
	EvaluationError  string                            `json:"evaluationError,omitempty"`
}

func (a *App) caniList(cmd *cobra.Command, format output.Format) error {
	ctx, cancel := a.requestContext(cmd)
	defer cancel()

	review := &authorizationv1.SelfSubjectRulesReview{
		Spec: authorizationv1.SelfSubjectRulesReviewSpec{Namespace: a.Namespace},
	}
	result, err := a.Client.AuthorizationV1().SelfSubjectRulesReviews().Create(ctx, review, metav1.CreateOptions{})
	if err != nil {
		return fmt.Errorf("failed to list permissions: %w", err)
	}
	status := result.Status

	if format.Structured() {
		return output.WriteStructured(a.Out, format, caniRules{
			Namespace:        a.Namespace,
			Incomplete:       status.Incomplete,
			ResourceRules:    status.ResourceRules,
			NonResourceRules: status.NonResourceRules,
			EvaluationError:  status.EvaluationError,
		})
	}

	rows := make([]string, 0, len(status.ResourceRules)+len(status.NonResourceRules))
	for _, rule := range status.ResourceRules {
		rows = append(rows, fmt.Sprintf("%s\t%s\t%s\t%s",
			valueOrDash(resourceRuleResources(rule)),
			"[]",
			bracketList(rule.ResourceNames),
			bracketList(rule.Verbs),
		))
	}
	for _, rule := range status.NonResourceRules {
		rows = append(rows, fmt.Sprintf("%s\t%s\t%s\t%s",
			"",
			bracketList(rule.NonResourceURLs),
			"[]",
			bracketList(rule.Verbs),
		))
	}
	sort.Strings(rows)

	if err := a.renderTable("RESOURCES\tNON-RESOURCE URLS\tRESOURCE NAMES\tVERBS", rows); err != nil {
		return err
	}
	if status.EvaluationError != "" {
		a.info("warning: %s\n", status.EvaluationError)
	}
	if status.Incomplete {
		a.info("warning: the list of permissions may be incomplete\n")
	}
	return nil
}

// parseResourceArg splits a resource argument into resource, subresource and
// API group. It accepts the kubectl-style forms "pods", "pods/log",
// "deployments.apps" and "deployments.apps/scale".
func parseResourceArg(arg string) (resource, subresource, group string) {
	resource = arg
	if slash := strings.IndexByte(resource, '/'); slash >= 0 {
		resource, subresource = resource[:slash], resource[slash+1:]
	}
	if dot := strings.IndexByte(resource, '.'); dot >= 0 {
		resource, group = resource[:dot], resource[dot+1:]
	}
	return resource, subresource, group
}

// resourceRuleResources renders a rule's resources with their API group, e.g.
// "deployments.apps" or just "pods" for the core group.
func resourceRuleResources(rule authorizationv1.ResourceRule) string {
	groups := rule.APIGroups
	if len(groups) == 0 {
		groups = []string{""}
	}
	parts := make([]string, 0, len(rule.Resources)*len(groups))
	for _, res := range rule.Resources {
		for _, group := range groups {
			if group == "" {
				parts = append(parts, res)
			} else {
				parts = append(parts, res+"."+group)
			}
		}
	}
	return strings.Join(parts, ",")
}

func bracketList(values []string) string {
	return "[" + strings.Join(values, " ") + "]"
}

func completeCanIArgs(_ *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
	var values []string
	switch len(args) {
	case 0:
		values = caniVerbs
	case 1:
		values = caniResources
	default:
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	matches := make([]string, 0, len(values))
	for _, value := range values {
		if strings.HasPrefix(value, toComplete) {
			matches = append(matches, value)
		}
	}
	return matches, cobra.ShellCompDirectiveNoFileComp
}
