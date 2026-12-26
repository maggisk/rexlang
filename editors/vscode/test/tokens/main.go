// Command tokens writes what the lexer makes of Rex files as JSON, for the test that compares the grammar with it.
// It reads the paths from stdin, one in each line. A file that the lexer rejects has no tokens.
package main

import (
	"bufio"
	"encoding/json"
	"log"
	"os"

	"github.com/maggisk/rexlang/internal/lexer"
)

// A token has the numbers of the lexer: lines and columns from 1, columns in characters, and the end after the last one.
type token struct {
	Kind                       string
	Line, Col, EndLine, EndCol int32
}

type file struct {
	Path   string
	Tokens []token
}

func main() {
	files := []file{}
	paths := bufio.NewScanner(os.Stdin)
	for paths.Scan() {
		source, err := os.ReadFile(paths.Text())
		if err != nil {
			log.Fatal(err)
		}
		f := file{Path: paths.Text()}
		if tokens, err := lexer.Tokenize(string(source)); err == nil {
			f.Tokens = flat(tokens, []token{})
		}
		files = append(files, f)
	}
	if err := json.NewEncoder(os.Stdout).Encode(files); err != nil {
		log.Fatal(err)
	}
}

// flat adds tokens to a list, and after a string those of the expressions in it.
func flat(tokens []lexer.Token, to []token) []token {
	for _, t := range tokens {
		if t.Kind == lexer.TokEOF {
			continue
		}
		to = append(to, token{t.Kind, t.At.Line, t.At.Col, t.At.EndLine, t.At.EndCol})
		var parts []lexer.InterpPart
		switch value := t.Value.(type) {
		case []lexer.InterpPart:
			parts = value
		case lexer.TaggedInterpValue:
			parts = value.Parts
		}
		for _, part := range parts {
			to = flat(part.Tokens, to)
		}
	}
	return to
}
