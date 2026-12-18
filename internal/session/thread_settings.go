package session

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"

	json "encoding/json/v2"

	"github.com/elmissouri16/snow-core/pkg/protocol"
)

// ThreadSettings are the response preferences a conversation remembers for
// its active branch: they are restored when the session is reopened and copied
// on branch fork. Empty fields mean "no preference saved". Like collaboration
// mode they live beside the branch and never advance the append-only tip.
type ThreadSettings struct {
	Thinking         protocol.ThinkingLevel    `json:"thinking,omitempty"`
	PlanThinking     protocol.ThinkingLevel    `json:"plan_thinking,omitempty"`
	ReasoningSummary protocol.ReasoningSummary `json:"reasoning_summary,omitempty"`
	TextVerbosity    protocol.TextVerbosity    `json:"text_verbosity,omitempty"`
}

// ThreadSettingsStore persists branch-scoped response preferences without
// advancing the conversation tip. It is optional; built-in stores implement it.
type ThreadSettingsStore interface {
	ThreadSettings() (settings ThreadSettings, ok bool, err error)
	SetThreadSettings(ThreadSettings) error
}

func validateThreadSettings(settings ThreadSettings) error {
	if settings.Thinking != "" {
		if _, err := protocol.ParseThinkingLevel(string(settings.Thinking)); err != nil {
			return err
		}
	}
	if settings.PlanThinking != "" {
		if _, err := protocol.ParseThinkingLevel(string(settings.PlanThinking)); err != nil {
			return err
		}
	}
	if settings.ReasoningSummary != "" {
		if _, err := protocol.ParseReasoningSummary(string(settings.ReasoningSummary)); err != nil {
			return err
		}
	}
	if settings.TextVerbosity != "" {
		if _, err := protocol.ParseTextVerbosity(string(settings.TextVerbosity)); err != nil {
			return err
		}
	}
	return nil
}

func decodeThreadSettings(raw string) (ThreadSettings, bool, error) {
	var settings ThreadSettings
	if strings.TrimSpace(raw) == "" {
		return settings, false, nil
	}
	if err := json.Unmarshal([]byte(raw), &settings, json.RejectUnknownMembers(true)); err != nil {
		return ThreadSettings{}, false, fmt.Errorf("session: thread settings: %w", err)
	}
	if err := validateThreadSettings(settings); err != nil {
		return ThreadSettings{}, false, fmt.Errorf("session: thread settings: %w", err)
	}
	return settings, true, nil
}

// ThreadSettings returns the active branch preferences, if any were saved.
func (s *MemoryStore) ThreadSettings() (ThreadSettings, bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return ThreadSettings{}, false, errors.New("session: store closed")
	}
	settings, ok := s.threadSettings[s.activeBranch]
	return settings, ok, nil
}

// SetThreadSettings saves the active branch preferences without moving its tip.
func (s *MemoryStore) SetThreadSettings(settings ThreadSettings) error {
	if err := validateThreadSettings(settings); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return errors.New("session: store closed")
	}
	s.threadSettings[s.activeBranch] = settings
	return nil
}

// ThreadSettings returns the active branch preferences, if any were saved.
func (s *SQLiteStore) ThreadSettings() (ThreadSettings, bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return ThreadSettings{}, false, errors.New("session: store closed")
	}
	var raw string
	err := s.db.QueryRow(`SELECT settings_json FROM thread_state WHERE branch_id = ?`, s.branchID).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return ThreadSettings{}, false, nil
	}
	if err != nil {
		return ThreadSettings{}, false, fmt.Errorf("session: sqlite thread settings: %w", err)
	}
	return decodeThreadSettings(raw)
}

// SetThreadSettings saves the active branch preferences without moving its tip.
func (s *SQLiteStore) SetThreadSettings(settings ThreadSettings) error {
	if err := validateThreadSettings(settings); err != nil {
		return err
	}
	raw, err := json.Marshal(settings, json.Deterministic(true))
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return errors.New("session: store closed")
	}
	_, err = s.db.Exec(`INSERT INTO thread_state(branch_id, collaboration_mode, settings_json) VALUES(?, 'default', ?)
		ON CONFLICT(branch_id) DO UPDATE SET settings_json = excluded.settings_json`, s.branchID, string(raw))
	if err != nil {
		return fmt.Errorf("session: sqlite set thread settings: %w", err)
	}
	return nil
}
