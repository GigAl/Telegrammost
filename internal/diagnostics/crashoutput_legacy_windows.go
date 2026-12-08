//go:build !go1.23

package diagnostics

import (
	"fmt"
	"os"

	win "telegrammost/internal/platform/windows"
)

func configureCrashOutput(file *os.File) error {
	if file == nil {
		return nil
	}
	if win.Call(win.Kernel32, "SetStdHandle", ^uintptr(11), file.Fd()) == 0 {
		return fmt.Errorf("SetStdHandle failed")
	}
	os.Stderr = file
	return nil
}
