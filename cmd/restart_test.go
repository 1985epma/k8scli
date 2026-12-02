package cmd

import (
	"context"
	"strings"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func restartedAtOf(t *testing.T, h *harness, namespace, name string) string {
	t.Helper()
	got, err := h.client.AppsV1().Deployments(namespace).Get(context.Background(), name, metav1.GetOptions{})
	if err != nil {
		t.Fatalf("get deployment: %v", err)
	}
	return got.Spec.Template.Annotations[restartedAtAnnotation]
}

func TestRestartPatchesAnnotation(t *testing.T) {
	h := newHarness(t, deployment("default", "web", 2))

	if err := h.run("restart", "web"); err != nil {
		t.Fatalf("restart: %v", err)
	}
	if restartedAtOf(t, h, "default", "web") == "" {
		t.Error("restartedAt annotation was not set")
	}
	if !strings.Contains(h.out.String(), "Deployment web restarted") {
		t.Errorf("unexpected output: %q", h.out.String())
	}
}

func TestRestartDryRunDoesNotPatch(t *testing.T) {
	h := newHarness(t, deployment("default", "web", 2))

	if err := h.run("restart", "web", "--dry-run"); err != nil {
		t.Fatalf("restart --dry-run: %v", err)
	}
	if got := restartedAtOf(t, h, "default", "web"); got != "" {
		t.Errorf("dry-run set the annotation to %q", got)
	}
	if !strings.Contains(h.out.String(), "would be restarted") {
		t.Errorf("unexpected output: %q", h.out.String())
	}
}

func TestRestartMissingDeployment(t *testing.T) {
	h := newHarness(t)

	err := h.run("restart", "ghost")
	if err == nil || !strings.Contains(err.Error(), "failed to get deployment ghost") {
		t.Fatalf("err = %v; want a lookup error", err)
	}
}

func TestRestartProductionNeedsConfirmation(t *testing.T) {
	h := newHarness(t, deployment("default", "web", 1))
	h.app.ContextName = "prod-cluster"

	if err := h.run("restart", "web"); err == nil {
		t.Fatal("restart succeeded without confirmation")
	}
	if got := restartedAtOf(t, h, "default", "web"); got != "" {
		t.Errorf("annotation set despite refusal: %q", got)
	}
}
