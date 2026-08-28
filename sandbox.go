package main

import (
	"fmt"
	"net"
	"os"
	"os/signal"
	"sync/atomic"
	"syscall"
	"time"
)

func RunListener(port int) {
	ln, err := net.Listen("tcp", fmt.Sprintf("0.0.0.0:%d", port))
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: cannot listen on port %d: %v\n", port, err)
		return
	}
	defer ln.Close()

	fmt.Printf("Listening on 0.0.0.0:%d (TCP). Press Ctrl+C to stop.\n", port)

	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)

	var reqCount uint64

	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			n := atomic.AddUint64(&reqCount, 1)
			remote := conn.RemoteAddr().String()
			now := time.Now().Format("2006-01-02 15:04:05")

			fmt.Printf("[%s] Connection #%d from %s\n", now, n, remote)

			// Send simple HTTP 200 response if client sent HTTP request
			resp := "HTTP/1.1 200 OK\r\nContent-Type: text/plain\r\nConnection: close\r\n\r\nOK\n"
			conn.Write([]byte(resp))
			conn.Close()
		}
	}()

	<-sigChan
	fmt.Println("\nListener stopped.")
}
