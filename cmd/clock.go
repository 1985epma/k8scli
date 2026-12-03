package cmd

import (
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// now returns the current time. Test seam: a package var reassigned only in
// tests (see CONTRIBUTING.md) to make ages deterministic; production never
// changes it.
var now = time.Now

func timeSince(t metav1.Time) time.Duration {
	if t.IsZero() {
		return 0
	}
	return now().Sub(t.Time)
}
