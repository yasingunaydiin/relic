package main

import (
	"bytes"
	"crypto/rand"
	"crypto/subtle"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
)

//go:embed ui.html
var ui string

//go:embed icon.png
var icon []byte

// Everything the window shows. The window asks for it and sends what the user does; both run on this computer only.
type Model struct {
	mu                            sync.Mutex
	libs                          map[string]*Library
	console                       *Console
	t                             Transport
	place, busy, problem, message string
	part                          float64 // -1 when there's nothing to measure
	sending                       bool
	plan                          *Plan // what the user is looking at in the review
	looking                       map[string]bool
	lookedUp                      map[string]note
	queue                         sync.Mutex // one look-up at a time
	selected                      string
	idle                          int             // seconds since a window last asked for something
	windows                       map[string]bool // the open ones
	key, home, url                string
}
type note struct{ Text, Link, After string }

func newModel(home string) *Model {
	b := make([]byte, 24)
	rand.Read(b)
	return &Model{libs: map[string]*Library{}, console: gba, looking: map[string]bool{}, lookedUp: map[string]note{}, windows: map[string]bool{}, part: -1, key: hex.EncodeToString(b), home: home}
}
func (m *Model) backups() string { return filepath.Join(m.home, "Backups") }
func (m *Model) allChanges() (n int) {
	for _, l := range m.libs {
		n += l.changes()
	}
	return
}
func capital(s string) string {
	r := []rune(s)
	if len(r) > 0 {
		r[0] = unicode.ToUpper(r[0])
	}
	return string(r)
}

type gameView struct {
	Code, Title, Publisher, Released, Copyright, About, State string
	Players, Pages                                            int
	Cover, Details                                            string
}

func version(d []byte) string {
	if d == nil {
		return ""
	}
	h := fnv.New64a()
	h.Write(d)
	return fmt.Sprintf("%x", h.Sum64())
}

func (m *Model) state() any {
	m.mu.Lock()
	defer m.mu.Unlock()
	type con struct{ ID, Name string }
	var cs []con
	for _, c := range consoles {
		cs = append(cs, con{c.ID, c.Name})
	}
	s := map[string]any{"Consoles": cs, "Console": m.console.ID, "ConsoleName": m.console.Name, "Extensions": m.console.Extensions, "Place": m.place, "Busy": m.busy, "Part": m.part,
		"Problem": m.problem, "Message": m.message, "Sending": m.sending, "AllChanges": m.allChanges(), "Selected": m.selected, "Loaded": false}
	l := m.libs[m.console.ID]
	if l == nil {
		s["Address"], s["Cards"] = m.address(), cards()
		return s
	}
	games := []gameView{}
	for _, g := range l.games {
		v := gameView{Code: g.Code, Title: g.Title, Publisher: g.Publisher, Released: g.Released, Copyright: g.Copyright, About: g.About, Players: g.Players, Pages: pages(g.About), Cover: version(g.cover), Details: version(g.details)}
		if o := find(l.original, g.Code); o == nil {
			v.State = "New"
		} else if !g.same(o) {
			v.State = "Changed"
		}
		games = append(games, v)
	}
	looking, looked := map[string]bool{}, map[string]note{}
	for k := range m.looking {
		looking[k] = true
	}
	for k, v := range m.lookedUp {
		looked[k] = v
	}
	s["Loaded"], s["Games"], s["Changes"], s["BuiltIn"], s["Unlisted"], s["Looking"], s["LookedUp"] = true, games, l.changes(), l.builtIn, l.unlisted, looking, looked
	return s
}

func (m *Model) address() string {
	d, _ := os.ReadFile(filepath.Join(m.home, "address.txt"))
	return strings.TrimSpace(string(d))
}
func (m *Model) fail(err error) {
	m.mu.Lock()
	m.problem, m.busy, m.part, m.sending = capital(err.Error()), "", -1, false
	m.mu.Unlock()
}

// Reads a console's list in the background. m.mu is held by the caller.
func (m *Model) connect(t Transport, place string, c *Console) {
	m.busy, m.part = "Connecting…", -1
	go func() {
		l, err := load(c, t, nil, nil, func(s string) { m.mu.Lock(); m.busy = s; m.mu.Unlock() })
		if err != nil {
			m.fail(err)
			return
		}
		m.mu.Lock()
		m.t, m.place, m.console, m.busy, m.libs[c.ID] = t, place, c, "", l
		m.first()
		m.mu.Unlock()
	}()
}
func (m *Model) first() {
	m.selected = ""
	if l := m.libs[m.console.ID]; l != nil && len(l.games) > 0 {
		m.selected = l.games[0].Code
	}
}

// change replaces one game by an edited copy.
func (m *Model) change(id, code string, edit func(*Game)) bool {
	l := m.libs[id]
	if l == nil {
		return false
	}
	i := slices.IndexFunc(l.games, func(g *Game) bool { return g.Code == code })
	if i < 0 {
		return false
	}
	g := *l.games[i]
	edit(&g)
	l.games = slices.Clone(l.games)
	l.games[i] = &g
	return true
}

// One game at a time, because Wikipedia limits requests. Never replaces something typed or chosen by hand.
func (m *Model) lookUp(g *Game) {
	if m.looking[g.Code] {
		return
	}
	c, name := m.console, or(g.file, g.Title)
	blank := g.cover != nil && (bytes.Equal(g.cover, emptyCover(g.Title)) || bytes.Equal(g.cover, emptyCover(cleanTitle(name)))) // still RELIC's own coloured cover
	m.looking[g.Code] = true
	delete(m.lookedUp, g.Code)
	go func() {
		m.queue.Lock()
		defer func() { time.Sleep(time.Second); m.queue.Unlock() }()
		on, region := c.platforms(g.Code), c.region(name, g.rom)
		retitled := func() string { // the title, if it was changed by hand
			m.mu.Lock()
			defer m.mu.Unlock()
			if l := m.libs[c.ID]; l != nil {
				if now := find(l.games, g.Code); now != nil && now.Title != name && now.Title != cleanTitle(name) {
					return now.Title
				}
			}
			return ""
		}
		cover := ""
		if blank {
			d, err := findCover(name, on, region)
			if t := retitled(); err == nil && d == nil && t != "" {
				d, err = findCover(t, on, region)
			}
			if err == nil && d != nil {
				d, err = coverFrom(d)
			}
			if err != nil {
				cover = "Couldn't look for a cover. Try again later."
			} else if d == nil {
				cover = "No cover found: click the picture to choose one."
			} else {
				m.mu.Lock()
				m.change(c.ID, g.Code, func(x *Game) {
					if bytes.Equal(x.cover, g.cover) {
						x.cover, cover = d, "Cover from libretro."
					}
				})
				m.mu.Unlock()
			}
		}
		f, err := lookup(name, on, region)
		if t := retitled(); err == nil && f == nil && t != "" {
			f, err = lookup(t, on, region)
		}
		m.mu.Lock()
		defer m.mu.Unlock()
		n := note{Text: "Not found on Wikipedia. Fan-made games usually aren't, so fill in the description and date yourself."}
		if err != nil {
			n.Text = capital(err.Error())
		} else if f != nil {
			text, day := false, false
			m.change(c.ID, g.Code, func(x *Game) {
				if text = x.About == "" && f.about != ""; text {
					x.About = f.about
				}
				if day = f.released != "" && x.Released == g.Released; day {
					x.Released = f.released
				}
			})
			n = note{Text: "Nothing changed. Found on", Link: f.link()}
			switch {
			case text && day:
				n.Text = "Description and release date from"
			case text:
				n.Text = "Description from"
			case day:
				n.Text = "Release date from"
			}
			if f.released == "" {
				n.After = "Check the release date yourself."
			}
		}
		if n.Link != "" {
			n.After = strings.TrimSpace(n.After + " " + cover)
		} else {
			n.Text = strings.TrimSpace(n.Text + " " + cover)
		}
		delete(m.looking, g.Code)
		m.lookedUp[g.Code] = n
	}()
}

func (m *Model) send() error {
	l, t, p := m.libs[m.console.ID], m.t, m.plan
	if l == nil || p == nil || m.sending || m.busy != "" {
		return errors.New("There's nothing to send.")
	}
	snap := *l // edits during sending stay out of it
	backups := filepath.Join(m.backups(), time.Now().Format("2006-01-02 15.04.05"))
	m.plan, m.sending, m.busy, m.part = nil, true, "Sending…", 0
	go func() {
		show := func(s string, part float64) { m.mu.Lock(); m.busy, m.part = s, part; m.mu.Unlock() }
		if err := snap.send(p, t, backups, show); err != nil {
			m.fail(err)
			return
		}
		show("Reading the new list…", -1)
		n, err := load(snap.console, t, &snap, p, func(string) {})
		m.mu.Lock()
		defer m.mu.Unlock()
		m.busy, m.part, m.sending = "", -1, false
		if err != nil {
			delete(m.libs, snap.console.ID)
			m.message = "Everything was sent, but RELIC couldn't read the list again. Connect once more to go on."
			return
		}
		m.libs[snap.console.ID] = n
		if find(n.games, m.selected) == nil {
			m.first()
		}
		m.message = "Everything arrived. Open the " + snap.console.Name + " app on your Switch to see it.\n\nThe old lists are saved in RELIC's Backups folder."
	}()
	return nil
}

type change struct {
	Address, Folder, Console, Code, Field, Value string
	Number                                       int
	DeleteFiles                                  bool
}

func (m *Model) do(action string, r change) (any, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.busy != "" && action != "dismiss" && action != "edit" {
		return nil, errors.New("RELIC is still busy. Try again in a moment.")
	}
	l := m.libs[m.console.ID]
	switch action {
	case "dismiss":
		m.problem, m.message = "", ""
		return nil, nil
	case "backups":
		os.MkdirAll(m.backups(), 0o755)
		return nil, reveal(m.backups())
	case "connect":
		if r.Folder != "" {
			m.connect(Card{r.Folder}, "SD card", m.console)
			return nil, nil
		}
		a := strings.Trim(strings.TrimPrefix(strings.ToLower(strings.TrimSpace(r.Address)), "ftp://"), "/")
		if a == "" {
			return nil, errors.New("Type the address that the FTP app shows.")
		}
		if _, _, err := net.SplitHostPort(a); err != nil {
			a = net.JoinHostPort(a, "5000")
		}
		os.MkdirAll(m.home, 0o755)
		os.WriteFile(filepath.Join(m.home, "address.txt"), []byte(a), 0o644)
		m.connect(FTP{a}, a, m.console)
		return nil, nil
	case "open": // each console is read when it's first opened; unsent changes of the others are kept
		for _, c := range consoles {
			if c.ID == r.Console && c != m.console {
				if m.libs[c.ID] != nil {
					m.console = c
					m.first()
				} else if m.t != nil {
					m.connect(m.t, m.place, c)
				}
			}
		}
		return nil, nil
	}
	if l == nil {
		return nil, errors.New("Connect to your Switch first.")
	}
	switch action {
	case "select":
		m.selected = r.Code
	case "edit":
		m.change(m.console.ID, r.Code, func(g *Game) {
			switch r.Field {
			case "Title":
				g.Title = r.Value
			case "Publisher":
				g.Publisher = r.Value
			case "Copyright":
				g.Copyright = r.Value
			case "Released":
				if _, err := time.Parse("2006-01-02", r.Value); err == nil {
					g.Released = r.Value
				}
			case "About":
				g.About = strings.ReplaceAll(r.Value, "\r\n", "\n")
			case "Players":
				g.Players = max(1, min(4, r.Number))
			}
		})
	case "undo":
		if o := find(l.original, r.Code); o != nil {
			m.change(m.console.ID, r.Code, func(g *Game) { *g = *o })
			delete(m.lookedUp, r.Code)
		}
	case "remove":
		l.games = slices.DeleteFunc(slices.Clone(l.games), func(g *Game) bool { return g.Code == r.Code })
		delete(m.lookedUp, r.Code)
		m.first()
	case "discard":
		l.games = slices.Clone(l.original)
		m.first()
	case "disconnect":
		if m.allChanges() > 0 {
			return nil, errors.New("Send or discard your changes first.")
		}
		m.libs, m.t = map[string]*Library{}, nil
	case "lookup":
		if g := find(l.games, r.Code); g != nil {
			m.lookUp(g)
		}
	case "plan":
		m.plan = l.plan(r.DeleteFiles)
		type file struct {
			Name     string
			Size     int
			Replaces bool
		}
		up, del := []file{}, []string{}
		for _, u := range m.plan.uploads {
			up = append(up, file{filepath.Base(u.path), len(u.data), u.replaces})
		}
		for _, d := range m.plan.deletes {
			del = append(del, filepath.Base(d))
		}
		removed := slices.ContainsFunc(l.original, func(g *Game) bool { return find(l.games, g.Code) == nil })
		return map[string]any{"Notes": m.plan.notes, "Uploads": up, "Deletes": del, "Removed": removed}, nil
	case "send":
		return nil, m.send()
	default:
		return nil, errors.New("RELIC doesn't know this action.")
	}
	return nil, nil
}

// A file dropped on the window: a game, or a picture for one.
func (m *Model) file(kind, code, name string, d []byte) error {
	var pic []byte
	var err error
	switch kind {
	case "cover":
		pic, err = coverFrom(d)
	case "details":
		pic, err = detailsFrom(d)
	}
	if err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	l := m.libs[m.console.ID]
	if l == nil || m.busy != "" {
		return errors.New("RELIC is still busy. Try again in a moment.")
	}
	if kind != "game" {
		m.change(m.console.ID, code, func(g *Game) {
			if kind == "cover" {
				g.cover = pic
			} else {
				g.details = pic
			}
		})
		return nil
	}
	g, err := l.newGame(name, d)
	if err != nil {
		return err
	}
	l.games = append(slices.Clone(l.games), g)
	m.selected = g.Code
	m.lookUp(g)
	return nil
}

// Only answers this computer's own window: right address, right key.
func (m *Model) handler(host string) http.Handler {
	mux := http.NewServeMux()
	reply := func(w http.ResponseWriter, v any, err error) {
		w.Header().Set("Content-Type", "application/json")
		if err != nil {
			w.WriteHeader(400)
			v = map[string]string{"Error": capital(err.Error())}
		}
		json.NewEncoder(w).Encode(v)
	}
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; img-src 'self' data:; connect-src 'self'; frame-ancestors 'none'")
		w.Header().Set("Referrer-Policy", "no-referrer")
		io.WriteString(w, strings.ReplaceAll(ui, "RELIC_KEY", m.key))
	})
	mux.HandleFunc("GET /icon.png", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		w.Write(icon)
	})
	mux.HandleFunc("GET /state", func(w http.ResponseWriter, r *http.Request) { reply(w, m.state(), nil) })
	mux.HandleFunc("GET /picture", func(w http.ResponseWriter, r *http.Request) {
		m.mu.Lock()
		var d []byte
		if l := m.libs[r.FormValue("console")]; l != nil {
			if g := find(l.games, r.FormValue("code")); g != nil {
				if d = g.cover; r.FormValue("kind") == "details" {
					d = g.details
				}
			}
		}
		m.mu.Unlock()
		if d == nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "private, max-age=3600")
		w.Write(d)
	})
	mux.HandleFunc("POST /do/{action}", func(w http.ResponseWriter, r *http.Request) {
		var c change
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&c); err != nil {
			reply(w, nil, err)
			return
		}
		v, err := m.do(r.PathValue("action"), c)
		reply(w, v, err)
	})
	mux.HandleFunc("POST /file/{kind}", func(w http.ResponseWriter, r *http.Request) {
		d, err := io.ReadAll(io.LimitReader(r.Body, 64<<20+1))
		if err == nil && len(d) > 64<<20 {
			err = errors.New("This file is too big.")
		}
		if err == nil {
			err = m.file(r.PathValue("kind"), r.FormValue("code"), r.FormValue("name"), d)
		}
		reply(w, nil, err)
	})
	mux.HandleFunc("POST /bye", func(w http.ResponseWriter, r *http.Request) {
		m.mu.Lock()
		if delete(m.windows, r.FormValue("window")); len(m.windows) == 0 {
			m.idle = 1000
		}
		m.mu.Unlock()
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if subtle.ConstantTimeCompare([]byte(r.URL.Query().Get("key")), []byte(m.key)) != 1 || r.Host != host {
			http.Error(w, "Open RELIC again.", 403)
			return
		}
		if r.URL.Path != "/bye" {
			m.mu.Lock()
			if m.idle = 0; r.FormValue("window") != "" {
				m.windows[r.FormValue("window")] = true
			}
			m.mu.Unlock()
		}
		mux.ServeHTTP(w, r)
	})
}
