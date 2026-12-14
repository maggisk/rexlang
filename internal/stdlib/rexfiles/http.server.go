//go:build ignore

package main

import (
	rexfmt "fmt"
	rexio "io"
	rexhttp "net/http"
	rexos "os"
)

// Std_Http_Server_httpServe starts an HTTP server.
// The handler is a Rex closure: Request -> Response.
// Returns error for the standard Result () String wrapper.
func Std_Http_Server_httpServe(port int64, handler any) error {
	addr := rexfmt.Sprintf(":%d", port)
	rexfmt.Printf("Listening on http://localhost:%d\n", port)
	return rexhttp.ListenAndServe(addr, rexHTTPHandler(handler))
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

		var resp Rex_Response
		if failed := rexCatch(func() { resp = rex__apply(handler, req).(Rex_Response) }); failed != "" {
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

		statusCode := int64(200)
		if s, ok := resp.Status.(int64); ok {
			statusCode = s
		}
		w.WriteHeader(int(statusCode))

		if body, ok := resp.Body.(string); ok {
			w.Write([]byte(body))
		}
	})
	return mux
}
