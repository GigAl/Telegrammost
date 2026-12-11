package app

import (
	"sync"

	bundled "telegrammost/internal/assets"
	"telegrammost/internal/domain"
)

type notice struct {
	title, body               string
	sound                     bool
	identity, channel, postID string
	avatar                    []byte
}
type desktop struct {
	mu      sync.Mutex
	notices []notice
	store   *storage
	unread  bool
}

func (d *desktop) SetUnread(value bool) { d.mu.Lock(); d.unread = value; d.mu.Unlock() }

func (d *desktop) Run(bool)           {}
func (d *desktop) Command(uint32)     {}
func (d *desktop) IsForeground() bool { return false }
func (d *desktop) Notify(title, body string, sound bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.notices = append(d.notices, notice{title: title, body: body, sound: sound})
}
func (d *desktop) NotifyIncoming(title, body string, sound bool, identity, channel, postID string, avatar ...[]byte) {
	d.mu.Lock()
	defer d.mu.Unlock()
	var picture []byte
	if len(avatar) > 0 {
		picture = append([]byte(nil), avatar[0]...)
	}
	d.notices = append(d.notices, notice{title: title, body: body, sound: sound, identity: identity, channel: channel, postID: postID, avatar: picture})
}
func (d *desktop) PendingTarget(string, string) domain.NoticeTarget { return domain.NoticeTarget{} }
func (d *desktop) AcknowledgeNotice(uint64, string, string)         {}

var incomingAudio = bundled.IncomingAudio
var aprilAudio = bundled.AprilAudio

func readCustomAudio(dir string) ([]byte, error) { return newStorage(dir).ReadCustomAudio() }
