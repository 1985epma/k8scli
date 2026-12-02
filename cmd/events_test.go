package cmd

import (
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func event(namespace, name, eventType, reason, message, object string, ageMinutes int) *corev1.Event {
	return &corev1.Event{
		ObjectMeta:     metav1.ObjectMeta{Name: name, Namespace: namespace},
		InvolvedObject: corev1.ObjectReference{Kind: "Pod", Name: object},
		Type:           eventType,
		Reason:         reason,
		Message:        message,
		LastTimestamp:  metav1.NewTime(fixedNow.Add(-time.Duration(ageMinutes) * time.Minute)),
	}
}

func TestEventsTable(t *testing.T) {
	h := newHarness(t,
		event("default", "e-new", "Warning", "BackOff", "Back-off restarting", "api-1", 1),
		event("default", "e-old", "Normal", "Scheduled", "Successfully assigned", "api-2", 30),
	)

	if err := h.run("events"); err != nil {
		t.Fatalf("events: %v", err)
	}
	out := h.out.String()
	for _, want := range []string{"LAST SEEN", "TYPE", "REASON", "OBJECT", "BackOff", "Scheduled", "Pod/api-1"} {
		if !strings.Contains(out, want) {
			t.Errorf("events output missing %q\n%s", want, out)
		}
	}
	// Oldest first: Scheduled (30m) should come before BackOff (1m).
	if strings.Index(out, "Scheduled") > strings.Index(out, "BackOff") {
		t.Errorf("events not sorted oldest first:\n%s", out)
	}
}

func TestEventsEmpty(t *testing.T) {
	h := newHarness(t)

	if err := h.run("events", "-n", "quiet-ns"); err != nil {
		t.Fatalf("events: %v", err)
	}
	if h.out.Len() != 0 {
		t.Errorf("stdout should be empty, got %q", h.out.String())
	}
	if !strings.Contains(h.errOut.String(), `No events found in namespace "quiet-ns"`) {
		t.Errorf("stderr = %q", h.errOut.String())
	}
}

func TestEventsJSON(t *testing.T) {
	h := newHarness(t, event("default", "e1", "Normal", "Pulled", "pulled image", "api-1", 5))

	if err := h.run("events", "-o", "json"); err != nil {
		t.Fatalf("events -o json: %v", err)
	}
	if out := h.out.String(); !strings.Contains(out, "EventList") || !strings.Contains(out, "Pulled") {
		t.Errorf("unexpected json:\n%s", out)
	}
}
