//go:build ignore

package main

import (
	rexfmt "fmt"
	rexio "io"
	rexnet "net"
)

func Std_Net_tcpListen(port int64) (any, error) {
	ln, err := rexnet.Listen("tcp", rexfmt.Sprintf(":%d", port))
	if err != nil {
		return nil, err
	}
	actualPort := int64(ln.Addr().(*rexnet.TCPAddr).Port)
	return Tuple2{F0: ln, F1: actualPort}, nil
}

func Std_Net_tcpAccept(listener any) (any, error) {
	ln := listener.(rexnet.Listener)
	conn, err := ln.Accept()
	if err != nil {
		return nil, err
	}
	return conn, nil
}

func Std_Net_tcpConnect(host string, port int64) (any, error) {
	conn, err := rexnet.Dial("tcp", rexfmt.Sprintf("%s:%d", host, port))
	if err != nil {
		return nil, err
	}
	return conn, nil
}

func Std_Net_tcpRead(conn any) (string, error) {
	c := conn.(rexnet.Conn)
	buf := make([]byte, 4096)
	n, err := c.Read(buf)
	if err != nil {
		if err == rexio.EOF {
			return "", rexfmt.Errorf("EOF")
		}
		return "", err
	}
	return string(buf[:n]), nil
}

func Std_Net_tcpWrite(conn any, data string) error {
	c := conn.(rexnet.Conn)
	_, err := c.Write([]byte(data))
	return err
}

func Std_Net_tcpClose(conn any) error {
	return conn.(rexnet.Conn).Close()
}

func Std_Net_tcpCloseListener(listener any) error {
	return listener.(rexnet.Listener).Close()
}
