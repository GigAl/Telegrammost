package desktop

import (
	win "telegrammost/internal/platform/windows"
	"telegrammost/internal/state"
)

func newStorage(dir string) *state.Repository { return state.New(dir, win.Protector{}) }
