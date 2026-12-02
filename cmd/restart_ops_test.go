package cmd

import (
	"context"
	"strings"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func managedPod(namespace, name string) *corev1.Pod {
	pod := runningPod(namespace, name)
	controller := true
	pod.OwnerReferences = []metav1.OwnerReference{
		{APIVersion: "apps/v1", Kind: "ReplicaSet", Name: name + "-rs", Controller: &controller},
	}
	return pod
}

func deploymentWithLabels(namespace, name string, replicas int32, labels map[string]string) *appsv1.Deployment {
	d := deployment(namespace, name, replicas)
	d.Labels = labels
	return d
}

func podExists(t *testing.T, h *harness, namespace, name string) bool {
	t.Helper()
	_, err := h.client.CoreV1().Pods(namespace).Get(context.Background(), name, metav1.GetOptions{})
	return err == nil
}

func TestRestartPodManagedDeletes(t *testing.T) {
	h := newHarness(t, managedPod("default", "web-abc"))

	if err := h.run("restart", "pod", "web-abc"); err != nil {
		t.Fatalf("restart pod: %v", err)
	}
	if podExists(t, h, "default", "web-abc") {
		t.Error("pod was not deleted")
	}
	if !strings.Contains(h.out.String(), "controller will recreate it") {
		t.Errorf("unexpected output: %q", h.out.String())
	}
}

func TestRestartPodUnmanagedNeedsConfirmation(t *testing.T) {
	t.Run("declined", func(t *testing.T) {
		h := newHarness(t, runningPod("default", "lonely")) // no owner reference
		h.app.In = strings.NewReader("n\n")

		if err := h.run("restart", "pod", "lonely"); err == nil {
			t.Fatal("expected refusal to abort")
		}
		if !podExists(t, h, "default", "lonely") {
			t.Error("pod deleted despite refusal")
		}
	})

	t.Run("yes flag", func(t *testing.T) {
		h := newHarness(t, runningPod("default", "lonely"))

		if err := h.run("restart", "pod", "lonely", "--yes"); err != nil {
			t.Fatalf("restart pod --yes: %v", err)
		}
		if podExists(t, h, "default", "lonely") {
			t.Error("pod not deleted with --yes")
		}
	})
}

func TestRestartPodDryRun(t *testing.T) {
	h := newHarness(t, managedPod("default", "web-abc"))

	if err := h.run("restart", "pod", "web-abc", "--dry-run"); err != nil {
		t.Fatalf("restart pod --dry-run: %v", err)
	}
	if !podExists(t, h, "default", "web-abc") {
		t.Error("dry-run deleted the pod")
	}
	if !strings.Contains(h.out.String(), "would be deleted") {
		t.Errorf("unexpected output: %q", h.out.String())
	}
}

func TestRestartPodMissing(t *testing.T) {
	h := newHarness(t)
	err := h.run("restart", "pod", "ghost")
	if err == nil || !strings.Contains(err.Error(), "failed to get pod ghost") {
		t.Fatalf("err = %v; want a lookup error", err)
	}
}

func TestRestartAllDeployments(t *testing.T) {
	h := newHarness(t, deployment("default", "web", 1), deployment("default", "api", 2))

	if err := h.run("restart", "--all"); err != nil {
		t.Fatalf("restart --all: %v", err)
	}
	for _, name := range []string{"web", "api"} {
		if restartedAtOf(t, h, "default", name) == "" {
			t.Errorf("deployment %s was not restarted", name)
		}
	}
}

func TestRestartBySelector(t *testing.T) {
	h := newHarness(t,
		deploymentWithLabels("default", "web", 1, map[string]string{"app": "web"}),
		deploymentWithLabels("default", "db", 1, map[string]string{"app": "db"}),
	)

	if err := h.run("restart", "-l", "app=web"); err != nil {
		t.Fatalf("restart -l: %v", err)
	}
	if restartedAtOf(t, h, "default", "web") == "" {
		t.Error("selected deployment web was not restarted")
	}
	if restartedAtOf(t, h, "default", "db") != "" {
		t.Error("non-matching deployment db was restarted")
	}
}

func TestRestartAllDryRunDoesNotPatch(t *testing.T) {
	h := newHarness(t, deployment("default", "web", 1))

	if err := h.run("restart", "--all", "--dry-run"); err != nil {
		t.Fatalf("restart --all --dry-run: %v", err)
	}
	if restartedAtOf(t, h, "default", "web") != "" {
		t.Error("dry-run restarted the deployment")
	}
	if !strings.Contains(h.out.String(), "would be restarted") {
		t.Errorf("unexpected output: %q", h.out.String())
	}
}

func TestRestartClusterWideTypedConfirmation(t *testing.T) {
	t.Run("matching name proceeds", func(t *testing.T) {
		h := newHarness(t, deployment("default", "web", 1), deployment("kube-system", "dns", 1))
		h.app.ContextName = "staging"
		h.app.In = strings.NewReader("staging\n")

		if err := h.run("restart", "--all", "-A"); err != nil {
			t.Fatalf("restart --all -A: %v", err)
		}
		if restartedAtOf(t, h, "default", "web") == "" || restartedAtOf(t, h, "kube-system", "dns") == "" {
			t.Error("cluster-wide restart did not patch every deployment")
		}
	})

	t.Run("wrong name aborts", func(t *testing.T) {
		h := newHarness(t, deployment("default", "web", 1))
		h.app.ContextName = "staging"
		h.app.In = strings.NewReader("nope\n")

		if err := h.run("restart", "--all", "-A"); err == nil {
			t.Fatal("expected a mismatch to abort")
		}
		if restartedAtOf(t, h, "default", "web") != "" {
			t.Error("deployment restarted despite failed confirmation")
		}
	})
}

func TestRestartInteractivePicksDeployment(t *testing.T) {
	forceMenu(t)

	h := newHarness(t, deployment("default", "web", 1), deployment("default", "api", 1))
	h.app.In = strings.NewReader("2\n") // sorted: 1=api, 2=web

	if err := h.run("restart"); err != nil {
		t.Fatalf("restart (interactive): %v", err)
	}
	if restartedAtOf(t, h, "default", "web") == "" {
		t.Error("picked deployment web was not restarted")
	}
	if restartedAtOf(t, h, "default", "api") != "" {
		t.Error("unpicked deployment api was restarted")
	}
}

func TestRestartNameWithAllIsUsageError(t *testing.T) {
	h := newHarness(t, deployment("default", "web", 1))
	if err := h.run("restart", "web", "--all"); err == nil || ExitCode(err) != 2 {
		t.Fatalf("err = %v (exit %d); want usage error", err, ExitCode(err))
	}
}

func TestRestartAllNamespacesWithoutScopeIsUsageError(t *testing.T) {
	h := newHarness(t)
	if err := h.run("restart", "-A"); err == nil || ExitCode(err) != 2 {
		t.Fatalf("err = %v (exit %d); want usage error", err, ExitCode(err))
	}
}

func TestRestartUnknownKind(t *testing.T) {
	h := newHarness(t)
	if err := h.run("restart", "service", "x"); err == nil || ExitCode(err) != 2 {
		t.Fatalf("err = %v (exit %d); want usage error", err, ExitCode(err))
	}
}

func TestNormalizeRestartKind(t *testing.T) {
	cases := map[string]string{
		"pod": "pod", "pods": "pod", "po": "pod",
		"deploy": "deployment", "deployment": "deployment", "deployments": "deployment",
		"svc": "", "": "",
	}
	for in, want := range cases {
		if got := normalizeRestartKind(in); got != want {
			t.Errorf("normalizeRestartKind(%q) = %q; want %q", in, got, want)
		}
	}
}
