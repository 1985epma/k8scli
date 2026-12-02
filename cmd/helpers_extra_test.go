package cmd

import (
	"strings"
	"testing"
)

func TestLooksLikeProduction(t *testing.T) {
	cases := map[string]bool{
		"prod":                                 true,
		"prod-main":                            true,
		"production":                           true,
		"eks/prod":                             true,
		"arn:aws:eks:us-east-1:1:cluster/prod": true,
		"prodcluster":                          true,
		"prd":                                  true,
		"my-live-cluster":                      true,
		"reproduction":                         false,
		"staging":                              false,
		"dev":                                  false,
		"minikube":                             false,
		"":                                     false,
	}
	for name, want := range cases {
		if got := looksLikeProduction(name); got != want {
			t.Errorf("looksLikeProduction(%q) = %v; want %v", name, got, want)
		}
	}
}

func TestLooksLikeProductionEnvPattern(t *testing.T) {
	t.Setenv("K8SCLI_PRODUCTION_PATTERNS", "corp-critical, blue-ring")

	if !looksLikeProduction("corp-critical-east") {
		t.Error("expected env pattern to match corp-critical-east")
	}
	if !looksLikeProduction("eu-blue-ring-1") {
		t.Error("expected env pattern to match eu-blue-ring-1")
	}
	if looksLikeProduction("dev-sandbox") {
		t.Error("dev-sandbox should not match any env pattern")
	}
}

func TestFormatMemoryRounds(t *testing.T) {
	cases := []struct {
		bytes int64
		want  string
	}{
		{0, "0Mi"},
		{128 * 1024 * 1024, "128Mi"},
		{614400, "1Mi"},                  // ~0.6Mi rounds up instead of truncating to 0
		{1024*1024 + 1024*1024/2, "2Mi"}, // 1.5Mi rounds to 2
		{1024 * 1024 * 1024, "1024Mi"},   // 1Gi
	}
	for _, c := range cases {
		if got := formatMemory(c.bytes); got != c.want {
			t.Errorf("formatMemory(%d) = %q; want %q", c.bytes, got, c.want)
		}
	}
}

func TestRejectNameFormatPerCommand(t *testing.T) {
	cases := map[string][]string{
		"cluster": {"cluster", "-o", "name"},
		"events":  {"events", "-o", "name"},
		"top":     {"top", "-o", "name"},
		"nodes":   {"top", "nodes", "-o", "name"},
	}
	for wantCmd, args := range cases {
		h := newHarness(t)
		h.app.MetricsClient = newMetricsClient(t)
		err := h.run(args...)
		if err == nil {
			t.Errorf("%v: expected an error for -o name", args)
			continue
		}
		if !strings.Contains(err.Error(), "not supported by "+wantCmd) {
			t.Errorf("%v: error = %q; want it to name command %q", args, err, wantCmd)
		}
	}
}

func TestEventsAllNamespaces(t *testing.T) {
	h := newHarness(t,
		event("default", "e1", "Normal", "Started", "started app", "web", 1),
		event("kube-system", "e2", "Warning", "BackOff", "crash loop", "dns", 2),
	)

	if err := h.run("events", "-A"); err != nil {
		t.Fatalf("events -A: %v", err)
	}
	out := h.out.String()
	for _, want := range []string{"NAMESPACE", "default", "kube-system", "Started", "BackOff"} {
		if !strings.Contains(out, want) {
			t.Errorf("events -A missing %q\n%s", want, out)
		}
	}
}

func TestTopAllNamespaces(t *testing.T) {
	h := newHarness(t)
	h.app.MetricsClient = newMetricsClient(t,
		podMetrics("default", "web", "250m", "128Mi"),
		podMetrics("kube-system", "dns", "10m", "32Mi"),
	)

	if err := h.run("top", "-A"); err != nil {
		t.Fatalf("top -A: %v", err)
	}
	out := h.out.String()
	for _, want := range []string{"NAMESPACE", "default", "kube-system", "web", "dns"} {
		if !strings.Contains(out, want) {
			t.Errorf("top -A missing %q\n%s", want, out)
		}
	}
}

func TestScaleProductionViaEnvPattern(t *testing.T) {
	t.Setenv("K8SCLI_PRODUCTION_PATTERNS", "corp-blue")

	h := newHarness(t, deployment("default", "web", 1))
	h.app.ContextName = "corp-blue-east"
	h.app.In = strings.NewReader("n\n")

	if err := h.run("scale", "web", "4"); err == nil {
		t.Fatal("scale succeeded without confirmation on env-matched prod context")
	}
	if got := replicasOf(t, h.client, "default", "web"); got != 1 {
		t.Errorf("replicas changed to %d despite refusal", got)
	}
}
