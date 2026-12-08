package desktop

import (
	"os"
	"testing"
	"time"
)

func TestNativeQuietMenuCommands(t *testing.T) {
	now := time.Now()
	dir := t.TempDir()
	// Windows can briefly retain delete-pending files after repeated atomic renames.
	// Retry only cleanup; all assertions and repository errors still fail normally.
	t.Cleanup(func() {
		var err error
		for attempt := 0; attempt < 50; attempt++ {
			if err = os.RemoveAll(dir); err == nil {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Errorf("temporary directory cleanup: %v", err)
	})
	d := &desktop{store: newStorage(dir)}
	for _, base := range []uintptr{100, 200} {
		for index, duration := range quietDurations {
			handled, err := d.handleQuietCommand(base+uintptr(index), now)
			if !handled || err != nil {
				t.Fatal("command failed", err)
			}
			p := d.store.Preferences()
			until := p.SoundMutedUntil
			if base == 200 {
				until = p.NotificationsMutedUntil
			}
			want := int64(0)
			if duration < 0 {
				want = -1
			} else if duration > 0 {
				want = now.Add(duration).UnixMilli()
			}
			if until != want {
				t.Fatal("wrong tray command duration", base, index, until, want)
			}
		}
	}
	menu := d.buildTrayMenu(now)
	defer call(user32, "DestroyMenu", menu)
	if call(user32, "GetMenuItemCount", menu) != 6 {
		t.Fatal("missing tray submenus")
	}
	for i, base := range []uintptr{100, 200} {
		sub := call(user32, "GetSubMenu", menu, uintptr(i+2))
		if sub == 0 || call(user32, "GetMenuItemCount", sub) != 7 {
			t.Fatal("missing pause choices")
		}
		if call(user32, "GetMenuItemID", sub, 0) != base || call(user32, "GetMenuItemID", sub, 6) != base+5 {
			t.Fatal("wrong native command mapping")
		}
	}
}
func TestQueuedNoticesRespectCurrentPolicy(t *testing.T) {
	now := time.Now()
	s := newStorage(t.TempDir())
	s.SetQuiet("sound", time.Hour, now)
	d := &desktop{store: s}
	items := []notice{{title: "incoming", sound: true, identity: "account", channel: "room"}}
	got := d.filterNotices(items, now)
	if len(got) != 1 || got[0].sound {
		t.Fatal("queued sound ignored pause")
	}
	s.SetQuiet("notifications", 10*time.Minute, now)
	if len(d.filterNotices(items, now)) != 0 {
		t.Fatal("queued popup ignored pause")
	}
	if len(d.filterNotices(items, now.Add(10*time.Minute))) != 1 {
		t.Fatal("popup did not resume after pause")
	}
}
