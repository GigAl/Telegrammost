package desktop

import (
	"log"
	"runtime"
	"sync"
	"syscall"
	"time"
	"unsafe"

	bundled "telegrammost/internal/assets"
)

var incomingAudio = bundled.IncomingAudio

var aprilAudio = bundled.AprilAudio

var audioBusy sync.Mutex

var winmm = syscall.NewLazyDLL("winmm.dll")

func (d *desktop) playNotificationSound(incoming bool) {
	// Avoid overlapping sounds and an unbounded queue when many messages arrive.
	if !audioBusy.TryLock() {
		return
	}
	defer audioBusy.Unlock()
	p := preferences{}
	if d.store != nil {
		p = d.store.Preferences()
	}
	kind := notificationAudioKind(p, time.Now(), incoming)
	if kind == "system" {
		call(user32, "MessageBeep", 0x40)
		return
	}
	data := incomingAudio
	if kind == "april" {
		data = aprilAudio
	}
	if kind == "file" && d.store != nil {
		loaded, err := d.store.ReadCustomAudio()
		if err == nil {
			data = loaded
		} else {
			log.Print("custom notification audio unavailable; using built-in")
		}
	}
	// SND_MEMORY | SND_NODEFAULT | SND_SYNC. Keep backing bytes alive until return.
	if call(winmm, "PlaySoundW", uintptr(unsafe.Pointer(&data[0])), 0, 4|2) == 0 {
		log.Print("notification audio playback failed")
	}
	runtime.KeepAlive(data)
}
