package cmd

import (
	"errors"

	"github.com/spf13/cobra"
)

// ExitCode maps an error returned by Execute to a process exit code:
// 2 for a usage mistake, 1 for any other error, 0 for nil.
func ExitCode(err error) int {
	if err == nil {
		return 0
	}
	var ue usageError
	if errors.As(err, &ue) {
		return 2
	}
	return 1
}

// usageError marks a mistake in how the command was invoked (bad flag, wrong
// number of arguments, unknown context). main() turns it into exit code 2,
// following the common convention: 0 success, 1 runtime error, 2 misuse.
type usageError struct{ err error }

func (e usageError) Error() string { return e.err.Error() }
func (e usageError) Unwrap() error { return e.err }

// usageArgs wraps a positional-argument validator so a validation failure is
// reported as a usageError (exit code 2) instead of a generic error.
func usageArgs(validator cobra.PositionalArgs) cobra.PositionalArgs {
	return func(cmd *cobra.Command, args []string) error {
		if err := validator(cmd, args); err != nil {
			return usageError{err}
		}
		return nil
	}
}

// wrapUsageArgs applies usageArgs to every command in the tree that validates
// its arguments, so argument mistakes exit with code 2 without each command
// having to opt in.
func wrapUsageArgs(cmd *cobra.Command) {
	for _, child := range cmd.Commands() {
		if child.Args != nil {
			child.Args = usageArgs(child.Args)
		}
		wrapUsageArgs(child)
	}
}
