package main

import (
	"encoding/json"
	"errors"
	"io"
	"net"
	"time"
)

const monitorPort = 7717

type monitorEvent struct {
	Time    time.Time `json:"time"`
	URL     string    `json:"url"`
	Address string    `json:"address,omitempty"` // address inside a redirect link, if that decided the browser
	App     string    `json:"app,omitempty"`     // set instead of the browser
	Browser string    `json:"browser"`
	Profile string    `json:"profile"`
	Rule    string    `json:"rule"` // empty = no rule matched, default browser used
}

// broadcastToMonitor sends a URL open event to any running monitor session.
// Fire-and-forget over UDP — if no monitor is listening this is a no-op.
func broadcastToMonitor(event monitorEvent) {
	data, err := json.Marshal(event)
	if err != nil {
		return
	}
	conn, err := net.DialUDP("udp4", nil, &net.UDPAddr{
		IP:   net.IPv4(127, 0, 0, 1),
		Port: monitorPort,
	})
	if err != nil {
		return
	}
	defer conn.Close()
	conn.SetWriteDeadline(time.Now().Add(50 * time.Millisecond))
	conn.Write(data)
}

// listenForEvents passes each opened URL to send until the listener is closed.
func listenForEvents(send func(monitorEvent)) (io.Closer, error) {
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{
		IP:   net.IPv4(127, 0, 0, 1),
		Port: monitorPort,
	})
	if err != nil {
		return nil, err
	}
	go func() {
		buf := make([]byte, 65535)
		for {
			n, _, err := conn.ReadFromUDP(buf)
			if errors.Is(err, net.ErrClosed) {
				return
			}
			var event monitorEvent
			if err == nil && json.Unmarshal(buf[:n], &event) == nil {
				send(event)
			}
		}
	}()
	return conn, nil
}
