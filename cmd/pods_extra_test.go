package cmd

import (
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	k8stesting "k8s.io/client-go/testing"
)

func TestPodsSelectorReachesAPI(t *testing.T) {
	h := newHarness(t, runningPod("default", "api-1"))

	var gotSelector string
	h.client.PrependReactor("list", "pods", func(action k8stesting.Action) (bool, runtime.Object, error) {
		gotSelector = action.(k8stesting.ListAction).GetListRestrictions().Labels.String()
		return false, nil, nil
	})

	if err := h.run("pods", "-l", "app=web"); err != nil {
		t.Fatalf("pods -l: %v", err)
	}
	if gotSelector != "app=web" {
		t.Errorf("label selector = %q; want app=web", gotSelector)
	}
}

func TestPodsOutputName(t *testing.T) {
	h := newHarness(t, runningPod("default", "api-1"))

	if err := h.run("pods", "-o", "name"); err != nil {
		t.Fatalf("pods -o name: %v", err)
	}
	if got := strings.TrimSpace(h.out.String()); got != "pod/api-1" {
		t.Errorf("pods -o name = %q; want pod/api-1", got)
	}
}

func TestPodsQuietSuppressesNotice(t *testing.T) {
	h := newHarness(t)

	if err := h.run("pods", "-q", "-n", "empty"); err != nil {
		t.Fatalf("pods -q: %v", err)
	}
	if h.errOut.Len() != 0 {
		t.Errorf("--quiet should suppress the stderr notice, got %q", h.errOut.String())
	}
}

func TestSortPods(t *testing.T) {
	pod := func(name string, ageHours, restarts int32) corev1.Pod {
		return corev1.Pod{
			ObjectMeta: metav1.ObjectMeta{
				Name:              name,
				CreationTimestamp: metav1.NewTime(fixedNow.Add(-time.Duration(ageHours) * time.Hour)),
			},
			Status: corev1.PodStatus{
				ContainerStatuses: []corev1.ContainerStatus{{RestartCount: restarts}},
			},
		}
	}

	names := func(pods []corev1.Pod) []string {
		out := make([]string, len(pods))
		for i := range pods {
			out[i] = pods[i].Name
		}
		return out
	}

	t.Run("name", func(t *testing.T) {
		pods := []corev1.Pod{pod("c", 1, 0), pod("a", 2, 0), pod("b", 3, 0)}
		if err := sortPods(pods, "name"); err != nil {
			t.Fatal(err)
		}
		if got := strings.Join(names(pods), ","); got != "a,b,c" {
			t.Errorf("name sort = %s", got)
		}
	})

	t.Run("age oldest first", func(t *testing.T) {
		pods := []corev1.Pod{pod("young", 1, 0), pod("old", 5, 0), pod("mid", 3, 0)}
		if err := sortPods(pods, "age"); err != nil {
			t.Fatal(err)
		}
		if got := strings.Join(names(pods), ","); got != "old,mid,young" {
			t.Errorf("age sort = %s", got)
		}
	})

	t.Run("restarts most first", func(t *testing.T) {
		pods := []corev1.Pod{pod("low", 1, 1), pod("high", 1, 9), pod("mid", 1, 4)}
		if err := sortPods(pods, "restarts"); err != nil {
			t.Fatal(err)
		}
		if got := strings.Join(names(pods), ","); got != "high,mid,low" {
			t.Errorf("restarts sort = %s", got)
		}
	})

	t.Run("invalid", func(t *testing.T) {
		if err := sortPods(nil, "bogus"); err == nil {
			t.Error("expected an error for an invalid sort key")
		}
	})
}
