//go:build ignore

package main

import (
	rexcontext "context"
	rexerrors "errors"
	rexio "io"
	rexhttp "net/http"
	rexurl "net/url"
	rexslices "slices"
	rexstrings "strings"
	rextime "time"
)

// rexMostRedirects is how many a browser follows. Go stops earlier.
const rexMostRedirects = 20

// Std_Http_Client_exchange sends a request, and returns the status, the headers and the body of the answer. The text of the
// error is "" if there was no time left.
func Std_Http_Client_exchange(method, address string, headers *RexList, body string, timeout int64) (any, error) {
	answer, err := rexExchange(method, address, headers, body, rextime.Duration(timeout)*rextime.Millisecond)
	var ofURL *rexurl.Error
	switch {
	case err == nil:
		return answer, nil
	case rexerrors.Is(err, rexcontext.DeadlineExceeded):
		return nil, rexerrors.New("")
	case rexerrors.As(err, &ofURL): // the rest of it is the URL, which can have secrets
		return nil, ofURL.Err
	}
	return nil, err
}

func rexExchange(method, address string, headers *RexList, body string, timeout rextime.Duration) (any, error) {
	if method == "" {
		return nil, rexerrors.New("the request has no method") // for Go that is GET
	}
	ctx, cancel := rexcontext.WithTimeout(rexcontext.Background(), timeout)
	defer cancel()
	r, err := rexhttp.NewRequestWithContext(ctx, method, address, rexstrings.NewReader(body))
	if err != nil {
		return nil, err
	}
	if r.URL.User != nil { // a browser refuses that too
		return nil, rexerrors.New("the URL has a name or a password in it. They belong into the header Authorization")
	}
	for ; headers != nil; headers = headers.Tail {
		header := headers.Head.(Tuple2)
		name, value := header.F0.(string), header.F1.(string)
		if r.Header.Add(name, value); rexstrings.EqualFold(name, "Host") {
			r.Host = value
		}
	}
	client := rexhttp.Client{CheckRedirect: func(_ *rexhttp.Request, before []*rexhttp.Request) error {
		if len(before) > rexMostRedirects {
			return rexerrors.New("the server redirects too often")
		}
		return nil
	}}
	response, err := client.Do(r)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	data, err := rexio.ReadAll(response.Body)
	if err != nil {
		return nil, err
	}
	// As a browser reads a text: without a mark at the start, and with a sign for what is no UTF-8
	text := rexstrings.TrimPrefix(string(data), "\ufeff")
	return Tuple3{F0: int64(response.StatusCode), F1: rexAnswerHeaders(response.Header), F2: string([]rune(text))}, nil
}

// rexAnswerHeaders returns headers as a browser does: sorted, with names in lower case, and one for each name but Set-Cookie.
func rexAnswerHeaders(header rexhttp.Header) *RexList {
	var names []string
	for name := range header {
		names = append(names, name)
	}
	rexslices.Sort(names)
	var pairs []any
	for _, name := range names {
		values := header[name]
		if name != "Set-Cookie" {
			values = []string{rexstrings.Join(values, ", ")}
		}
		for _, value := range values {
			pairs = append(pairs, Tuple2{F0: rexstrings.ToLower(name), F1: string([]rune(value))})
		}
	}
	return rexListOf(pairs)
}
