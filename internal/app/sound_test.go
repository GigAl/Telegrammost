package app

import (
	"bytes"
	"encoding/binary"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestAprilSoundAndNormalChoice(t *testing.T) {
	zone := time.FixedZone("local test", 3*3600)
	for _, source := range []string{"builtin", "file", "system"} {
		p := preferences{SoundSource: source}
		for _, day := range []struct {
			month     time.Month
			day, hour int
			want      string
		}{
			{time.March, 31, 23, source}, {time.April, 1, 0, "april"}, {time.April, 1, 23, "april"}, {time.April, 2, 0, source},
		} {
			at := time.Date(2027, day.month, day.day, day.hour, 59, 59, 0, zone)
			if got := notificationAudioKind(p, at, true); got != day.want {
				t.Fatal("wrong incoming sound", at, source, got)
			}
			if got := notificationAudioKind(p, at, false); got != source {
				t.Fatal("preview must use selected sound", got)
			}
		}
	}
}
func TestEmbeddedAudioAndRejectMalformedWave(t *testing.T) {
	for _, data := range [][]byte{incomingAudio, aprilAudio} {
		if err := validateAudio(data); err != nil {
			t.Fatal("embedded WAV invalid", err)
		}
	}
	for _, data := range [][]byte{nil, []byte("not wave"), incomingAudio[:30], append([]byte(nil), incomingAudio...)} {
		if len(data) > 44 {
			binary.LittleEndian.PutUint32(data[16:20], 0xffffffff)
		}
		if validateAudio(data) == nil {
			t.Fatal("malformed WAV accepted")
		}
	}
}
func TestCustomAudioUploadAndPortableSelection(t *testing.T) {
	dir := t.TempDir()
	s := newStorage(dir)
	if err := s.ConfigurePortable(filepath.Join(dir, "telegrammost.json")); err != nil {
		t.Fatal(err)
	}
	a := &app{store: s}
	w := httptest.NewRecorder()
	a.customSound(w, httptest.NewRequest("POST", "/api/sound-file", bytes.NewReader(incomingAudio)))
	if w.Code != 200 {
		t.Fatal("upload failed", w.Code, w.Body.String())
	}
	p := s.Preferences()
	p.SoundSource = "file"
	p.CustomSoundName = "my-sound.wav"
	if err := s.SaveSettings(p); err != nil {
		t.Fatal(err)
	}
	s = newStorage(dir)
	s.ConfigurePortable(filepath.Join(dir, "telegrammost.json"))
	if s.Preferences().SoundSource != "file" || s.Preferences().CustomSoundName != "my-sound.wav" {
		t.Fatal("sound selection lost")
	}
	data, err := readCustomAudio(dir)
	if err != nil || !bytes.Equal(data, incomingAudio) {
		t.Fatal("audio changed on disk", err)
	}
	before, _ := os.ReadFile(filepath.Join(dir, "notification-audio.dat"))
	w = httptest.NewRecorder()
	a.customSound(w, httptest.NewRequest("POST", "/api/sound-file", bytes.NewReader([]byte("invalid"))))
	after, _ := os.ReadFile(filepath.Join(dir, "notification-audio.dat"))
	if w.Code != 400 || !bytes.Equal(before, after) {
		t.Fatal("invalid upload replaced saved sound")
	}
}
