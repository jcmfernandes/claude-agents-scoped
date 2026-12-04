// Proxy for the Claude Code daemon's control socket that drops jobs whose
// cwd is outside the given roots from its replies.  `claude agents` lists
// live sessions from these replies, not from the state dirs.  The protocol
// is one JSON message per line, until an attach turns a connection into a
// raw terminal stream; everything else passes through untouched.
//
// usage: proxy UPSTREAM LISTEN ROOT...
package main

import (
	"bufio"
	"encoding/json"
	"io"
	"log"
	"net"
	"os"
	"strings"
)

func main() {
	if len(os.Args) < 4 {
		log.Fatal("usage: proxy UPSTREAM LISTEN ROOT...")
	}
	var roots []string
	for _, p := range os.Args[3:] {
		roots = append(roots, strings.TrimRight(p, "/"))
	}
	ln, err := net.Listen("unix", os.Args[2])
	if err != nil {
		log.Fatal(err)
	}
	for {
		c, err := ln.Accept()
		if err != nil {
			log.Fatal(err)
		}
		go serve(c, os.Args[1], roots)
	}
}

func serve(c net.Conn, upstream string, roots []string) {
	defer c.Close()
	u, err := net.Dial("unix", upstream)
	if err != nil {
		return
	}
	defer u.Close()
	cr := bufio.NewReader(c)
	req, err := cr.ReadBytes('\n')
	if err != nil {
		return
	}
	if _, err := u.Write(req); err != nil {
		return
	}
	go func() {
		io.Copy(u, cr)
		u.(*net.UnixConn).CloseWrite()
	}()
	// An attach turns the connection into a raw terminal stream.
	var op struct {
		Op string `json:"op"`
	}
	if json.Unmarshal(req, &op) == nil && op.Op == "attach" {
		io.Copy(c, u)
		return
	}
	r := bufio.NewReader(u)
	for {
		line, err := r.ReadBytes('\n')
		if len(line) > 0 {
			if _, err := c.Write(filter(line, roots)); err != nil {
				return
			}
		}
		if err != nil {
			return
		}
	}
}

// filter drops out-of-scope entries from a reply's "jobs" list.
func filter(line []byte, roots []string) []byte {
	var msg map[string]json.RawMessage
	if json.Unmarshal(line, &msg) != nil {
		return line
	}
	var jobs []json.RawMessage
	if raw, ok := msg["jobs"]; !ok || json.Unmarshal(raw, &jobs) != nil {
		return line
	}
	kept := jobs[:0]
	for _, j := range jobs {
		var job struct {
			Cwd string `json:"cwd"`
		}
		if json.Unmarshal(j, &job) != nil || job.Cwd == "" || under(job.Cwd, roots) {
			kept = append(kept, j)
		}
	}
	msg["jobs"], _ = json.Marshal(kept)
	out, _ := json.Marshal(msg)
	return append(out, '\n')
}

func under(cwd string, roots []string) bool {
	for _, p := range roots {
		if cwd == p || strings.HasPrefix(cwd, p+"/") {
			return true
		}
	}
	return false
}
