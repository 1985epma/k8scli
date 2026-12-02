package cmd

import (
	"bytes"
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/watch"
	k8stesting "k8s.io/client-go/testing"
)

// syncBuffer is a bytes.Buffer safe for the watch goroutine to write while the
// test reads it.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func podWithRV(namespace, name, rv string) *corev1.Pod {
	pod := runningPod(namespace, name)
	pod.ResourceVersion = rv
	return pod
}

func TestStreamPodEventsReturnsLatestResourceVersion(t *testing.T) {
	events := make(chan watch.Event, 2)
	events <- watch.Event{Type: watch.Added, Object: podWithRV("default", "a", "10")}
	events <- watch.Event{Type: watch.Modified, Object: podWithRV("default", "a", "11")}
	close(events)

	app := &App{Out: &bytes.Buffer{}}
	rv := app.streamPodEvents(context.Background(), events, false, "1")
	if rv != "11" {
		t.Fatalf("resourceVersion = %q; want 11", rv)
	}
}

func TestStreamPodEventsResetsResourceVersionOnError(t *testing.T) {
	events := make(chan watch.Event, 1)
	events <- watch.Event{Type: watch.Error, Object: &metav1.Status{}}
	close(events)

	app := &App{Out: &bytes.Buffer{}}
	if rv := app.streamPodEvents(context.Background(), events, false, "99"); rv != "" {
		t.Fatalf("resourceVersion = %q; want reset to empty", rv)
	}
}

func TestStreamPodEventsStopsOnContextCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	app := &App{Out: &bytes.Buffer{}}
	// A never-closed channel: the function must return because ctx is done.
	if rv := app.streamPodEvents(ctx, make(chan watch.Event), false, "42"); rv != "42" {
		t.Fatalf("resourceVersion = %q; want 42", rv)
	}
}

// TestWatchPodsReconnects proves a closed stream is re-established so a long
// watch keeps running after the server ends its watch.
func TestWatchPodsReconnects(t *testing.T) {
	restore := watchRetryBackoff
	watchRetryBackoff = time.Millisecond
	defer func() { watchRetryBackoff = restore }()

	h := newHarness(t)
	out := &syncBuffer{}
	h.app.Out = out

	first := watch.NewFake()
	second := watch.NewFake()
	queued := []watch.Interface{first, second}

	calls := make(chan struct{}, 8)
	var mu sync.Mutex
	index := 0
	h.client.PrependWatchReactor("pods", func(_ k8stesting.Action) (bool, watch.Interface, error) {
		mu.Lock()
		i := index
		index++
		mu.Unlock()
		calls <- struct{}{}
		if i < len(queued) {
			return true, queued[i], nil
		}
		return true, watch.NewFake(), nil // keep later reconnects open
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	root := NewRootCmd(h.app)
	root.SetArgs([]string{"pods", "-w"})

	done := make(chan error, 1)
	go func() { done <- root.ExecuteContext(ctx) }()

	waitCall(t, calls) // first Watch
	first.Add(runningPod("default", "alpha"))
	waitFor(t, out, "alpha")
	first.Stop() // close the stream -> forces a reconnect

	waitCall(t, calls) // second Watch (the reconnect)
	second.Add(runningPod("default", "bravo"))
	waitFor(t, out, "bravo")

	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("watch returned error: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("watch did not stop after cancel")
	}
}

func waitCall(t *testing.T, calls <-chan struct{}) {
	t.Helper()
	select {
	case <-calls:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for a Watch call")
	}
}

func waitFor(t *testing.T, out *syncBuffer, want string) {
	t.Helper()
	deadline := time.After(2 * time.Second)
	for {
		if strings.Contains(out.String(), want) {
			return
		}
		select {
		case <-deadline:
			t.Fatalf("timed out waiting for %q in output:\n%s", want, out.String())
		case <-time.After(5 * time.Millisecond):
		}
	}
}
