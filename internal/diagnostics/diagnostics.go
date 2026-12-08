package diagnostics

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"time"
)

type runState struct {
	PID     int    `json:"pid"`
	Started string `json:"started"`
	Clean   bool   `json:"clean_exit"`
}

type diagnostics struct {
	dir              string
	appLog, crashLog *os.File
	previous         io.Writer
	state            runState
}

func diagnosticFile(dir, name string, limit int64) (*os.File, error) {
	path := filepath.Join(dir, name)
	if info, err := os.Stat(path); err == nil && info.Size() > limit {
		// Fixed application-owned files; never enumerate or remove user documents.
		previous := path + ".previous"
		if err = os.Remove(previous); err != nil && !os.IsNotExist(err) {
			return nil, err
		}
		if err = os.Rename(path, previous); err != nil {
			return nil, err
		}
	}
	return os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
}

func startDiagnostics(profile string) (*diagnostics, error) {
	dir := filepath.Join(profile, "logs")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	appLog, err := diagnosticFile(dir, "app.log", 1<<20)
	if err != nil {
		return nil, err
	}
	crashLog, err := diagnosticFile(dir, "runtime-crash.log", 4<<20)
	if err != nil {
		appLog.Close()
		return nil, err
	}
	d := &diagnostics{dir: dir, appLog: appLog, crashLog: crashLog, previous: log.Writer(), state: runState{PID: os.Getpid(), Started: time.Now().Format(time.RFC3339)}}
	log.SetOutput(appLog)
	log.SetFlags(log.Ldate | log.Ltime | log.Lmicroseconds)
	var previous runState
	if data, err := os.ReadFile(filepath.Join(dir, "run-state.json")); err == nil && json.Unmarshal(data, &previous) == nil && !previous.Clean {
		log.Printf("previous run did not record a clean exit pid=%d started=%s", previous.PID, previous.Started)
	}
	log.Printf("start pid=%d executable=%s go=%s", d.state.PID, filepath.Base(os.Args[0]), runtime.Version())
	if err = configureCrashOutput(crashLog); err != nil {
		log.Printf("runtime crash logging unavailable: %v", err)
	}
	debug.SetTraceback("all")
	if err = d.writeState(); err != nil {
		log.Printf("run state unavailable: %v", err)
	}
	return d, nil
}

func (d *diagnostics) writeState() error {
	data, err := json.Marshal(d.state)
	if err != nil {
		return err
	}
	temp := filepath.Join(d.dir, fmt.Sprintf("run-state-%d.tmp", d.state.PID))
	if err = os.WriteFile(temp, data, 0600); err != nil {
		return err
	}
	defer os.Remove(temp)
	return os.Rename(temp, filepath.Join(d.dir, "run-state.json"))
}

func (d *diagnostics) finish(clean bool) {
	if d == nil {
		return
	}
	d.state.Clean = clean
	log.Printf("stop pid=%d clean=%t", d.state.PID, clean)
	_ = d.writeState()
	if clean {
		_ = configureCrashOutput(nil)
		d.crashLog.Close()
	}
	log.SetOutput(d.previous)
	d.appLog.Close()
}
