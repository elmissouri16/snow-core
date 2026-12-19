package acp

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
)

// forkPointMeta carries a fork point to UnstableForkSession.
const forkPointMeta = "snow/cursorId"

// forkPointReader keeps the cursorId of session/fork visible. The SDK does not
// know this newer field and drops it, which would copy more of a conversation
// than the editor asked for.
type forkPointReader struct {
	in      *bufio.Reader
	pending []byte
	err     error
}

func newForkPointReader(in io.Reader) *forkPointReader {
	return &forkPointReader{in: bufio.NewReaderSize(in, 2<<20)}
}

func (r *forkPointReader) Read(p []byte) (int, error) {
	if len(r.pending) == 0 {
		if r.err != nil {
			return 0, r.err
		}
		line, err := r.in.ReadSlice('\n')
		if err != nil && !errors.Is(err, bufio.ErrBufferFull) {
			r.err = err
		}
		r.pending = keepForkPoint(line)
		if len(r.pending) == 0 && r.err != nil {
			return 0, r.err
		}
	}
	n := copy(p, r.pending)
	r.pending = r.pending[n:]
	return n, nil
}

func keepForkPoint(line []byte) []byte {
	if !bytes.Contains(line, []byte("fork")) || !bytes.Contains(line, []byte("cursorId")) {
		return line
	}
	var message, params map[string]json.RawMessage
	var method string
	if json.Unmarshal(line, &message) != nil || json.Unmarshal(message["method"], &method) != nil || method != "session/fork" ||
		json.Unmarshal(message["params"], &params) != nil || params["cursorId"] == nil || string(params["cursorId"]) == "null" {
		return line
	}
	meta, err := json.Marshal(map[string]json.RawMessage{forkPointMeta: params["cursorId"]})
	if err != nil {
		return line
	}
	params["_meta"] = meta
	if message["params"], err = json.Marshal(params); err != nil {
		return line
	}
	rewritten, err := json.Marshal(message)
	if err != nil {
		return line
	}
	return append(rewritten, '\n')
}
