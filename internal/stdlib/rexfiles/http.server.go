//go:build ignore

package main

import (
	rexsha "crypto/sha256"
	rexerrors "errors"
	rexfmt "fmt"
	rexio "io"
	rexnet "net"
	rexhttp "net/http"
	rexurl "net/url"
	rexos "os"
	rexslices "slices"
	rexstrings "strings"
	rextime "time"
)

const rexMostBody = 10_000_000 // bytes

// Std_Http_Server_httpServe starts an HTTP server.
// The handler is a Rex closure: Request -> Response.
// Returns error for the standard Result () String wrapper.
func Std_Http_Server_httpServe(port int64, handler any) error {
	addr := rexfmt.Sprintf(":%d", port)
	rexfmt.Printf("Listening on http://localhost:%d\n", port)
	listener, err := rexnet.Listen("tcp", addr)
	if err != nil {
		return err
	}
	rexAwake.Add(1) // and never less: if Serve returns, there can still be connections that ask the handler
	server := &rexhttp.Server{
		Handler: rexHTTPHandler(handler),
		// Without limits, a visitor could keep connections forever and send nothing
		ReadHeaderTimeout: 10 * rextime.Second,
		IdleTimeout:       2 * rextime.Minute,
	}
	return server.Serve(listener)
}

func rexHTTPHandler(handler any) rexhttp.Handler {
	mux := rexhttp.NewServeMux()
	mux.HandleFunc("/", func(w rexhttp.ResponseWriter, r *rexhttp.Request) {
		body, err := rexio.ReadAll(rexhttp.MaxBytesReader(w, r.Body, rexMostBody))
		if err != nil {
			status := rexhttp.StatusBadRequest
			var tooLarge *rexhttp.MaxBytesError
			if rexerrors.As(err, &tooLarge) {
				status = rexhttp.StatusRequestEntityTooLarge
			}
			rexhttp.Error(w, rexhttp.StatusText(status), status)
			return
		}
		req := Rex_Request{
			Method:  r.Method,
			Path:    r.URL.Path,
			Headers: rexHeaders(r.Header),
			Body:    string(body),
			Query:   rexQuery(r.URL.RawQuery),
		}

		// It can wait for actors and wake them, as they can
		rexAwake.Add(1)
		defer rexFallAsleep()

		var resp Rex_Response
		status := int64(200)
		failed := rexCatch(func() {
			resp = handler.(func(any) any)(req).(Rex_Response)
			if s, ok := resp.Status.(int64); ok {
				status = s
			}
			if status < 100 || status > 999 {
				panic(rex_fail(rexfmt.Sprintf("the status of the response is %d, but HTTP only has those from 100 to 999", status)))
			}
		})
		if failed != "" {
			rexfmt.Fprintln(rexos.Stderr, "in an HTTP handler: "+failed)
			rexhttp.Error(w, "Internal Server Error", rexhttp.StatusInternalServerError)
			return
		}

		if list, ok := resp.Headers.(*RexList); ok {
			for ; list != nil; list = list.Tail {
				header := list.Head.(Tuple2)
				w.Header().Add(header.F0.(string), header.F1.(string))
			}
		}
		text, _ := resp.Body.(string)
		if status == rexhttp.StatusOK && (r.Method == "GET" || r.Method == "HEAD") {
			// The browser asks again with this tag, and does not have to load what it already has
			tag := w.Header().Get("ETag")
			if tag == "" {
				sum := rexsha.Sum256([]byte(text))
				tag = rexfmt.Sprintf("\"%x\"", sum[:16])
				w.Header().Set("ETag", tag)
			}
			if rexHasTag(r.Header.Get("If-None-Match"), tag) {
				w.WriteHeader(rexhttp.StatusNotModified)
				return
			}
		}
		w.WriteHeader(int(status))
		rexio.WriteString(w, text)
	})
	return mux
}

// rexHeaders returns headers sorted by name, so that a program does the same each time.
func rexHeaders(header rexhttp.Header) *RexList {
	var names []string
	for name := range header {
		names = append(names, name)
	}
	rexslices.Sort(names)
	var pairs []any
	for _, name := range names {
		for _, value := range header[name] {
			pairs = append(pairs, Tuple2{F0: name, F1: value})
		}
	}
	return rexListOf(pairs)
}

// rexQuery returns what is behind the ? of a URL in the order in which it stands there. What cannot be decoded is left out.
func rexQuery(query string) *RexList {
	var pairs []any
	for _, part := range rexstrings.Split(query, "&") {
		name, value, _ := rexstrings.Cut(part, "=")
		name, err1 := rexurl.QueryUnescape(name)
		value, err2 := rexurl.QueryUnescape(value)
		if part != "" && err1 == nil && err2 == nil {
			pairs = append(pairs, Tuple2{F0: name, F1: value})
		}
	}
	return rexListOf(pairs)
}

// rexHasTag says if a tag is one of those in an If-None-Match, where W/ in front makes no difference.
func rexHasTag(tags, tag string) bool {
	for _, one := range rexstrings.Split(tags, ",") {
		one = rexstrings.TrimSpace(one)
		if one == "*" || rexstrings.TrimPrefix(one, "W/") == rexstrings.TrimPrefix(tag, "W/") {
			return true
		}
	}
	return false
}
