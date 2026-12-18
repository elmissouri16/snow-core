package rpc

import (
	"context"
	json "encoding/json/v2"
	"errors"
	"time"

	"github.com/elmissouri16/snow-core/pkg/protocol"
)

// handleFileRewind lists, previews and commits file rewinds. Only the connected
// client can call it; it is never offered to the model as a tool.
func (s *Server) handleFileRewind(ctx context.Context, req Request) error {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	s.promptLifecycleMu.Lock()
	defer s.promptLifecycleMu.Unlock()
	s.mu.Lock()
	busy := s.promptDone != nil
	s.mu.Unlock()
	if busy {
		return errors.New("file rewind: wait for the current turn to finish")
	}
	var result any
	var err error
	switch req.Type {
	case "file_rewind_list":
		var p protocol.RPCFileRewindListParams
		if err = decodeFileRewind(req, &p); err == nil && p.SessionID != "" {
			result, err = s.app.FileRewindTurns(ctx, p)
		}
	case "file_rewind_preview":
		var p protocol.RPCFileRewindPreviewParams
		if err = decodeFileRewind(req, &p); err == nil && p.SessionID != "" {
			result, err = s.app.PreviewFileRewind(ctx, p)
		}
	case "file_rewind_commit":
		var p protocol.RPCFileRewindCommitParams
		if err = decodeFileRewind(req, &p); err == nil && p.SessionID != "" {
			result, err = s.app.CommitFileRewind(ctx, p)
		}
	}
	if err != nil {
		return errors.New("file rewind: " + err.Error())
	}
	if result == nil {
		return errors.New("file rewind: session_id is required")
	}
	s.write(Response{ID: req.ID, Type: "response", Command: req.Type, Success: true, Data: result})
	return nil
}

func decodeFileRewind(req Request, params any) error {
	if len(req.Params) == 0 || len(req.Params) > 8192 || json.Unmarshal(req.Params, params, json.RejectUnknownMembers(true)) != nil {
		return errors.New("invalid params")
	}
	return nil
}
