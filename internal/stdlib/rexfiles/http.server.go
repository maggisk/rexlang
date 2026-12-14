//go:build ignore

package main

import (
	rexfmt "fmt"
	rexio "io"
	rexnet "net"
	rexhttp "net/http"
	rexos "os"
)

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
	return rexhttp.Serve(listener, rexHTTPHandler(handler))
}

func rexHTTPHandler(handler any) rexhttp.Handler {
	mux := rexhttp.NewServeMux()
	mux.HandleFunc("/", func(w rexhttp.ResponseWriter, r *rexhttp.Request) {
		// Build header list
		var headers *RexList
		for k, vals := range r.Header {
			for i := len(vals) - 1; i >= 0; i-- {
				headers = &RexList{Head: Tuple2{F0: k, F1: vals[i]}, Tail: headers}
			}
		}

		// Build query list
		var query *RexList
		for k, vals := range r.URL.Query() {
			for i := len(vals) - 1; i >= 0; i-- {
				query = &RexList{Head: Tuple2{F0: k, F1: vals[i]}, Tail: query}
			}
		}

		bodyBytes, _ := rexio.ReadAll(r.Body)

		req := Rex_Request{
			Method:  r.Method,
			Path:    r.URL.Path,
			Headers: headers,
			Body:    string(bodyBytes),
			Query:   query,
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

		// Write response headers
		if hdrs, ok := resp.Headers.(*RexList); ok {
			for l := hdrs; l != nil; l = l.Tail {
				if tup, ok := l.Head.(Tuple2); ok {
					if name, ok := tup.F0.(string); ok {
						if val, ok := tup.F1.(string); ok {
							w.Header().Set(name, val)
						}
					}
				}
			}
		}

		w.WriteHeader(int(status))

		if body, ok := resp.Body.(string); ok {
			w.Write([]byte(body))
		}
	})
	return mux
}
