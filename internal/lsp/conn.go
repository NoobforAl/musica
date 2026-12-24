package lsp

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"sync"
)

// maxMessage is the most bytes that one message may have.
const maxMessage = 64 << 20

// message is a request, an answer or a notification, as in JSON-RPC 2.0.
type message struct {
	Version string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *problem        `json:"error,omitempty"`
}

// problem is an error that goes to the editor.
type problem struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (p *problem) Error() string { return p.Message }

// Codes of the protocol.
const (
	badParams    = -32602
	noMethod     = -32601
	internal     = -32603
	notReady     = -32002
	badRequest   = -32600
	cancelled    = -32800
	requestFails = -32803
)

// refuse is an answer in words for the user.
func refuse(format string, args ...any) error {
	return &problem{requestFails, fmt.Sprintf(format, args...)}
}

// conn reads and writes messages. Writing is safe from several goroutines.
type conn struct {
	in  *bufio.Reader
	mu  sync.Mutex
	out io.Writer
}

func (c *conn) read() (*message, error) {
	size := -1
	for {
		line, err := c.in.ReadSlice('\n')
		if err != nil {
			return nil, err
		}
		text := strings.TrimSpace(string(line))
		if text == "" {
			break
		}
		name, value, _ := strings.Cut(text, ":")
		if strings.EqualFold(name, "Content-Length") {
			if size, err = strconv.Atoi(strings.TrimSpace(value)); err != nil {
				return nil, err
			}
		}
	}
	if size < 0 || size > maxMessage {
		return nil, errors.New("a message has no length, or is too long")
	}
	body := make([]byte, size)
	if _, err := io.ReadFull(c.in, body); err != nil {
		return nil, err
	}
	m := &message{}
	if err := json.Unmarshal(body, m); err != nil {
		return nil, err
	}
	return m, nil
}

func (c *conn) write(m *message) {
	m.Version = "2.0"
	body, err := json.Marshal(m)
	if err != nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	// If the editor is gone, reading ends too.
	_, _ = fmt.Fprintf(c.out, "Content-Length: %d\r\n\r\n%s", len(body), body)
}

func (c *conn) notify(method string, params any) {
	c.write(&message{Method: method, Params: encode(params)})
}

func (c *conn) answer(id json.RawMessage, result any, err error) {
	m := &message{ID: id}
	var p *problem
	switch {
	case err == nil:
		m.Result = encode(result)
	case errors.As(err, &p):
		m.Error = p
	default:
		m.Error = &problem{internal, err.Error()}
	}
	c.write(m)
}

func encode(v any) json.RawMessage {
	b, err := json.Marshal(v)
	if err != nil {
		return json.RawMessage("null")
	}
	return b
}
