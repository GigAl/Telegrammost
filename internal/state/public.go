package state

import (
	"io"
	"os"
	"path/filepath"

	"telegrammost/internal/domain"
)

func (s *Repository) Dir() string { return s.dir }
func (s *Repository) ConfigurationDir() string {
	if s.configPath != "" {
		return filepath.Dir(s.configPath)
	}
	return s.dir
}
func (s *Repository) SaveCustomAudio(data []byte) error {
	if err := domain.ValidateAudio(data); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.write("notification-audio.dat", data)
}
func (s *Repository) ReadCustomAudio() ([]byte, error) {
	f, err := os.Open(filepath.Join(s.dir, "notification-audio.dat"))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, domain.MaxAudioBytes+1))
	if err != nil {
		return nil, err
	}
	return b, domain.ValidateAudio(b)
}
