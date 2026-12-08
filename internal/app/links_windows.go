package app

import "fmt"

func (a *app) openExternalLink(link string) {
	report := func(err error) {
		if err != nil {
			a.live.publish(liveEvent{Type: "external_link_result", Data: map[string]any{"ok": false, "message": "Не удалось открыть ссылку в браузере. Попробуйте ещё раз или скопируйте адрес."}})
		}
	}
	if a.linkOpener == nil {
		report(fmt.Errorf("opener unavailable"))
		return
	}
	report(a.linkOpener.Enqueue(link))
}
