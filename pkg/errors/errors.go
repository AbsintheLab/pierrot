// Package errors holds Pierrot's error messages, in English, so the wording
// can be read and fixed in one place instead of across the code that fails.
// That includes the compiler's diagnostics and build warnings: they are built
// here as errors, and the compiler keeps only their text. Each function builds
// one kind of failure from the values that explain it; the Err variables are
// the few failures callers check for with Is. The name shadows the standard
// library on purpose: Is is re-exported, so a file that imports this package
// does not need the other one.
package errors

import (
	stderrors "errors"
	"fmt"
)

var (
	ErrNoSettings      = stderrors.New("no settings file found")
	ErrSaveUnsupported = stderrors.New("this settings format is not edited automatically, only JSON and YAML are")
	ErrInterrupted     = stderrors.New("interrupted before the work finished")

	// ErrNotFound is a 404 from the npm registry or GitHub, which callers turn
	// into a message about the missing package.
	ErrNotFound = stderrors.New("the server answered 404 Not Found")
)

func Is(err, target error) bool { return stderrors.Is(err, target) }

func size(n int64) string {
	switch {
	case n >= 1<<20 && n%(1<<20) == 0:
		return fmt.Sprintf("%d MB", n>>20)
	case n >= 1<<10 && n%(1<<10) == 0:
		return fmt.Sprintf("%d KB", n>>10)
	}
	return fmt.Sprintf("%d bytes", n)
}
