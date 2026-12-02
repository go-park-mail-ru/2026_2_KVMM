package logging

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const defaultRetentionDays = 14

// dailyFileSink пишет JSONL в отдельный файл каждого сервиса внутри каталога текущего UTC-дня.
type dailyFileSink struct {
	directory     string
	service       string
	retentionDays int

	mu          sync.Mutex
	currentDate string
	file        *os.File
}

func newDailyFileSink(directory, service string, retentionDays int) (*dailyFileSink, error) {
	if retentionDays <= 0 {
		retentionDays = defaultRetentionDays
	}
	sink := &dailyFileSink{
		directory:     directory,
		service:       safeServiceName(service),
		retentionDays: retentionDays,
	}
	if err := sink.rotateLocked(time.Now().UTC()); err != nil {
		return nil, err
	}
	return sink, nil
}

func (s *dailyFileSink) Write(data []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.rotateLocked(time.Now().UTC()); err != nil {
		return 0, err
	}
	return s.file.Write(data)
}

func (s *dailyFileSink) Sync() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.file == nil {
		return nil
	}
	return s.file.Sync()
}

func (s *dailyFileSink) rotateLocked(now time.Time) error {
	date := now.Format("2006-01-02")
	if s.file != nil && date == s.currentDate {
		return nil
	}
	if s.file != nil {
		if err := s.file.Close(); err != nil {
			return err
		}
		s.file = nil
	}
	dayDirectory := filepath.Join(s.directory, date)
	if err := os.MkdirAll(dayDirectory, 0o755); err != nil {
		return err
	}
	file, err := os.OpenFile(filepath.Join(dayDirectory, s.service+".jsonl"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	s.file = file
	s.currentDate = date
	return s.cleanupLocked(now)
}

func (s *dailyFileSink) cleanupLocked(now time.Time) error {
	entries, err := os.ReadDir(s.directory)
	if err != nil {
		return err
	}
	cutoff := now.AddDate(0, 0, -s.retentionDays).Truncate(24 * time.Hour)
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		date, parseErr := time.Parse("2006-01-02", entry.Name())
		if parseErr != nil || !date.Before(cutoff) {
			continue
		}
		if removeErr := os.RemoveAll(filepath.Join(s.directory, entry.Name())); removeErr != nil {
			return fmt.Errorf("remove expired logs %s: %w", entry.Name(), removeErr)
		}
	}
	return nil
}

func safeServiceName(service string) string {
	value := strings.TrimSpace(service)
	if value == "" {
		return "application"
	}
	return strings.Map(func(symbol rune) rune {
		if (symbol >= 'a' && symbol <= 'z') || (symbol >= 'A' && symbol <= 'Z') || (symbol >= '0' && symbol <= '9') || symbol == '-' || symbol == '_' {
			return symbol
		}
		return '_'
	}, value)
}
