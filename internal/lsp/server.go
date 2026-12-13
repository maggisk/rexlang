// Package lsp implements a minimal Language Server Protocol server for Rex.
// It provides diagnostics (parse + type errors) over JSON-RPC 2.0 on stdin/stdout.
package lsp

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/maggisk/rexlang/internal/compile"
	"github.com/maggisk/rexlang/internal/diag"
	"github.com/maggisk/rexlang/internal/modules"
)

// Run starts the LSP server on stdin/stdout.
func Run() {
	newServer().serve(os.Stdin, os.Stdout)
}

type server struct {
	docs      map[string]string // the open files: URI → content
	published map[string]string // what the editor shows for them
}

func newServer() *server { return &server{docs: map[string]string{}, published: map[string]string{}} }

// ---------------------------------------------------------------------------
// JSON-RPC 2.0 types
// ---------------------------------------------------------------------------

type jsonrpcMessage struct {
	JSONRPC string           `json:"jsonrpc"`
	ID      *json.RawMessage `json:"id,omitempty"`
	Method  string           `json:"method"`
	Params  json.RawMessage  `json:"params,omitempty"`
}

type jsonrpcResponse struct {
	JSONRPC string      `json:"jsonrpc"`
	ID      interface{} `json:"id"`
	Result  interface{} `json:"result,omitempty"`
	Error   interface{} `json:"error,omitempty"`
}

// ---------------------------------------------------------------------------
// Main loop
// ---------------------------------------------------------------------------

func (s *server) serve(in io.Reader, out io.Writer) {
	reader := bufio.NewReader(in)
	for {
		msg, err := readMessage(reader)
		if err != nil {
			return // EOF or broken pipe
		}
		s.handle(msg, out)
	}
}

func readMessage(r *bufio.Reader) (*jsonrpcMessage, error) {
	// Read headers
	contentLength := 0
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return nil, err
		}
		line = strings.TrimSpace(line)
		if line == "" {
			break
		}
		if strings.HasPrefix(line, "Content-Length:") {
			val := strings.TrimSpace(strings.TrimPrefix(line, "Content-Length:"))
			contentLength, _ = strconv.Atoi(val)
		}
	}
	if contentLength == 0 {
		return nil, fmt.Errorf("no content-length")
	}

	body := make([]byte, contentLength)
	_, err := io.ReadFull(r, body)
	if err != nil {
		return nil, err
	}

	var msg jsonrpcMessage
	if err := json.Unmarshal(body, &msg); err != nil {
		return nil, err
	}
	return &msg, nil
}

func writeMessage(out io.Writer, resp interface{}) {
	body, _ := json.Marshal(resp)
	fmt.Fprintf(out, "Content-Length: %d\r\n\r\n%s", len(body), body)
}

func (s *server) respond(out io.Writer, id interface{}, result interface{}) {
	writeMessage(out, jsonrpcResponse{
		JSONRPC: "2.0",
		ID:      id,
		Result:  result,
	})
}

// ---------------------------------------------------------------------------
// Request handling
// ---------------------------------------------------------------------------

func (s *server) handle(msg *jsonrpcMessage, out io.Writer) {
	switch msg.Method {
	case "initialize":
		var id interface{}
		if msg.ID != nil {
			json.Unmarshal(*msg.ID, &id)
		}
		s.respond(out, id, map[string]interface{}{
			"capabilities": map[string]interface{}{
				"textDocumentSync": 1, // Full sync
				"hoverProvider":    false,
			},
		})

	case "initialized":
		// no-op

	case "shutdown":
		var id interface{}
		if msg.ID != nil {
			json.Unmarshal(*msg.ID, &id)
		}
		s.respond(out, id, nil)

	case "exit":
		os.Exit(0)

	case "textDocument/didOpen":
		var params struct {
			TextDocument struct {
				URI  string `json:"uri"`
				Text string `json:"text"`
			} `json:"textDocument"`
		}
		json.Unmarshal(msg.Params, &params)
		s.docs[params.TextDocument.URI] = params.TextDocument.Text
		s.checkAll(out, params.TextDocument.URI)

	case "textDocument/didChange":
		var params struct {
			TextDocument struct {
				URI string `json:"uri"`
			} `json:"textDocument"`
			ContentChanges []struct {
				Text string `json:"text"`
			} `json:"contentChanges"`
		}
		json.Unmarshal(msg.Params, &params)
		if len(params.ContentChanges) > 0 {
			text := params.ContentChanges[len(params.ContentChanges)-1].Text
			s.docs[params.TextDocument.URI] = text
			s.checkAll(out, params.TextDocument.URI)
		}

	case "textDocument/didSave":
		var params struct {
			TextDocument struct {
				URI string `json:"uri"`
			} `json:"textDocument"`
		}
		json.Unmarshal(msg.Params, &params)
		s.checkAll(out, params.TextDocument.URI)

	case "textDocument/didClose":
		var params struct {
			TextDocument struct {
				URI string `json:"uri"`
			} `json:"textDocument"`
		}
		json.Unmarshal(msg.Params, &params)
		delete(s.docs, params.TextDocument.URI)
		s.publish(out, params.TextDocument.URI, nil)
		delete(s.published, params.TextDocument.URI)
		s.checkAll(out, "")

	case "textDocument/hover":
		var id interface{}
		if msg.ID != nil {
			json.Unmarshal(*msg.ID, &id)
		}
		s.respond(out, id, nil)
	}
}

// ---------------------------------------------------------------------------
// Diagnostics
// ---------------------------------------------------------------------------

type diagnostic struct {
	Range    diagRange `json:"range"`
	Severity int       `json:"severity"`
	Message  string    `json:"message"`
}

type diagRange struct {
	Start diagPos `json:"start"`
	End   diagPos `json:"end"`
}

type diagPos struct {
	Line      int `json:"line"`
	Character int `json:"character"`
}

// checkAll checks all open files, because a change in one can make another one
// right or wrong. The editor hears about the file that changed, and about others
// if there is something new.
func (s *server) checkAll(out io.Writer, changed string) {
	contents := map[string]string{}
	for uri, text := range s.docs {
		if path, ok := pathOf(uri); ok {
			contents[path] = text
		}
	}
	uris := slices.Sorted(maps.Keys(s.docs))
	slices.SortStableFunc(uris, func(a, b string) int {
		switch changed {
		case a:
			return -1
		case b:
			return 1
		}
		return 0
	})
	for _, uri := range uris {
		diags := diagnose(uri, contents)
		if uri == changed || s.published[uri] != fmt.Sprint(diags) {
			s.publish(out, uri, diags)
		}
	}
}

func (s *server) publish(out io.Writer, uri string, diags []diagnostic) {
	s.published[uri] = fmt.Sprint(diags)
	if diags == nil {
		diags = []diagnostic{} // empty array, not null
	}
	writeMessage(out, map[string]interface{}{
		"jsonrpc": "2.0",
		"method":  "textDocument/publishDiagnostics",
		"params": map[string]interface{}{
			"uri":         uri,
			"diagnostics": diags,
		},
	})
}

// diagnose checks an open file. Open files count with what is in the editor,
// saved or not, which contents holds by path.
func diagnose(uri string, contents map[string]string) []diagnostic {
	path, ok := pathOf(uri)
	if !ok {
		return nil
	}
	_, target := modules.SplitTarget(path)
	if target == "" {
		target = "native"
	}
	r, err := compile.Check(compile.Options{Path: path, Target: target, For: compile.Editing, Contents: contents})
	var diags []diagnostic
	if err != nil {
		diags = append(diags, inFile(diag.Of(err), path, r.Source))
	}
	for _, w := range r.Warnings {
		if w.Path == path {
			diags = append(diags, inFile(w, path, r.Source))
		}
	}
	return diags
}

// pathOf returns the path of a file:// URI.
func pathOf(uri string) (string, bool) {
	u, err := url.Parse(uri)
	if err != nil || u.Scheme != "file" {
		return "", false
	}
	return filepath.FromSlash(u.Path), true
}

// inFile translates what is wrong for the editor that shows a file. If it is in
// another file, the message says where, and stands at the import that leads there.
func inFile(d *diag.Diagnostic, path string, program *modules.Program) diagnostic {
	severity := 1
	if d.Severity == diag.Warning {
		severity = 2
	}
	if d.Path == path || d.File == "" || d.File == path {
		return diagnostic{Range: lineRange(d.Line), Severity: severity, Message: d.Msg}
	}
	line := 0
	if m := program.ModuleOf(path); m != nil {
		if file, n := m.Locate(m.ImportOf(d.Path)); file.Path == path {
			line = n
		}
	}
	return diagnostic{Range: lineRange(line), Severity: severity, Message: fmt.Sprintf("%s, line %d: %s", d.File, d.Line, d.Msg)}
}

func lineRange(line int) diagRange {
	if line <= 0 {
		line = 1
	}
	l := line - 1 // LSP is 0-indexed
	return diagRange{
		Start: diagPos{Line: l, Character: 0},
		End:   diagPos{Line: l, Character: 1000},
	}
}
