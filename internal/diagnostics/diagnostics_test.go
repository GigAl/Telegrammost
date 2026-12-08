package diagnostics

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestCrashLogChild(t *testing.T) {
	if os.Getenv("TELEGRAMMOST_CRASH_SELFTEST") != "1" {
		return
	}
	d, err := startDiagnostics(os.Getenv("TELEGRAMMOST_CRASH_DIR"))
	if err != nil {
		panic(err)
	}
	defer d.finish(false)
	panic("diagnostic self-test")
}
func TestRuntimeCrashIsRecorded(t *testing.T) {
	dir := t.TempDir()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	command := exec.Command(exe, "-test.run=^TestCrashLogChild$")
	command.Env = append(os.Environ(), "TELEGRAMMOST_CRASH_SELFTEST=1", "TELEGRAMMOST_CRASH_DIR="+dir)
	if err = command.Run(); err == nil {
		t.Fatal("self-test must terminate with panic")
	}
	data, err := os.ReadFile(filepath.Join(dir, "logs", "runtime-crash.log"))
	if err != nil || !strings.Contains(string(data), "diagnostic self-test") {
		t.Fatalf("panic stack was not saved: %v", err)
	}
	var state runState
	data, err = os.ReadFile(filepath.Join(dir, "logs", "run-state.json"))
	if err != nil || json.Unmarshal(data, &state) != nil || state.Clean {
		t.Fatal("panic marked as clean shutdown")
	}
	d, err := startDiagnostics(dir)
	if err != nil {
		t.Fatal(err)
	}
	d.finish(true)
	data, _ = os.ReadFile(filepath.Join(dir, "logs", "app.log"))
	if !strings.Contains(string(data), "previous run did not record a clean exit") {
		t.Fatal("previous unclean run not detected")
	}
	data, _ = os.ReadFile(filepath.Join(dir, "logs", "run-state.json"))
	json.Unmarshal(data, &state)
	if !state.Clean {
		t.Fatal("normal shutdown not recorded")
	}
}
func TestDiagnosticRotationPreservesPreviousLog(t *testing.T) {
	dir := t.TempDir()
	f, err := diagnosticFile(dir, "app.log", 16)
	if err != nil {
		t.Fatal(err)
	}
	f.WriteString(strings.Repeat("x", 32))
	f.Close()
	f, err = diagnosticFile(dir, "app.log", 16)
	if err != nil {
		t.Fatal(err)
	}
	f.Close()
	data, err := os.ReadFile(filepath.Join(dir, "app.log.previous"))
	if err != nil || len(data) != 32 {
		t.Fatal("previous log was lost")
	}
}
