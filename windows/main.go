// RELIC for Windows. The window is a page shown by Edge; everything else happens in this program.
package main

import (
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

const lock = "127.0.0.1:47831" // held by the RELIC that is running, so two of them never send at once

func main() {
	folder, quiet, home := flag.String("folder", "", "open this SD card or folder"), flag.Bool("no-window", false, "only print the address, for tests"), flag.String("home", "", "keep settings and backups here")
	flag.Parse()
	if *home == "" {
		d, err := os.UserConfigDir()
		if err != nil {
			d = os.TempDir()
		}
		*home = filepath.Join(d, "RELIC")
	}
	m := newModel(*home)
	if !*quiet {
		one, err := net.Listen("tcp", lock)
		if err != nil { // already running: ask it to show its window
			if c, err := net.DialTimeout("tcp", lock, 2*time.Second); err == nil {
				c.Write([]byte("show"))
				c.Close()
				return
			}
			alert("RELIC couldn't start, because another program is in the way. Restart your computer and try again.")
			return
		}
		defer one.Close()
		go func() {
			for {
				c, err := one.Accept()
				if err != nil {
					return
				}
				b := make([]byte, 4)
				c.SetReadDeadline(time.Now().Add(time.Second))
				if n, _ := c.Read(b); string(b[:n]) == "show" {
					m.show()
				}
				c.Close()
			}
		}()
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		alert("RELIC couldn't start: " + err.Error())
		return
	}
	host := l.Addr().String()
	m.url = "http://" + host + "/?key=" + m.key
	if *folder != "" {
		m.mu.Lock()
		m.connect(Card{*folder}, "SD card", m.console)
		m.mu.Unlock()
	}
	go http.Serve(l, m.handler(host))
	if *quiet {
		fmt.Println(m.url)
	} else {
		m.show()
	}
	// Stops when the last window is closed. If windows only went silent, unsent changes are kept: opening RELIC again shows them.
	for {
		time.Sleep(time.Second)
		m.mu.Lock()
		if m.idle++; m.idle == 1000 { // 1000 means closed
			m.idle = 181
		}
		done := (m.idle > 180 && m.idle < 1000 && m.allChanges() == 0 || m.idle > 1005) && !m.sending
		m.mu.Unlock()
		if done {
			return
		}
	}
}

func (m *Model) show() {
	if err := openWindow(m.url); err != nil {
		alert("RELIC couldn't open its window. Open this address in your browser:\n\n" + m.url)
	}
}
