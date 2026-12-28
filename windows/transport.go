package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Entry struct {
	name   string
	size   int
	folder bool
}

// Where the SD card is: over FTP, or connected to this computer.
type Transport interface {
	list(p string) ([]Entry, error)
	get(p string) ([]byte, error)
	put(d []byte, p string) error
	remove(p string) error
}

type Card struct{ root string }

func (c Card) at(p string) string { return filepath.Join(c.root, filepath.FromSlash(p)) }
func (c Card) list(p string) ([]Entry, error) {
	all, err := os.ReadDir(c.at(p))
	if err != nil {
		return nil, err
	}
	var out []Entry
	for _, e := range all {
		if strings.HasPrefix(e.Name(), ".") {
			continue
		}
		i, err := e.Info()
		if err != nil {
			return nil, err
		}
		out = append(out, Entry{e.Name(), int(i.Size()), i.IsDir()})
	}
	return out, nil
}
func (c Card) get(p string) ([]byte, error) { return os.ReadFile(c.at(p)) }
func (c Card) put(d []byte, p string) error {
	to := c.at(p)
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}
	f, err := os.Create(to)
	if err != nil {
		return err
	}
	_, err = f.Write(d)
	return errors.Join(err, f.Sync(), f.Close()) // really on the card, not only in memory
}
func (c Card) remove(p string) error { return os.Remove(c.at(p)) }

// The FTP app on the Switch crashes when it gets too much at once: one transfer at a time, with a short rest after each.
type FTP struct{ host string } // address:port
var turn sync.Mutex

var rest = 250 * time.Millisecond

const patience = 20 * time.Second // gives up when a transfer stands still for this long

type ftpConn struct {
	c net.Conn
	r *bufio.Reader
}

func (f FTP) session(work func(*ftpConn) error) error {
	turn.Lock()
	defer func() { time.Sleep(rest); turn.Unlock() }()
	c, err := net.DialTimeout("tcp", f.host, 8*time.Second)
	if err != nil {
		return fmt.Errorf("Can't reach the Switch at %s. Is the FTP app open on it, and is the address right?", f.host)
	}
	defer c.Close()
	s := &ftpConn{c, bufio.NewReader(c)}
	if err = s.expect(2); err == nil {
		var n int
		if n, _, err = s.say("USER anonymous"); err == nil && n/100 == 3 {
			n, _, err = s.say("PASS relic@example.com")
		}
		if err == nil && n/100 != 2 {
			err = errors.New("The FTP app on the Switch asks for a password. Turn that off in its settings.")
		}
	}
	if err == nil {
		err = work(s)
	}
	if err == nil {
		s.say("QUIT")
		c.SetReadDeadline(time.Now().Add(500 * time.Millisecond))
		io.Copy(io.Discard, c) // until the Switch has closed it too, so the next one never overlaps
	}
	var t net.Error
	if errors.As(err, &t) || errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return errors.New("The connection to the Switch was lost.")
	}
	return err
}
func (s *ftpConn) reply() (int, string, error) {
	var code, text string
	for {
		s.c.SetReadDeadline(time.Now().Add(patience))
		l, err := s.r.ReadString('\n')
		if err != nil {
			return 0, "", err
		}
		l = strings.TrimRight(l, "\r\n")
		if len(l) < 3 {
			continue
		}
		if code == "" {
			code = l[:3]
		}
		if text = l; l[:3] == code && (len(l) == 3 || l[3] == ' ') {
			break
		}
	}
	n, err := strconv.Atoi(code)
	return n, text, err
}
func (s *ftpConn) expect(class int) error {
	n, text, err := s.reply()
	if err == nil && n/100 != class {
		err = fmt.Errorf("The FTP app on the Switch answered: %s", text)
	}
	return err
}
func (s *ftpConn) say(line string) (int, string, error) {
	if strings.ContainsAny(line, "\r\n") {
		return 0, "", errors.New("This file name can't be sent.")
	}
	s.c.SetWriteDeadline(time.Now().Add(patience))
	if _, err := io.WriteString(s.c, line+"\r\n"); err != nil {
		return 0, "", err
	}
	return s.reply()
}
func (s *ftpConn) must(line string, class int) error {
	n, text, err := s.say(line)
	if err == nil && n/100 != class {
		err = fmt.Errorf("The FTP app on the Switch answered: %s", text)
	}
	return err
}

// Goes into a folder step by step, making the ones that don't exist when asked to.
func (s *ftpConn) enter(dir string, make bool) error {
	for _, d := range strings.Split(strings.Trim(dir, "/"), "/") {
		if d == "" || d == "." {
			continue
		}
		n, _, err := s.say("CWD " + d)
		if err != nil {
			return err
		}
		if n/100 == 2 {
			continue
		}
		if !make {
			return fmt.Errorf("The folder %s isn't on the card.", dir)
		}
		if _, _, err = s.say("MKD " + d); err != nil {
			return err
		}
		if err = s.must("CWD "+d, 2); err != nil {
			return err
		}
	}
	return nil
}

var epsv = regexp.MustCompile(`\(\|\|\|(\d+)\|\)`)
var pasv = regexp.MustCompile(`(\d+),(\d+),(\d+),(\d+),(\d+),(\d+)`)

// Opens the second connection that carries a file or a list, and starts it with a command.
func (s *ftpConn) data(command string) (net.Conn, error) {
	if err := s.must("TYPE I", 2); err != nil {
		return nil, err
	}
	n, text, err := s.say("EPSV")
	if err != nil {
		return nil, err
	}
	port := 0
	if m := epsv.FindStringSubmatch(text); n == 229 && m != nil {
		port, _ = strconv.Atoi(m[1])
	} else if n, text, err = s.say("PASV"); err != nil {
		return nil, err
	} else if m := pasv.FindStringSubmatch(text); n == 227 && m != nil {
		a, _ := strconv.Atoi(m[5])
		b, _ := strconv.Atoi(m[6])
		port = a<<8 | b
	}
	if port == 0 {
		return nil, fmt.Errorf("The FTP app on the Switch answered: %s", text)
	}
	host, _, _ := net.SplitHostPort(s.c.RemoteAddr().String())
	c, err := net.DialTimeout("tcp", net.JoinHostPort(host, strconv.Itoa(port)), 8*time.Second)
	if err != nil {
		return nil, err
	}
	if err = s.must(command, 1); err != nil {
		c.Close()
		return nil, err
	}
	return c, nil
}
func (s *ftpConn) receive(command string) ([]byte, error) {
	c, err := s.data(command)
	if err != nil {
		return nil, err
	}
	defer c.Close()
	var out []byte
	buf := make([]byte, 64<<10)
	for {
		c.SetReadDeadline(time.Now().Add(patience))
		n, err := c.Read(buf)
		out = append(out, buf[:n]...)
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
	}
	return out, s.expect(2)
}
func (f FTP) list(p string) (out []Entry, err error) {
	err = f.session(func(s *ftpConn) error {
		if err := s.enter(p, false); err != nil {
			return err
		}
		d, err := s.receive("LIST")
		for _, l := range strings.Split(string(d), "\n") {
			if e, ok := listLine(strings.TrimRight(l, "\r")); ok {
				out = append(out, e)
			}
		}
		return err
	})
	return
}

// "-rw-rw-rw- 1 Switch Switch 4096 Jan  1 1970 name with spaces"
func listLine(l string) (Entry, bool) {
	rest, f := l, make([]string, 0, 8)
	for len(f) < 8 {
		rest = strings.TrimLeft(rest, " ")
		i := strings.IndexByte(rest, ' ')
		if i < 0 {
			return Entry{}, false
		}
		f, rest = append(f, rest[:i]), rest[i:]
	}
	name := strings.TrimLeft(rest, " ")
	size, _ := strconv.Atoi(f[4])
	return Entry{name, size, f[0][0] == 'd'}, name != "" && name[0] != '.' && !strings.ContainsAny(name, "/\\")
}
func (f FTP) get(p string) (d []byte, err error) {
	err = f.session(func(s *ftpConn) (err error) {
		if err = s.enter(path.Dir(p), false); err == nil {
			d, err = s.receive("RETR " + path.Base(p))
		}
		return
	})
	return
}
func (f FTP) put(d []byte, p string) error {
	return f.session(func(s *ftpConn) error {
		if err := s.enter(path.Dir(p), true); err != nil {
			return err
		}
		c, err := s.data("STOR " + path.Base(p))
		if err != nil {
			return err
		}
		for len(d) > 0 {
			n := min(len(d), 64<<10)
			c.SetWriteDeadline(time.Now().Add(patience))
			if _, err := c.Write(d[:n]); err != nil {
				c.Close()
				return err
			}
			d = d[n:]
		}
		if err := c.Close(); err != nil {
			return err
		}
		return s.expect(2)
	})
}
func (f FTP) remove(p string) error {
	return f.session(func(s *ftpConn) error { return s.must("DELE /"+strings.TrimLeft(p, "/"), 2) })
}
