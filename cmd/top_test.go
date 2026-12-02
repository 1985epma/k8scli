package cmd

import (
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	metricsv1beta1 "k8s.io/metrics/pkg/apis/metrics/v1beta1"
	metricsfake "k8s.io/metrics/pkg/client/clientset/versioned/fake"
)

// podMetrics builds a PodMetrics with a single container's usage.
func podMetrics(namespace, name, cpu, mem string) *metricsv1beta1.PodMetrics {
	return &metricsv1beta1.PodMetrics{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: namespace},
		Containers: []metricsv1beta1.ContainerMetrics{
			{Name: "app", Usage: corev1.ResourceList{
				corev1.ResourceCPU:    resource.MustParse(cpu),
				corev1.ResourceMemory: resource.MustParse(mem),
			}},
		},
	}
}

// newMetricsClient returns a fake metrics clientset seeded with the given pod
// metrics. The objects are added under the "pods" resource in the metrics
// group, which is where the generated client lists them (NewSimpleClientset's
// default guess uses a different resource name and lists nothing).
func newMetricsClient(t *testing.T, objects ...*metricsv1beta1.PodMetrics) *metricsfake.Clientset {
	t.Helper()
	client := metricsfake.NewSimpleClientset()
	gvr := metricsv1beta1.SchemeGroupVersion.WithResource("pods")
	for _, obj := range objects {
		if err := client.Tracker().Create(gvr, obj, obj.Namespace); err != nil {
			t.Fatalf("seed pod metrics %s/%s: %v", obj.Namespace, obj.Name, err)
		}
	}
	return client
}

func TestTopListsPodUsage(t *testing.T) {
	h := newHarness(t)
	h.app.MetricsClient = newMetricsClient(t,
		podMetrics("default", "web", "250m", "128Mi"),
		podMetrics("default", "api", "1", "512Mi"),
	)

	if err := h.run("top"); err != nil {
		t.Fatalf("top: %v", err)
	}

	out := h.out.String()
	for _, want := range []string{"NAME", "CPU(cores)", "MEMORY(bytes)", "web", "250m", "128Mi", "api", "1000m", "512Mi"} {
		if !strings.Contains(out, want) {
			t.Errorf("top output missing %q\n%s", want, out)
		}
	}

	// Rows are sorted by name: api before web.
	if strings.Index(out, "api") > strings.Index(out, "web") {
		t.Errorf("rows not sorted by name:\n%s", out)
	}
}

func TestTopSumsContainers(t *testing.T) {
	pm := &metricsv1beta1.PodMetrics{
		ObjectMeta: metav1.ObjectMeta{Name: "multi", Namespace: "default"},
		Containers: []metricsv1beta1.ContainerMetrics{
			{Name: "app", Usage: corev1.ResourceList{
				corev1.ResourceCPU:    resource.MustParse("100m"),
				corev1.ResourceMemory: resource.MustParse("64Mi"),
			}},
			{Name: "sidecar", Usage: corev1.ResourceList{
				corev1.ResourceCPU:    resource.MustParse("50m"),
				corev1.ResourceMemory: resource.MustParse("64Mi"),
			}},
		},
	}

	h := newHarness(t)
	h.app.MetricsClient = newMetricsClient(t, pm)

	if err := h.run("top"); err != nil {
		t.Fatalf("top: %v", err)
	}
	if out := h.out.String(); !strings.Contains(out, "150m") || !strings.Contains(out, "128Mi") {
		t.Errorf("container usage not summed:\n%s", out)
	}
}

func TestTopEmptyNamespace(t *testing.T) {
	h := newHarness(t)
	h.app.MetricsClient = newMetricsClient(t)

	if err := h.run("top"); err != nil {
		t.Fatalf("top: %v", err)
	}
	if !strings.Contains(h.errOut.String(), "No pod metrics found") {
		t.Errorf("expected empty notice, got: %q / %q", h.out.String(), h.errOut.String())
	}
}

func nodeMetrics(name, cpu, mem string) *metricsv1beta1.NodeMetrics {
	return &metricsv1beta1.NodeMetrics{
		ObjectMeta: metav1.ObjectMeta{Name: name},
		Usage: corev1.ResourceList{
			corev1.ResourceCPU:    resource.MustParse(cpu),
			corev1.ResourceMemory: resource.MustParse(mem),
		},
	}
}

func TestTopNodes(t *testing.T) {
	h := newHarness(t)
	client := metricsfake.NewSimpleClientset()
	gvr := metricsv1beta1.SchemeGroupVersion.WithResource("nodes")
	for _, n := range []*metricsv1beta1.NodeMetrics{nodeMetrics("node-b", "500m", "1Gi"), nodeMetrics("node-a", "2", "2Gi")} {
		if err := client.Tracker().Create(gvr, n, ""); err != nil {
			t.Fatalf("seed node metrics: %v", err)
		}
	}
	h.app.MetricsClient = client

	if err := h.run("top", "nodes"); err != nil {
		t.Fatalf("top nodes: %v", err)
	}
	out := h.out.String()
	for _, want := range []string{"node-a", "2000m", "node-b", "500m"} {
		if !strings.Contains(out, want) {
			t.Errorf("top nodes missing %q\n%s", want, out)
		}
	}
	if strings.Index(out, "node-a") > strings.Index(out, "node-b") {
		t.Errorf("nodes not sorted by name:\n%s", out)
	}
}

func TestTopJSONOutput(t *testing.T) {
	h := newHarness(t)
	h.app.MetricsClient = newMetricsClient(t, podMetrics("default", "web", "250m", "128Mi"))

	if err := h.run("top", "-o", "json"); err != nil {
		t.Fatalf("top -o json: %v", err)
	}
	if out := h.out.String(); !strings.Contains(out, "\"kind\"") && !strings.Contains(out, "web") {
		t.Errorf("unexpected json output:\n%s", out)
	}
}
