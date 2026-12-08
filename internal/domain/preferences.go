package domain

import "fmt"

func DefaultPreferences() Preferences {
	return Preferences{Notifications: true, Sound: true, AutoLogin: true, ChatRowHeight: 56, FontSize: 14, Theme: "light", SoundSource: "builtin"}
}
func NormalizeLegacyPreferences(p Preferences) Preferences {
	if p.ChatRowHeight < 48 || p.ChatRowHeight > 88 {
		p.ChatRowHeight = 56
	}
	if p.FontSize < 12 || p.FontSize > 20 {
		p.FontSize = 14
	}
	if p.Theme != "dark" {
		p.Theme = "light"
	}
	if p.SoundSource != "system" && p.SoundSource != "file" {
		p.SoundSource = "builtin"
	}
	return p
}
func ValidatePreferences(p Preferences) error {
	if p.SoundSource != "builtin" && p.SoundSource != "system" && p.SoundSource != "file" {
		return fmt.Errorf("invalid sound source")
	}
	if p.Theme != "light" && p.Theme != "dark" || p.FontSize < 12 || p.FontSize > 20 || p.ChatRowHeight < 48 || p.ChatRowHeight > 88 {
		return fmt.Errorf("invalid appearance size")
	}
	if len(p.DayBackground) > 4096 || len(p.NightBackground) > 4096 || len(p.CustomSoundName) > 255 {
		return fmt.Errorf("setting value too long")
	}
	return nil
}
