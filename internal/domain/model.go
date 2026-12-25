package domain

import (
	"encoding/binary"
	"fmt"
	"regexp"
	"time"
)

type Preferences struct {
	SoundSource             string `json:"sound_source"`
	CustomSoundName         string `json:"custom_sound_name,omitempty"`
	DayBackground           string `json:"day_background"`
	NightBackground         string `json:"night_background"`
	Theme                   string `json:"theme"`
	ChatRowHeight           int    `json:"chat_row_height"`
	FontSize                int    `json:"font_size"`
	Notifications           bool   `json:"notifications"`
	Sound                   bool   `json:"sound"`
	AutoLogin               bool   `json:"auto_login"`
	MinimizeToTaskbar       bool   `json:"minimize_to_taskbar"`
	Autostart               bool   `json:"autostart"`
	NotificationsMutedUntil int64  `json:"notifications_muted_until"`
	SoundMutedUntil         int64  `json:"sound_muted_until"`
}

type SavedSession struct {
	Server string `json:"server"`
	Token  string `json:"token"`
	UserID string `json:"user_id"`
}

type UIState struct {
	TeamID    string `json:"team_id"`
	ChannelID string `json:"channel_id"`
	Filter    string `json:"filter"`
	View      string `json:"view"`
}

type ChatListPreferences struct {
	Pinned  []string          `json:"pinned"`
	Hidden  []string          `json:"hidden"`
	Folders map[string]string `json:"folders,omitempty"`
}

type Channel struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	DisplayName string `json:"display_name"`
	Type        string `json:"type"`
	LastPost    int64  `json:"last_post_at"`
	Deleted     int64  `json:"delete_at"`
}

type Post struct {
	ID        string `json:"id"`
	ChannelID string `json:"channel_id"`
	UserID    string `json:"user_id"`
	Message   string `json:"message"`
	Type      string `json:"type"`
	Created   int64  `json:"create_at"`
	Deleted   int64  `json:"delete_at"`
}

func ValidUIState(v UIState) bool {
	return (v.TeamID == "" || ChannelIDPattern.MatchString(v.TeamID)) &&
		(v.ChannelID == "" || ChannelIDPattern.MatchString(v.ChannelID)) &&
		(v.Filter == "all" || v.Filter == "direct") &&
		(v.View == "all" || v.View == "unread" || v.View == "favorites")
}

var QuietDurations = []time.Duration{0, 10 * time.Minute, time.Hour, 4 * time.Hour, 8 * time.Hour, -1}

func Muted(until int64, now time.Time) bool { return until == -1 || until > now.UnixMilli() }

func QuietLabel(enabled bool, until int64, now time.Time) string {
	if !enabled || until == -1 {
		return "выключены бессрочно"
	}
	if Muted(until, now) {
		return "выключены до " + time.UnixMilli(until).Local().Format("02.01 15:04")
	}
	return "включены"
}

// Local calendar dates, inclusive endpoints; winter spans the year boundary.
func SeasonalLogo(now time.Time) string {
	day := int(now.Month())*100 + now.Day()
	switch {
	case day >= 1215 || day <= 120:
		return "winter"
	case day >= 219 && day <= 225:
		return "february"
	case day >= 304 && day <= 310:
		return "march"
	case day >= 428 && day <= 503:
		return "may"
	default:
		return "default"
	}
}

func NotificationAudioKind(p Preferences, now time.Time, incoming bool) string {
	if incoming && now.Month() == time.April && now.Day() == 1 {
		return "april"
	}
	if p.SoundSource == "system" || p.SoundSource == "file" {
		return p.SoundSource
	}
	return "builtin"
}

// Accept short uncompressed PCM WAV only; never invoke a shell or external codec.
func ValidateAudio(data []byte) error {
	if len(data) < 44 || len(data) > MaxAudioBytes || string(data[:4]) != "RIFF" || string(data[8:12]) != "WAVE" {
		return fmt.Errorf("Выберите WAV PCM размером до 2 МБ")
	}
	end := int(binary.LittleEndian.Uint32(data[4:8])) + 8
	if end > len(data) || end < 12 {
		return fmt.Errorf("Повреждённый WAV")
	}
	var rate, bytesPerSecond uint32
	var align uint16
	formatOK := false
	frames := 0
	for offset := 12; offset+8 <= end; {
		size := int(binary.LittleEndian.Uint32(data[offset+4 : offset+8]))
		start := offset + 8
		if size > end-start {
			return fmt.Errorf("Повреждённый WAV")
		}
		chunk := data[start : start+size]
		switch string(data[offset : offset+4]) {
		case "fmt ":
			if size < 16 {
				return fmt.Errorf("Повреждённый WAV")
			}
			tag := binary.LittleEndian.Uint16(chunk)
			channels := binary.LittleEndian.Uint16(chunk[2:])
			rate = binary.LittleEndian.Uint32(chunk[4:])
			bytesPerSecond = binary.LittleEndian.Uint32(chunk[8:])
			align = binary.LittleEndian.Uint16(chunk[12:])
			bits := binary.LittleEndian.Uint16(chunk[14:])
			formatOK = tag == 1 && (channels == 1 || channels == 2) && (bits == 8 || bits == 16) && rate >= 8000 && rate <= 96000 && align == channels*bits/8 && bytesPerSecond == rate*uint32(align)
		case "data":
			frames += size
		}
		offset = start + size + (size & 1)
	}
	if !formatOK || frames == 0 || align == 0 || frames%int(align) != 0 || uint64(frames) > uint64(bytesPerSecond)*10 {
		return fmt.Errorf("Нужен WAV PCM 8/16 бит, моно/стерео, до 10 секунд")
	}
	return nil
}

var ChannelIDPattern = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,100}$`)

const MaxAudioBytes = 2 << 20

type SecretProtector interface {
	Protect([]byte) ([]byte, error)
	Unprotect([]byte) ([]byte, error)
}
