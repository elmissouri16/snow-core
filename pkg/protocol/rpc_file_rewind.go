package protocol

// RPCFileRewindMaxTurns bounds one file_rewind_list response.
const RPCFileRewindMaxTurns = 100

// FileRewindAction says what a rewind does, or did, to one file.
type FileRewindAction string

const (
	FileRewindRestore   FileRewindAction = "restore"   // put earlier content back
	FileRewindRecreate  FileRewindAction = "recreate"  // bring a removed file back
	FileRewindRemove    FileRewindAction = "remove"    // delete a file created since
	FileRewindUnchanged FileRewindAction = "unchanged" // already in the earlier state
	FileRewindSkip      FileRewindAction = "skip"      // kept as is; see Reason
)

// Changes reports whether the action modifies the file.
func (a FileRewindAction) Changes() bool {
	return a == FileRewindRestore || a == FileRewindRecreate || a == FileRewindRemove
}

// RPCFileRewindListParams binds a listing to the active session.
type RPCFileRewindListParams struct {
	SessionID string `json:"session_id"`
}

// RPCFileRewindTurn is one turn, or earlier rewind, that changed files.
type RPCFileRewindTurn struct {
	TurnID    string `json:"turn_id"`
	Label     string `json:"label"`
	ChangedAt int64  `json:"changed_at"`
	Rewind    bool   `json:"rewind"`
	Files     int    `json:"files"`
}

// RPCFileRewindList is newest first.
type RPCFileRewindList struct {
	SessionID string              `json:"session_id"`
	Turns     []RPCFileRewindTurn `json:"turns"`
	Truncated bool                `json:"truncated"`
}

// RPCFileRewindPreviewParams selects the turn to rewind to the start of.
type RPCFileRewindPreviewParams struct {
	SessionID string `json:"session_id"`
	TurnID    string `json:"turn_id"`
}

// RPCFileRewindCommitParams repeats the previewed revision.
type RPCFileRewindCommitParams struct {
	SessionID string `json:"session_id"`
	TurnID    string `json:"turn_id"`
	Revision  int    `json:"revision"`
}

// RPCFileRewindFile is one file's planned or completed action. Path is relative
// to the project when possible.
type RPCFileRewindFile struct {
	Path   string           `json:"path"`
	Action FileRewindAction `json:"action"`
	Reason string           `json:"reason,omitempty"`
}

// RPCFileRewindResult is a preview, or the outcome when Committed is true.
type RPCFileRewindResult struct {
	SessionID string              `json:"session_id"`
	TurnID    string              `json:"turn_id"`
	Label     string              `json:"label"`
	Revision  int                 `json:"revision"`
	Files     []RPCFileRewindFile `json:"files"`
	Committed bool                `json:"committed"`
}
