package conformance

import (
	"compress/gzip"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// localServer starts a server on this computer, for programs that ask one. A sandbox may have no ports. CI has.
func localServer(t *testing.T, handler http.Handler) *httptest.Server {
	t.Helper()
	defer func() {
		if r := recover(); r != nil {
			if text := fmt.Sprint(r); os.Getenv("CI") == "" && strings.Contains(text, syscall.EPERM.Error()) {
				t.Skip("no port for a server: " + text)
			}
			panic(r)
		}
	}()
	s := httptest.NewServer(handler)
	t.Cleanup(s.Close)
	return s
}

// onBothTargets runs a program natively and in Node.js.
func onBothTargets(t *testing.T, program string, check func(t *testing.T, r result)) {
	t.Helper()
	for _, target := range targets {
		t.Run(target, func(t *testing.T) {
			dir := t.TempDir()
			writeFile(t, filepath.Join(dir, "src", "Main.rex"), program)
			compiled, command := compile(t, dir, target, "src/Main.rex")
			if compiled.exit != 0 {
				t.Fatal(compiled)
			}
			check(t, run(t, dir, runTimeout, command[0], command[1:]...))
		})
	}
}

// TestHTTPClient asks a server for all kinds of answers. Both targets have to see the same.
func TestHTTPClient(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/echo", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		fmt.Fprintf(w, "%s %s %s x=%s type=%s body=%s", r.Method, r.URL.Path, r.URL.RawQuery, strings.Join(r.Header.Values("X-Name"), "+"), r.Header.Get("Content-Type"), body)
	})
	mux.HandleFunc("/user", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" {
			body, _ := io.ReadAll(r.Body)
			w.WriteHeader(http.StatusCreated)
			w.Write(body)
			return
		}
		io.WriteString(w, `{"name": "Ünal 🙂", "age": 3}`)
	})
	mux.HandleFunc("/wrong", func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, `{"name": 1}`) })
	mux.HandleFunc("/missing", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		io.WriteString(w, " no such page\n")
	})
	mux.HandleFunc("/nothing", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) })
	mux.HandleFunc("/headers", func(w http.ResponseWriter, r *http.Request) {
		w.Header()["X-Two"] = []string{"b", "a"}
		w.Header().Set("X-ONE", "é")
	})
	mux.HandleFunc("/redirect", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/echo?from=redirect", http.StatusFound)
	})
	mux.HandleFunc("/circle", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/circle", http.StatusFound) })
	mux.HandleFunc("/hops/", func(w http.ResponseWriter, r *http.Request) {
		if n := len(r.URL.Path) - len("/hops/"); n < 15 { // more than Go follows by itself
			http.Redirect(w, r, r.URL.Path+"x", http.StatusFound)
			return
		}
		io.WriteString(w, "arrived")
	})
	mux.HandleFunc("/packed", func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
			t.Error("the client does not take gzip")
		}
		w.Header().Set("Content-Encoding", "gzip")
		z := gzip.NewWriter(w)
		io.WriteString(z, strings.Repeat("packed ", 3))
		z.Close()
	})
	mux.HandleFunc("/bytes", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("\xef\xbb\xbfa\xffb")) })
	stop := make(chan bool)
	defer close(stop)
	wait := func(r *http.Request) {
		select {
		case <-stop:
		case <-r.Context().Done():
		case <-time.After(10 * time.Second):
		}
	}
	mux.HandleFunc("/slow", func(w http.ResponseWriter, r *http.Request) { wait(r) })
	mux.HandleFunc("/half", func(w http.ResponseWriter, r *http.Request) { // the body does not end
		io.WriteString(w, "half")
		w.(http.Flusher).Flush()
		wait(r)
	})
	mux.HandleFunc("/broken", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "100")
		io.WriteString(w, "short")
	})
	server := localServer(t, mux)

	onBothTargets(t, `import Std:Http.Client (HttpError, NoAnswer, TimedOut, BadStatus, BadBody, Request, Response, errorText, fetch, getHeader, getJson, postJson, readJson, request, withBody, withHeader, withJson, withTimeout)
import Std:IO (println)
import Std:List (map, range, sum)
import Std:Parallel (pmap)
import Std:Process (spawn, receive, send, call)
import Std:Result (Result, Ok, Err)
import Std:String (startsWith)

server = "`+server.URL+`"

type User = { name : String, age : Int }

-- what is the same on both targets: the text in NoAnswer is not
shown : Result Response HttpError -> String
shown result =
    match result
        when Ok response ->
            "${response.status} ${response.body}"
        when Err e ->
            failed e

failed : HttpError -> String
failed e =
    match e
        when NoAnswer "" ->
            "nobody says why"
        when NoAnswer _ ->
            "no answer"
        when TimedOut | BadStatus _ | BadBody _ ->
            errorText e

ask method path = request method (server ++ path)

user : Result User HttpError -> String
user result =
    match result
        when Ok u ->
            "${u}"
        when Err e ->
            failed e

unit : Result () HttpError -> String
unit result =
    match result
        when Ok _ ->
            "()"
        when Err e ->
            failed e

older : String -> Result User HttpError
older path =
    let
        u <- getJson (server ++ path)
        response <- ask "POST" "/user" |> withJson { u | age = u.age + 1 } |> fetch
    in readJson response

main _ =
    let
        println (shown (ask "GET" "/echo?a=1&b=%20" |> fetch))
        println (shown (ask "post" "/echo" |> withBody "é\n🙂" |> withHeader "X-Name" "a" |> withHeader "x-name" "ß🙂" |> fetch))
        println (shown (ask "PUT" "/echo" |> withJson [1, 2] |> fetch))
        println (shown (ask "DELETE" "/echo" |> fetch))
        println (shown (ask "PATCH" "/echo" |> withBody "x" |> withHeader "Content-Type" "text/x" |> fetch))
        println (user (getJson (server ++ "/user")))
        println (user (postJson (server ++ "/user") (User "Bo" 7)))
        println (user (older "/user"))
        println (user (older "/wrong"))
        println (user (getJson (server ++ "/missing")))
        println (shown (ask "GET" "/missing" |> fetch))
        println (unit (getJson (server ++ "/nothing")))
        println (user (getJson (server ++ "/nothing")))
        println (match ask "GET" "/headers" |> fetch
            when Ok r ->
                "${getHeader "X-Two" r} ${getHeader "x-one" r} ${getHeader "none" r}"
            when Err e ->
                failed e)
        println (shown (ask "GET" "/redirect" |> fetch))
        println (shown (ask "POST" "/redirect" |> withBody "gone" |> fetch))
        println (shown (ask "GET" "/circle" |> fetch))
        println (shown (ask "GET" "/hops/" |> fetch))
        println (match ask "GET" "/packed" |> fetch
            when Ok r ->
                "${r.body} ${getHeader "content-encoding" r} ${getHeader "content-length" r}"
            when Err e ->
                failed e)
        println (shown (ask "GET" "/bytes" |> fetch))
        println (shown (ask "GET" "/slow" |> withTimeout 50 |> fetch))
        println (shown (ask "GET" "/half" |> withTimeout 200 |> fetch))
        println (shown (ask "GET" "/broken" |> fetch))
        println (shown (ask "GET" "/echo" |> withTimeout 0 |> fetch))
        println (shown (ask "GET" "/echo" |> withTimeout 9007199254740991 |> fetch))
        println (shown (ask "GET" "/echo" |> withBody "x" |> fetch))
        println (shown (ask "GET" "/echo" |> withHeader "a b" "x" |> fetch))
        println (shown (ask "GET" "/echo" |> withHeader "a" "x\ny" |> fetch))
        println (shown (ask "" "/echo" |> fetch))
        println (shown (request "GET" "/echo" |> fetch))
        println (shown (request "GET" "http://127.0.0.1:1/" |> fetch))
        println (shown (request "GET" "http://a:b@127.0.0.1:1/" |> fetch))
        println (shown (request "GET" "" |> fetch))
        -- several at once, and in an actor
        println "${range 1 30 |> pmap (\n -> postJson (server ++ "/user") n |> number) |> sum}"
        asker = spawn \me -> send (receive me) (shown (ask "GET" "/echo" |> fetch))
        println (call asker (\reply -> reply))
    in 0

number : Result Int HttpError -> Int
number result =
    match result
        when Ok n ->
            n
        when Err _ ->
            -1000
`, func(t *testing.T, r result) {
		want := `200 GET /echo a=1&b=%20 x= type= body=
200 POST /echo  x=ß🙂 type= body=é
🙂
200 PUT /echo  x= type=application/json body=[1, 2]
200 DELETE /echo  x= type= body=
200 PATCH /echo  x= type=text/x body=x
User { name = Ünal 🙂, age = 3 }
User { name = Bo, age = 7 }
User { name = Ünal 🙂, age = 4 }
the answer does not fit: name: expected a String
the server answered with the status 404: no such page
404  no such page

()
the answer does not fit: it is empty
Just b, a Just é Nothing
200 GET /echo from=redirect x= type= body=
200 GET /echo from=redirect x= type= body=
no answer
200 arrived
packed packed packed  Nothing Nothing
200 a` + "\ufffd" + `b
the server did not answer in time
the server did not answer in time
no answer
the server did not answer in time
200 GET /echo  x= type= body=
no answer
no answer
no answer
no answer
no answer
no answer
no answer
no answer
435
200 GET /echo  x= type= body=
`
		if r.exit != 0 || r.stderr != "" {
			t.Error(r)
		}
		wanted, got := strings.Split(want, "\n"), strings.Split(r.stdout, "\n")
		for i := range max(len(wanted), len(got)) {
			if i >= len(wanted) || i >= len(got) || wanted[i] != got[i] {
				t.Errorf("line %d: want %q\ngot %q", i+1, wanted[min(i, len(wanted)-1):], got[min(i, len(got)-1):])
				break
			}
		}
	})
}

// TestHTTPClientInAPage asks from the handler of a click. That cannot wait, but an actor can, and a URL without a server is one of the
// server of the page.
func TestHTTPClientInAPage(t *testing.T) {
	t.Parallel()
	r := runInPage(t, `import Std:Http.Client (HttpError, errorText, getJson)
import Std:Process (spawn)
import Std:Result (Result, Ok, Err)
import Page (onClick, show)

load : () -> String
load _ =
    match getJson "/api/numbers"
        when Ok [first|_] ->
            "first: ${first + 1}"
        when Ok [] ->
            "none"
        when Err e ->
            errorText e

main _ =
    let
        onClick "waits" (\_ -> show (load ()))
        onClick "asks" (\_ -> let _ = spawn (\_ -> show (load ())) in ())
    in 0
`, `
globalThis.fetch = async (url, { method, body }) => new Response(url === "/api/numbers" && method === "GET" && body === undefined ? "[41]" : "{}");
click("asks");
await wait(20);
console.log(page.text);
click("waits");
await wait(20);
`)
	want := "loaded: \nasks: nothing\nfirst: 42\nwaits: nothing\n"
	log := "in an event handler: error: call cannot wait here, because JavaScript called this code and has to go on first\n"
	if r.exit != 0 || r.stdout != want || r.stderr != log {
		t.Errorf("want\n%s%s%s", want, log, r)
	}
}
