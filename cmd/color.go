package cmd

import (
	"os"

	"golang.org/x/term"
)

// ANSI colours used for the STATUS column.
const (
	colorReset  = "\033[0m"
	colorRed    = "\033[31m"
	colorYellow = "\033[33m"
	colorGreen  = "\033[32m"
)

// colorEnabled reports whether coloured output should be produced: never when
// --no-color (or NO_COLOR) is set, and only when stdout is a real terminal, so
// piped or redirected output stays plain.
func (a *App) colorEnabled() bool {
	if a.NoColor {
		return false
	}
	file, ok := a.Out.(*os.File)
	return ok && term.IsTerminal(int(file.Fd()))
}

// colorStatus wraps a pod STATUS in a colour when colouring is enabled: red for
// failing states, yellow for pending/transient ones, green for Running.
func (a *App) colorStatus(status string) string {
	if !a.colorEnabled() {
		return status
	}
	return statusColor(status) + status + colorReset
}

func statusColor(status string) string {
	switch status {
	case "Running", "Completed", "Succeeded":
		return colorGreen
	case "Pending", "Terminating", "ContainerCreating", "PodInitializing", "NotReady":
		return colorYellow
	default:
		// CrashLoopBackOff, Error, ImagePullBackOff, Init:* and the rest.
		return colorRed
	}
}
