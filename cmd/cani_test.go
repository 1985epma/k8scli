package cmd

import (
	"strings"
	"testing"

	authorizationv1 "k8s.io/api/authorization/v1"
	"k8s.io/apimachinery/pkg/runtime"
	k8stesting "k8s.io/client-go/testing"
)

// allowAccessReview makes the fake clientset answer SelfSubjectAccessReview
// with the given decision, capturing the attributes the command sent.
func allowAccessReview(h *harness, allowed bool, reason string) *authorizationv1.ResourceAttributes {
	captured := &authorizationv1.ResourceAttributes{}
	h.client.PrependReactor("create", "selfsubjectaccessreviews", func(action k8stesting.Action) (bool, runtime.Object, error) {
		review := action.(k8stesting.CreateAction).GetObject().(*authorizationv1.SelfSubjectAccessReview)
		if review.Spec.ResourceAttributes != nil {
			*captured = *review.Spec.ResourceAttributes
		}
		review.Status = authorizationv1.SubjectAccessReviewStatus{Allowed: allowed, Reason: reason}
		return true, review, nil
	})
	return captured
}

func TestCanIAllowed(t *testing.T) {
	h := newHarness(t)
	allowAccessReview(h, true, "")

	if err := h.run("can-i", "get", "pods"); err != nil {
		t.Fatalf("can-i get pods: %v", err)
	}
	if got := strings.TrimSpace(h.out.String()); got != "yes" {
		t.Errorf("stdout = %q; want %q", got, "yes")
	}
}

func TestCanIDeniedExitsOneSilently(t *testing.T) {
	h := newHarness(t)
	allowAccessReview(h, false, "not allowed by RBAC")

	err := h.run("can-i", "delete", "secrets")
	if err == nil {
		t.Fatal("expected a non-nil error for a denied check")
	}
	if ExitCode(err) != 1 {
		t.Errorf("exit code = %d; want 1", ExitCode(err))
	}
	if !Silent(err) {
		t.Error("denied check should return a silent error (nothing extra on stderr)")
	}
	if got := strings.TrimSpace(h.out.String()); got != "no" {
		t.Errorf("stdout = %q; want %q", got, "no")
	}
	if !strings.Contains(h.errOut.String(), "not allowed by RBAC") {
		t.Errorf("stderr = %q; want it to include the reason", h.errOut.String())
	}
}

func TestCanIParsesResourceGroupAndNamespace(t *testing.T) {
	h := newHarness(t)
	captured := allowAccessReview(h, true, "")

	if err := h.run("can-i", "create", "deployments.apps", "-A", "--subresource", "scale"); err != nil {
		t.Fatalf("can-i: %v", err)
	}
	if captured.Verb != "create" {
		t.Errorf("verb = %q; want create", captured.Verb)
	}
	if captured.Resource != "deployments" || captured.Group != "apps" {
		t.Errorf("resource/group = %q/%q; want deployments/apps", captured.Resource, captured.Group)
	}
	if captured.Subresource != "scale" {
		t.Errorf("subresource = %q; want scale", captured.Subresource)
	}
	if captured.Namespace != "" {
		t.Errorf("namespace = %q; want empty (all namespaces) for -A", captured.Namespace)
	}
}

func TestCanINameArgument(t *testing.T) {
	h := newHarness(t)
	captured := allowAccessReview(h, true, "")

	if err := h.run("can-i", "get", "pods/log", "my-pod"); err != nil {
		t.Fatalf("can-i: %v", err)
	}
	if captured.Resource != "pods" || captured.Subresource != "log" {
		t.Errorf("resource/subresource = %q/%q; want pods/log", captured.Resource, captured.Subresource)
	}
	if captured.Name != "my-pod" {
		t.Errorf("name = %q; want my-pod", captured.Name)
	}
}

func TestCanIJSON(t *testing.T) {
	h := newHarness(t)
	allowAccessReview(h, true, "")

	if err := h.run("can-i", "get", "pods", "-o", "json"); err != nil {
		t.Fatalf("can-i -o json: %v", err)
	}
	out := h.out.String()
	if !strings.Contains(out, `"allowed": true`) {
		t.Errorf("json output = %q; want it to report allowed: true", out)
	}
}

func TestCanIList(t *testing.T) {
	h := newHarness(t)
	h.client.PrependReactor("create", "selfsubjectrulesreviews", func(action k8stesting.Action) (bool, runtime.Object, error) {
		review := action.(k8stesting.CreateAction).GetObject().(*authorizationv1.SelfSubjectRulesReview)
		review.Status = authorizationv1.SubjectRulesReviewStatus{
			ResourceRules: []authorizationv1.ResourceRule{
				{Verbs: []string{"get", "list"}, APIGroups: []string{""}, Resources: []string{"pods"}},
				{Verbs: []string{"create"}, APIGroups: []string{"apps"}, Resources: []string{"deployments"}},
			},
			NonResourceRules: []authorizationv1.NonResourceRule{
				{Verbs: []string{"get"}, NonResourceURLs: []string{"/healthz"}},
			},
		}
		return true, review, nil
	})

	if err := h.run("can-i", "--list"); err != nil {
		t.Fatalf("can-i --list: %v", err)
	}
	out := h.out.String()
	for _, want := range []string{"RESOURCES", "pods", "deployments.apps", "/healthz", "[get list]"} {
		if !strings.Contains(out, want) {
			t.Errorf("list output missing %q; got:\n%s", want, out)
		}
	}
}

func TestCanIUsageErrors(t *testing.T) {
	cases := [][]string{
		{"can-i", "get"},                       // missing resource
		{"can-i"},                              // nothing and no --list
		{"can-i", "--list", "get", "pods"},     // --list with args
		{"can-i", "--list", "-A"},              // --list with -A
		{"can-i", "get", "pods", "-o", "name"}, // name format unsupported
	}
	for _, args := range cases {
		h := newHarness(t)
		allowAccessReview(h, true, "")
		err := h.run(args...)
		if err == nil || ExitCode(err) != 2 {
			t.Errorf("%v: err = %v (exit %d); want a usage error", args, err, ExitCode(err))
		}
	}
}

func TestCompleteCanIArgs(t *testing.T) {
	verbs, _ := completeCanIArgs(nil, nil, "cr")
	if len(verbs) != 1 || verbs[0] != "create" {
		t.Errorf("verb completion for %q = %v; want [create]", "cr", verbs)
	}
	resources, _ := completeCanIArgs(nil, []string{"get"}, "pod")
	if len(resources) == 0 || resources[0] != "pods" {
		t.Errorf("resource completion = %v; want it to start with pods", resources)
	}
	none, _ := completeCanIArgs(nil, []string{"get", "pods"}, "")
	if none != nil {
		t.Errorf("third-arg completion = %v; want nil", none)
	}
}

func TestParseResourceArg(t *testing.T) {
	cases := []struct {
		arg                  string
		resource, sub, group string
	}{
		{"pods", "pods", "", ""},
		{"pods/log", "pods", "log", ""},
		{"deployments.apps", "deployments", "", "apps"},
		{"deployments.apps/scale", "deployments", "scale", "apps"},
		{"*", "*", "", ""},
	}
	for _, tc := range cases {
		resource, sub, group := parseResourceArg(tc.arg)
		if resource != tc.resource || sub != tc.sub || group != tc.group {
			t.Errorf("parseResourceArg(%q) = %q/%q/%q; want %q/%q/%q",
				tc.arg, resource, sub, group, tc.resource, tc.sub, tc.group)
		}
	}
}
