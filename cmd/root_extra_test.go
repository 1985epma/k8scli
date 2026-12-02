package cmd

import (
	"strings"
	"testing"
)

func TestEnvNamespaceDefault(t *testing.T) {
	t.Setenv("K8SCLI_NAMESPACE", "from-env")
	h := newHarness(t)

	if err := h.run("pods"); err != nil {
		t.Fatalf("pods: %v", err)
	}
	if !strings.Contains(h.errOut.String(), `namespace "from-env"`) {
		t.Errorf("K8SCLI_NAMESPACE not applied: %q", h.errOut.String())
	}
}

func TestFlagBeatsEnvNamespace(t *testing.T) {
	t.Setenv("K8SCLI_NAMESPACE", "from-env")
	h := newHarness(t)

	if err := h.run("pods", "-n", "from-flag"); err != nil {
		t.Fatalf("pods: %v", err)
	}
	if !strings.Contains(h.errOut.String(), `namespace "from-flag"`) {
		t.Errorf("flag should win over env: %q", h.errOut.String())
	}
}

func TestContextFlagWired(t *testing.T) {
	h := newHarness(t, runningPod("default", "api-1"))

	if err := h.run("pods", "--context", "staging"); err != nil {
		t.Fatalf("pods --context: %v", err)
	}
	if h.app.Context != "staging" {
		t.Errorf("--context not bound: %q", h.app.Context)
	}
}

func TestScaleQuietSuppressesBanner(t *testing.T) {
	h := newHarness(t, deployment("default", "web", 1))

	if err := h.run("scale", "web", "3", "-q"); err != nil {
		t.Fatalf("scale -q: %v", err)
	}
	if strings.Contains(h.errOut.String(), "Context:") {
		t.Errorf("--quiet should suppress the context banner: %q", h.errOut.String())
	}
}

func TestVerbosePrintsResolvedContext(t *testing.T) {
	h := newHarness(t)

	if err := h.run("pods", "--verbose", "-n", "team-x"); err != nil {
		t.Fatalf("pods --verbose: %v", err)
	}
	if !strings.Contains(h.errOut.String(), "namespace=team-x") {
		t.Errorf("--verbose should print the resolved namespace: %q", h.errOut.String())
	}
}
