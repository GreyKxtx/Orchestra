package jsonrpc

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"sync"
)

// LSP-style framing for JSON-RPC over stdio:
//
// Content-Length: <bytes>\r\n
// \r\n
// <json payload bytes>

type Reader struct {
	r               *bufio.Reader
	maxContentBytes int
}

func NewReader(in io.Reader) *Reader {
	return &Reader{r: bufio.NewReader(in), maxContentBytes: DefaultMaxContentBytes}
}

const (
	// DefaultMaxContentBytes caps a message, read or written, to avoid
	// unbounded allocations. It is what the VS Code client reads
	// (ui/vscode/src/rpc/framing.ts): both sides of a connection must take
	// what the other may send.
	DefaultMaxContentBytes = 64 * 1024 * 1024
	// preallocBytes is how much is allocated on a header's word alone; a
	// longer message grows as its bytes arrive.
	preallocBytes = 4 * 1024 * 1024
	// maxSkipBytes is the longest message read past when it is over the limit.
	// A header that claims more is a broken one: skipping that many bytes would
	// swallow every message after it.
	maxSkipBytes = 1 << 30
	// frameHeadBytes is how much of a message over the limit is kept to find
	// whose it was.
	frameHeadBytes     = 4 * 1024
	maxHeaderLines     = 64
	maxHeaderLineBytes = 8 * 1024
	maxHeaderBytes     = 32 * 1024
)

// TooLargeError is a message over the size limit. A Reader that returns it has
// read past the message, so the stream is in step and the next one can be
// read; a Writer that returns it has written nothing.
type TooLargeError struct {
	Size, Limit int
	head        []byte
}

func (e *TooLargeError) Error() string {
	return fmt.Sprintf("message too large: %d bytes, the limit is %d", e.Size, e.Limit)
}

// addressee reads the id and the method out of what was kept of the message,
// which is enough to fail the one call it belongs to. Both sides write them
// before the payload; a peer that does not leaves them empty.
func (e *TooLargeError) addressee() (id json.RawMessage, method string) {
	dec := json.NewDecoder(bytes.NewReader(e.head))
	if t, err := dec.Token(); err != nil || t != json.Delim('{') {
		return nil, ""
	}
	for dec.More() {
		key, err := dec.Token()
		if err != nil {
			return id, method
		}
		var v json.RawMessage
		if dec.Decode(&v) != nil {
			return id, method // the payload, cut off
		}
		switch key {
		case "id":
			if string(v) != "null" {
				id = v
			}
		case "method":
			_ = json.Unmarshal(v, &method)
		}
	}
	return id, method
}

func (e *TooLargeError) rpcError() *Error {
	return &Error{
		Code:    -32603,
		Message: "Message too large",
		Data:    map[string]any{"error": e.Error(), "bytes": e.Size, "limit": e.Limit},
	}
}

func (rd *Reader) ReadMessage() ([]byte, error) {
	if rd == nil || rd.r == nil {
		return nil, io.EOF
	}

	contentLength := -1
	lines := 0
	headerBytes := 0
	contentLengthSeen := false

	// Read headers.
	for {
		lineBytes, err := readLineLimited(rd.r, maxHeaderLineBytes)
		if err != nil {
			return nil, err
		}
		headerBytes += len(lineBytes)
		if headerBytes > maxHeaderBytes {
			return nil, fmt.Errorf("headers too large")
		}
		lines++
		if lines > maxHeaderLines {
			return nil, fmt.Errorf("too many header lines")
		}
		line := strings.TrimRight(string(lineBytes), "\r\n")
		if line == "" {
			break
		}
		parts := strings.SplitN(line, ":", 2)
		if len(parts) != 2 {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(parts[0]))
		val := strings.TrimSpace(parts[1])
		if key == "content-length" {
			if contentLengthSeen {
				return nil, fmt.Errorf("duplicate Content-Length")
			}
			n, err := strconv.Atoi(val)
			if err != nil || n < 0 {
				return nil, fmt.Errorf("invalid Content-Length: %q", val)
			}
			contentLength = n
			contentLengthSeen = true
		}
	}

	if contentLength < 0 || !contentLengthSeen {
		return nil, fmt.Errorf("missing Content-Length")
	}
	maxLen := rd.maxContentBytes
	if maxLen <= 0 {
		maxLen = DefaultMaxContentBytes
	}
	if contentLength > maxLen {
		if contentLength > maxSkipBytes {
			return nil, fmt.Errorf("Content-Length exceeds limit: %d > %d", contentLength, maxLen)
		}
		tooLarge := &TooLargeError{Size: contentLength, Limit: maxLen, head: make([]byte, min(contentLength, frameHeadBytes))}
		n, err := io.ReadFull(rd.r, tooLarge.head)
		tooLarge.head = tooLarge.head[:n]
		if err == nil {
			_, _ = io.CopyN(io.Discard, rd.r, int64(contentLength-n))
		}
		// A stream that ended in the middle says so to the next read.
		return nil, tooLarge
	}

	if contentLength <= preallocBytes {
		msg := make([]byte, contentLength)
		if _, err := io.ReadFull(rd.r, msg); err != nil {
			return nil, err
		}
		return msg, nil
	}
	var msg bytes.Buffer
	msg.Grow(preallocBytes)
	if _, err := io.CopyN(&msg, rd.r, int64(contentLength)); err != nil {
		return nil, err
	}
	return msg.Bytes(), nil
}

func readLineLimited(r *bufio.Reader, maxBytes int) ([]byte, error) {
	if r == nil {
		return nil, io.EOF
	}
	if maxBytes <= 0 {
		maxBytes = maxHeaderLineBytes
	}

	var out []byte
	for {
		frag, err := r.ReadSlice('\n')
		out = append(out, frag...)
		if len(out) > maxBytes {
			return nil, fmt.Errorf("header line too long")
		}
		if err == nil {
			return out, nil
		}
		if err == bufio.ErrBufferFull {
			continue
		}
		return nil, err
	}
}

type Writer struct {
	mu              sync.Mutex
	w               *bufio.Writer
	maxContentBytes int
}

func NewWriter(out io.Writer) *Writer {
	return &Writer{w: bufio.NewWriter(out), maxContentBytes: DefaultMaxContentBytes}
}

// writeResponse writes r; a result the peer would not read becomes that
// request's error, so whoever asked is told and the connection goes on.
func (wr *Writer) writeResponse(r Response) error {
	err := wr.WriteMessage(r)
	var tooLarge *TooLargeError
	if !errors.As(err, &tooLarge) {
		return err
	}
	return wr.WriteMessage(Response{JSONRPC: r.JSONRPC, ID: r.ID, Error: tooLarge.rpcError()})
}

// WriteMessage writes payload as one message. One the peer would not read is
// a *TooLargeError, with nothing written.
func (wr *Writer) WriteMessage(payload any) error {
	if wr == nil || wr.w == nil {
		return io.ErrClosedPipe
	}
	wr.mu.Lock()
	defer wr.mu.Unlock()
	b, err := json.Marshal(payload)
	if err != nil {
		return err
	}

	if maxLen := wr.maxContentBytes; maxLen > 0 && len(b) > maxLen {
		return &TooLargeError{Size: len(b), Limit: maxLen}
	}

	var header bytes.Buffer
	_, _ = fmt.Fprintf(&header, "Content-Length: %d\r\n\r\n", len(b))

	if _, err := wr.w.Write(header.Bytes()); err != nil {
		return err
	}
	if _, err := wr.w.Write(b); err != nil {
		return err
	}
	return wr.w.Flush()
}
