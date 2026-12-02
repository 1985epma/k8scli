package cmd

import (
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func namespaceObj(name string) *corev1.Namespace {
	return &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: name}}
}

// forceMenu makes selectOne use the built-in numbered menu instead of fzf for
// the duration of the test, even on machines where fzf is installed.
func forceMenu(t *testing.T) {
	t.Helper()
	restore := lookFzf
	lookFzf = func() (string, bool) { return "", false }
	t.Cleanup(func() { lookFzf = restore })
}

func TestPickPodFromMenu(t *testing.T) {
	forceMenu(t)

	h := newHarness(t, runningPod("default", "bravo"), runningPod("default", "alpha"))
	h.app.In = strings.NewReader("2\n") // candidates are sorted: 1=alpha, 2=bravo

	if err := h.run("pick", "pod"); err != nil {
		t.Fatalf("pick pod: %v", err)
	}
	if got := strings.TrimSpace(h.out.String()); got != "bravo" {
		t.Errorf("selected %q; want bravo", got)
	}
	if !strings.Contains(h.errOut.String(), "1  alpha") {
		t.Errorf("menu not shown on stderr:\n%s", h.errOut.String())
	}
}

func TestPickSingleCandidateSkipsPrompt(t *testing.T) {
	forceMenu(t)

	h := newHarness(t, deployment("default", "only", 1))
	// No stdin: a single candidate must be returned without asking.

	if err := h.run("pick", "deployment"); err != nil {
		t.Fatalf("pick deployment: %v", err)
	}
	if got := strings.TrimSpace(h.out.String()); got != "only" {
		t.Errorf("selected %q; want only", got)
	}
}

func TestPickNamespace(t *testing.T) {
	forceMenu(t)

	h := newHarness(t, namespaceObj("kube-system"), namespaceObj("default"))
	h.app.In = strings.NewReader("1\n") // sorted: 1=default

	if err := h.run("pick", "namespaces"); err != nil { // plural alias
		t.Fatalf("pick namespaces: %v", err)
	}
	if got := strings.TrimSpace(h.out.String()); got != "default" {
		t.Errorf("selected %q; want default", got)
	}
}

func TestPickEmptyIsNotAnError(t *testing.T) {
	forceMenu(t)

	h := newHarness(t) // no pods
	if err := h.run("pick", "pod"); err != nil {
		t.Fatalf("pick pod: %v", err)
	}
	if !strings.Contains(h.errOut.String(), "Nothing to pick") {
		t.Errorf("expected empty notice, got stderr: %q", h.errOut.String())
	}
}

func TestPickUnknownKind(t *testing.T) {
	forceMenu(t)

	h := newHarness(t)
	err := h.run("pick", "service")
	if err == nil {
		t.Fatal("expected an error for an unknown kind")
	}
	if ExitCode(err) != 2 {
		t.Errorf("exit code = %d; want 2 (usage error)", ExitCode(err))
	}
}

func TestPickInvalidMenuSelection(t *testing.T) {
	forceMenu(t)

	h := newHarness(t, runningPod("default", "a"), runningPod("default", "b"))
	h.app.In = strings.NewReader("9\n")

	err := h.run("pick", "pod")
	if err == nil || ExitCode(err) != 2 {
		t.Fatalf("err = %v (exit %d); want a usage error", err, ExitCode(err))
	}
}

func TestNormalizePickKind(t *testing.T) {
	cases := map[string]string{
		"pod": "pod", "pods": "pod", "po": "pod",
		"deployment": "deployment", "deployments": "deployment", "deploy": "deployment",
		"namespace": "namespace", "namespaces": "namespace", "ns": "namespace",
		"context": "context", "contexts": "context", "ctx": "context",
		"service": "", "": "",
	}
	for in, want := range cases {
		if got := normalizePickKind(in); got != want {
			t.Errorf("normalizePickKind(%q) = %q; want %q", in, got, want)
		}
	}
}

func TestStaticValuesFilters(t *testing.T) {
	complete := staticValues("name", "age", "restarts")

	got, directive := complete(nil, nil, "r")
	if len(got) != 1 || got[0] != "restarts" {
		t.Errorf("staticValues filtered = %v; want [restarts]", got)
	}
	if directive != 4 /* ShellCompDirectiveNoFileComp */ {
		t.Errorf("directive = %d; want NoFileComp", directive)
	}

	all, _ := complete(nil, nil, "")
	if len(all) != 3 {
		t.Errorf("empty prefix returned %v; want all three", all)
	}
}

func TestCompleteNamespaces(t *testing.T) {
	h := newHarness(t, namespaceObj("default"), namespaceObj("kube-system"), namespaceObj("kube-public"))

	got, _ := h.app.completeNamespaces(nil, nil, "kube-")
	if len(got) != 2 {
		t.Fatalf("completeNamespaces(kube-) = %v; want 2 matches", got)
	}
	for _, name := range got {
		if !strings.HasPrefix(name, "kube-") {
			t.Errorf("unexpected completion %q", name)
		}
	}
}
