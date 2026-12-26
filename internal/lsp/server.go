// Package lsp implements a server for editors (Language Server Protocol), over JSON-RPC 2.0 on stdin and stdout.
//
// This file has the messages and the errors, and features.go what a user asks for: types, definitions, names that
// can stand somewhere, an outline and formatting. project.go has what needs all files of a project. Every change checks the open files again, which takes milliseconds,
// so requests only look something up.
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
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"unicode/utf16"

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
	files     map[string]*file  // what is known about them
	cache     string            // where the files of the standard library go for the editor, see libraryFile
}

func newServer() *server {
	s := &server{docs: map[string]string{}, published: map[string]string{}, files: map[string]*file{}}
	if dir, err := os.UserCacheDir(); err == nil {
		s.cache = filepath.Join(dir, "rex")
	}
	return s
}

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
	JSONRPC string           `json:"jsonrpc"`
	ID      *json.RawMessage `json:"id"`
	Result  any              `json:"result"` // also if it is null
}

type jsonrpcFailure struct {
	JSONRPC string           `json:"jsonrpc"`
	ID      *json.RawMessage `json:"id"`
	Error   jsonrpcError     `json:"error"`
}

type jsonrpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

const (
	methodNotFound = -32601
	internalError  = -32603
	requestFailed  = -32803 // nobody made a mistake, but there is no answer. The editor shows why
)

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
		s.survive(msg, out)
	}
}

// survive handles a message. If that shows a mistake in this program, the editor hears of it, and the server goes on:
// without it, somebody would have to restart it after every such character.
func (s *server) survive(msg *jsonrpcMessage, out io.Writer) {
	defer func() {
		if failure := recover(); failure != nil {
			fmt.Fprintf(os.Stderr, "rex lsp: %s: %v\n%s\n", msg.Method, failure, debug.Stack())
			if msg.ID != nil {
				writeMessage(out, jsonrpcFailure{"2.0", msg.ID, jsonrpcError{internalError, fmt.Sprintf("a mistake in rex: %v", failure)}})
			}
		}
	}()
	s.handle(msg, out)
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

// ---------------------------------------------------------------------------
// Request handling
// ---------------------------------------------------------------------------

func (s *server) handle(msg *jsonrpcMessage, out io.Writer) {
	var p params
	json.Unmarshal(msg.Params, &p)
	uri := p.TextDocument.URI
	if msg.ID != nil {
		result, known := s.request(msg.Method, uri, p, out)
		if !known {
			writeMessage(out, jsonrpcFailure{"2.0", msg.ID, jsonrpcError{methodNotFound, "rex does not know " + msg.Method}})
			return
		}
		if why, ok := result.(refusal); ok {
			writeMessage(out, jsonrpcFailure{"2.0", msg.ID, jsonrpcError{requestFailed, string(why)}})
			return
		}
		writeMessage(out, jsonrpcResponse{"2.0", msg.ID, result})
		return
	}
	switch msg.Method {
	case "exit":
		os.Exit(0)
	case "textDocument/didOpen":
		s.docs[uri] = p.TextDocument.Text
		s.checkAll(out, uri)
	case "textDocument/didChange":
		if n := len(p.ContentChanges); n > 0 {
			s.docs[uri] = p.ContentChanges[n-1].Text
			s.checkAll(out, uri)
		}
	case "textDocument/didSave":
		s.checkAll(out, uri)
	case "textDocument/didClose":
		delete(s.docs, uri)
		s.publish(out, uri, nil)
		delete(s.published, uri)
		delete(s.files, uri)
		s.checkAll(out, "")
	}
}

// params has the parameters of all messages that the server knows.
type params struct {
	TextDocument struct {
		URI  string `json:"uri"`
		Text string `json:"text"`
	} `json:"textDocument"`
	ContentChanges []struct {
		Text string `json:"text"`
	} `json:"contentChanges"`
	Position diagPos `json:"position"`
	NewName  string  `json:"newName"`
	Context  struct {
		IncludeDeclaration bool `json:"includeDeclaration"`
	} `json:"context"`
}

// request answers a request about a place in a file. It reports whether it knows the method. An answer of nil means
// that there is nothing to say, and a refusal is an error.
func (s *server) request(method, uri string, p params, out io.Writer) (answer any, known bool) {
	switch method {
	case "initialize":
		return map[string]any{
			"capabilities": map[string]any{
				"textDocumentSync":           1, // the whole text after each change
				"hoverProvider":              true,
				"definitionProvider":         true,
				"documentHighlightProvider":  true,
				"referencesProvider":         true,
				"renameProvider":             map[string]any{"prepareProvider": true},
				"documentSymbolProvider":     true,
				"documentFormattingProvider": true,
				"completionProvider":         map[string]any{"triggerCharacters": []string{"."}},
			},
			"serverInfo": map[string]any{"name": "rex"},
		}, true
	case "shutdown":
		return nil, true
	}
	about, known := map[string]func(*file, diagPos) any{
		"textDocument/hover":             s.hover,
		"textDocument/definition":        s.definition,
		"textDocument/documentHighlight": s.highlight,
		"textDocument/documentSymbol":    s.outline,
		"textDocument/formatting":        s.format,
		"textDocument/completion":        s.complete,
		"textDocument/prepareRename":     s.prepareRename,
		"textDocument/references":        func(f *file, at diagPos) any { return s.references(f, at, p.Context.IncludeDeclaration) },
		"textDocument/rename":            func(f *file, at diagPos) any { return s.rename(f, at, p.NewName, out) },
	}[method]
	if f := s.files[uri]; known && f != nil {
		answer = about(f, p.Position)
	}
	return answer, known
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
	contents := s.contents()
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
		f := check(uri, contents)
		f.after(s.files[uri])
		s.files[uri] = f
		diags := f.diagnostics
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

// check checks an open file. Open files count with what is in the editor, saved or not, which contents holds by path.
func check(uri string, contents map[string]string) *file {
	path, ok := pathOf(uri)
	if !ok {
		return &file{}
	}
	_, target := modules.SplitTarget(path)
	if target == "" {
		target = "native"
	}
	r, err := compile.Check(compile.Options{Path: path, Target: target, For: compile.Editing, Contents: contents})
	f := &file{path: path, uri: uri, text: contents[path], result: r}
	if err != nil {
		for _, d := range diag.All(err) {
			f.diagnostics = append(f.diagnostics, inFile(d, path, r.Source))
		}
	}
	for _, w := range r.Warnings {
		if w.Path == path {
			f.diagnostics = append(f.diagnostics, inFile(w, path, r.Source))
		}
	}
	return f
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
		from, to := d.Marked()
		return diagnostic{Range: rangeIn(d.Source, d.Line, from, to), Severity: severity, Message: d.Msg}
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
	line = max(line, 1)
	return diagRange{Start: diagPos{line - 1, 0}, End: diagPos{line - 1, 1000}}
}

// rangeIn returns some characters of a line. An editor counts lines from 0, and characters in units of UTF-16.
func rangeIn(text string, line, from, to int) diagRange {
	if to <= from {
		return lineRange(line)
	}
	return diagRange{Start: diagPos{line - 1, units(text, from)}, End: diagPos{line - 1, units(text, to)}}
}

// units returns how many units of UTF-16 the first characters of a text have.
func units(text string, characters int) int {
	n := 0
	for _, r := range text {
		if characters == 0 {
			break
		}
		characters--
		n += max(utf16.RuneLen(r), 1)
	}
	return n
}

// uriOf returns the file:// URI of a path.
func uriOf(path string) string {
	return (&url.URL{Scheme: "file", Path: filepath.ToSlash(path)}).String()
}
