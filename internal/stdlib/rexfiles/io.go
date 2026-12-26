//go:build ignore

package main

import (
	rexbufio "bufio"
	rexfmt "fmt"
	rexos "os"
	rexstrings "strings"
	rexsync "sync"
)

func Std_IO_write(text string) any {
	rexfmt.Print(text)
	return nil
}

func Std_IO_writeLine(text string) any {
	rexfmt.Println(text)
	return nil
}

// Std_IO_input reads more than one line at once, so it keeps what comes after a line for the next call. Several actors can
// read lines.
var (
	Std_IO_input   = rexbufio.NewReader(rexos.Stdin)
	Std_IO_reading rexsync.Mutex
)

func Std_IO_readLine(prompt string) *string {
	rexfmt.Print(prompt)
	Std_IO_reading.Lock()
	defer Std_IO_reading.Unlock()
	line, err := Std_IO_input.ReadString('\n')
	if err != nil && line == "" {
		return nil
	}
	if text, ok := rexstrings.CutSuffix(line, "\n"); ok {
		line = rexstrings.TrimSuffix(text, "\r")
	}
	return &line
}

func Std_IO_readFile(path string) (string, error) {
	data, err := rexos.ReadFile(path)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func Std_IO_writeFile(path, content string) error {
	return rexos.WriteFile(path, []byte(content), 0644)
}

func Std_IO_appendFile(path, content string) error {
	f, err := rexos.OpenFile(path, rexos.O_APPEND|rexos.O_CREATE|rexos.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.WriteString(content)
	return err
}

func Std_IO_fileExists(path string) bool {
	_, err := rexos.Stat(path)
	return err == nil
}

func Std_IO_listDir(path string) (*RexList, error) {
	entries, err := rexos.ReadDir(path)
	if err != nil {
		return nil, err
	}
	var list *RexList
	for i := len(entries) - 1; i >= 0; i-- {
		list = &RexList{Head: entries[i].Name(), Tail: list}
	}
	return list, nil
}
