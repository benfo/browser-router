package main

import (
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/url"
	"strings"
	"time"
)

const monitorPort = 7717

type monitorEvent struct {
	Time    time.Time `json:"time"`
	URL     string    `json:"url"`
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

// suggestPatterns generates candidate rule patterns from a parsed URL.
func suggestPatterns(u *url.URL) []string {
	var out []string
	host := strings.ToLower(u.Hostname())
	if host == "" {
		return nil
	}
	parts := strings.Split(host, ".")

	// host:port — most specific, suggest first for localhost-style URLs
	if u.Port() != "" {
		out = append(out, strings.ToLower(u.Host))
	}

	// exact host
	out = append(out, host)

	// wildcard domain — only when there's a meaningful subdomain
	// (skip for bare domains like "localhost" or IPs)
	if len(parts) > 2 && !isIP(host) {
		out = append(out, "*."+strings.Join(parts[1:], "."))
	}

	// host + first path segment (when path is meaningful)
	path := strings.Trim(u.Path, "/")
	if path != "" {
		segments := strings.SplitN(path, "/", 2)
		if segments[0] != "" {
			if p := host + "/" + segments[0]; validatePattern(p) == nil {
				out = append(out, p)
			}
		}
	}

	return out
}

func isIP(host string) bool {
	return net.ParseIP(host) != nil
}
