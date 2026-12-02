package cmd

import (
	"errors"
	"fmt"
	"testing"
)

func TestExitCode(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want int
	}{
		{"nil", nil, 0},
		{"generic", errors.New("boom"), 1},
		{"usage", usageError{errors.New("bad flag")}, 2},
		{"wrapped usage", fmt.Errorf("context: %w", usageError{errors.New("x")}), 2},
	}
	for _, tc := range cases {
		if got := ExitCode(tc.err); got != tc.want {
			t.Errorf("%s: ExitCode = %d; want %d", tc.name, got, tc.want)
		}
	}
}

func TestUsageErrorFromWrongArgCount(t *testing.T) {
	h := newHarness(t)

	err := h.run("use") // requires exactly one argument
	if ExitCode(err) != 2 {
		t.Errorf("missing argument should exit 2, got %d (err=%v)", ExitCode(err), err)
	}
}

func TestUsageErrorFromUnknownFlag(t *testing.T) {
	h := newHarness(t)

	err := h.run("pods", "--definitely-not-a-flag")
	if ExitCode(err) != 2 {
		t.Errorf("unknown flag should exit 2, got %d (err=%v)", ExitCode(err), err)
	}
}
