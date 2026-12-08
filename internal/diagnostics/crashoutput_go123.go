//go:build go1.23

package diagnostics

import (
	"os"
	"runtime/debug"
)

func configureCrashOutput(file *os.File) error {
	return debug.SetCrashOutput(file, debug.CrashOptions{})
}
