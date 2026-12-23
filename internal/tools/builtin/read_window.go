package builtin

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"strconv"
	"unicode/utf8"
)

// readLineWindow returns numbered lines from the 1-based offset, at most limit
// of them and about maxBytes of output. It stops between lines and says where
// to continue; only a line too long to show whole is cut. ReadSlice keeps even
// a very long line bounded by the budget.
func readLineWindow(ctx context.Context, source io.Reader, offset, limit *int, maxBytes int) (string, error) {
	start := 1
	if offset != nil && *offset > 1 {
		start = *offset
	}
	lineLimit := -1
	if limit != nil && *limit >= 0 {
		lineLimit = *limit
	}
	if lineLimit == 0 {
		return "", nil
	}

	reader := bufio.NewReaderSize(source, 32*1024)
	var out, line bytes.Buffer
	lineNo := 1
	for {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		line.Reset()
		long, err := nextLine(reader, &line, lineNo >= start, maxBytes)
		if err == io.EOF && line.Len() == 0 {
			return out.String(), nil
		}
		if err != nil && err != io.EOF {
			return "", err
		}
		if lineNo >= start {
			shown := lineNo - start
			if (lineLimit >= 0 && shown >= lineLimit) || (shown > 0 && out.Len()+line.Len() > maxBytes) {
				if lineLimit >= 0 && shown >= lineLimit {
					return out.String(), nil
				}
				fmt.Fprintf(&out, "\n%s: showing lines %d-%d; continue with offset=%d", truncationMarker[1:], start, lineNo-1, lineNo)
				return out.String(), nil
			}
			body := bytes.TrimSuffix(line.Bytes(), []byte("\n"))
			cut := long || len(body) > maxBytes
			if cut {
				prefix, valid := validUTF8Prefix(body, maxBytes)
				if !valid {
					return "", errInvalidUTF8
				}
				body = prefix
			} else if !utf8.Valid(body) {
				return "", errInvalidUTF8
			}
			if shown > 0 {
				out.WriteByte('\n')
			}
			out.WriteString(strconv.Itoa(lineNo))
			out.WriteByte('\t')
			out.Write(body)
			if cut {
				out.WriteString(truncationMarker)
				if _, peekErr := reader.Peek(1); peekErr == nil {
					fmt.Fprintf(&out, ": line %d is too long to show whole; continue with offset=%d", lineNo, lineNo+1)
				}
				return out.String(), nil
			}
		}
		if err == io.EOF {
			return out.String(), nil
		}
		lineNo++
	}
}

// nextLine consumes one line, keeping it (up to a little over maxBytes) only if
// wanted. long reports that part of a wanted line was dropped.
func nextLine(reader *bufio.Reader, line *bytes.Buffer, wanted bool, maxBytes int) (long bool, err error) {
	for {
		fragment, err := reader.ReadSlice('\n')
		if wanted {
			room := max(maxBytes, 0) + utf8.UTFMax - line.Len()
			if len(fragment) > room {
				long = true
				fragment = fragment[:max(room, 0)]
			}
			line.Write(fragment)
		} else if len(fragment) > 0 && line.Len() == 0 {
			line.WriteByte('.') // remember that a line was there
		}
		if err != bufio.ErrBufferFull {
			return long, err
		}
	}
}
