package desktop

import (
	"fmt"
	"time"
	"unsafe"
)

func appendQuietMenu(parent uintptr, title string, base uintptr, enabled bool, until int64, now time.Time) {
	menu := call(user32, "CreatePopupMenu")
	labels := []string{"Включить сейчас", "Отключить на 10 минут", "Отключить на 1 час", "Отключить на 4 часа", "Отключить на 8 часов", "Отключить навсегда"}
	for i, label := range labels {
		if i == 1 {
			call(user32, "AppendMenuW", menu, 0x800, 0, 0)
		}
		flags := uintptr(0)
		if i == 0 && enabled && !muted(until, now) || i == 5 && (!enabled || until == -1) {
			flags = 8
		}
		call(user32, "AppendMenuW", menu, flags, base+uintptr(i), uintptr(unsafe.Pointer(wide(label))))
	}
	call(user32, "AppendMenuW", parent, 0x10, menu, uintptr(unsafe.Pointer(wide(title))))
}

func (d *desktop) handleQuietCommand(id uintptr, now time.Time) (bool, error) {
	var kind string
	var index uintptr
	switch {
	case id >= 100 && id < 106:
		kind = "sound"
		index = id - 100
	case id >= 200 && id < 206:
		kind = "notifications"
		index = id - 200
	default:
		return false, nil
	}
	if d.store == nil {
		return true, fmt.Errorf("Хранилище настроек недоступно")
	}
	_, err := d.store.SetQuiet(kind, quietDurations[index], now)
	return true, err
}

func (d *desktop) filterNotices(list []notice, now time.Time) []notice {
	if d.store == nil {
		return list
	}
	filtered := make([]notice, 0, len(list))
	for _, item := range list {
		if item.channel != "" {
			enabled, sound := d.store.NotificationPolicy(item.identity, item.channel, now)
			if !enabled {
				continue
			}
			item.sound = item.sound && sound
		}
		filtered = append(filtered, item)
	}
	return filtered
}
