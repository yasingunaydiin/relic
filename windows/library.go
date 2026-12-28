package main

import (
	"bytes"
	"crypto/sha1"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
)

type Game struct {
	Code, Title, Publisher, Released, Copyright, About string
	Players, Saves                                     int
	cover, details                                     []byte
	rom                                                []byte // only for games that aren't on the Switch yet
	file, kind                                         string // its file name without ending, and the ending
}

func (g *Game) folder() string   { return "romfs/titles/" + g.Code }
func (g *Game) aboutKey() string { return "META_TITLE_COMMENT_" + strings.ReplaceAll(g.Code, "-", "_") }
func (g *Game) same(o *Game) bool {
	return o != nil && g.Code == o.Code && g.Title == o.Title && g.Publisher == o.Publisher && g.Released == o.Released && g.Copyright == o.Copyright && g.About == o.About &&
		g.Players == o.Players && g.Saves == o.Saves && bytes.Equal(g.cover, o.cover) && bytes.Equal(g.details, o.details) && (g.rom == nil) == (o.rom == nil)
}

// One file to send. old is what it replaces.
type Upload struct {
	path     string
	data     []byte
	replaces bool
	old      []byte
}
type Plan struct {
	uploads []Upload
	deletes []string
	notes   []string
}

func (p *Plan) touches(folder string) bool {
	return slices.ContainsFunc(p.uploads, func(u Upload) bool { return strings.HasPrefix(u.path, folder+"/") }) ||
		slices.ContainsFunc(p.deletes, func(d string) bool { return strings.HasPrefix(d, folder+"/") })
}

const listPath = "romfs/titles/lclassics.titlesdb"
const textFolder = "romfs/bootapp/resources/strings"
const placeholder = "Add a description of the game here."

// A Library is never changed after loading, except for its games, which are replaced and not edited in place.
type Library struct {
	console         *Console
	listData        []byte
	list            *JSON
	textData        map[string][]byte // by path
	texts           map[string]*JSON
	original, games []*Game
	files           map[string][]string // what each game's folder on the Switch holds
	unlisted        []string            // folders that no game in the list uses
	builtIn         int
}

func find(games []*Game, code string) *Game {
	for _, g := range games {
		if g.Code == code {
			return g
		}
	}
	return nil
}
func or(s, other string) string {
	if s == "" {
		return other
	}
	return s
}

// Reads everything except the games themselves. After a send, only the folders that were sent to are looked at again.
func load(c *Console, t Transport, last *Library, sent *Plan, progress func(string)) (*Library, error) {
	l := &Library{console: c, textData: map[string][]byte{}, texts: map[string]*JSON{}, files: map[string][]string{}}
	base := c.base() + "/"
	progress("Reading the game list…")
	var err error
	if l.listData, err = t.get(base + listPath); err != nil {
		return nil, fmt.Errorf("Couldn't read the %s game list. RELIC needs the app's own game list on the card. The README explains how to get it there.\n\n%w", c.Name, err)
	}
	if l.list, err = parseJSON(l.listData); err != nil {
		return nil, err
	}
	titles := l.list.get("titles")
	if titles == nil || titles.kind != '{' {
		return nil, errors.New("The game list has a format RELIC doesn't know.")
	}
	langs, err := t.list(base + textFolder)
	if err != nil {
		return nil, err
	}
	for _, lang := range langs {
		if !lang.folder {
			continue
		}
		p := textFolder + "/" + lang.name + "/strings.lng"
		d, err := t.get(base + p)
		if err != nil {
			return nil, err
		}
		l.textData[p] = d
		if l.texts[p], err = parseJSON(d); err != nil {
			return nil, err
		}
	}
	all, err := t.list(base + "romfs/titles")
	if err != nil {
		return nil, err
	}
	all = slices.DeleteFunc(all, func(e Entry) bool { return !e.folder })
	for n, e := range all {
		code := e.name
		var inside []Entry
		reuse := false
		if last != nil && sent != nil && !sent.touches("romfs/titles/"+code) {
			l.files[code], reuse = last.files[code]
		}
		if !reuse {
			if inside, err = t.list(base + "romfs/titles/" + code); err != nil {
				return nil, err
			}
			l.files[code] = nil
			for _, f := range inside {
				if !f.folder {
					l.files[code] = append(l.files[code], f.name)
				}
			}
		}
		x := titles.get(code)
		if x == nil {
			if len(l.files[code]) > 0 {
				l.unlisted = append(l.unlisted, code)
			}
			continue
		}
		progress(fmt.Sprintf("Reading game %d of %d…", n+1, len(all)))
		g := &Game{Code: code, Title: code, Publisher: x.get("publisher").str(), Released: x.get("release_date").str(), Copyright: x.get("copyright").str(),
			Players: x.get("players_count").num(1), Saves: x.get("save_count").num(1)}
		if t := x.get("title"); t != nil && t.kind == '"' {
			g.Title = t.s
		}
		for _, k := range sortedKeys(l.texts) {
			if s := l.texts[k].get("strings").get(g.aboutKey()); s != nil && s.kind == '"' && !strings.HasPrefix(s.s, placeholder) {
				g.About = unwrap(s.s)
				break
			}
		}
		var known *Game
		if last != nil {
			known = find(last.games, code) // pictures we just sent don't have to be fetched again
		}
		picture := func(name string, have []byte) ([]byte, error) {
			for _, f := range inside {
				if f.name == name {
					if have != nil && len(have) == f.size {
						return have, nil
					}
					return t.get(base + g.folder() + "/" + name)
				}
			}
			return nil, nil
		}
		if known != nil && reuse {
			g.cover, g.details = known.cover, known.details
		} else {
			var a, b []byte
			if known != nil {
				a, b = known.cover, known.details
			}
			if g.cover, err = picture(code+".png", a); err != nil {
				return nil, err
			}
			if g.details, err = picture(code+"-details.png", b); err != nil {
				return nil, err
			}
		}
		l.original = append(l.original, g)
	}
	sort.SliceStable(l.original, func(a, b int) bool { return fold(l.original[a].Title) < fold(l.original[b].Title) })
	l.games, l.builtIn = slices.Clone(l.original), len(titles.keys)-len(l.original)
	return l, nil
}
func sortedKeys[V any](m map[string]V) []string {
	k := make([]string, 0, len(m))
	for x := range m {
		k = append(k, x)
	}
	sort.Strings(k)
	return k
}

var goodCode = regexp.MustCompile(`^[A-Z0-9]{4}$`)

// Makes a game from a game file, with a code nobody uses yet.
func (l *Library) newGame(file string, d []byte) (*Game, error) {
	c, name := l.console, path.Base(strings.ReplaceAll(file, `\`, "/"))
	kind := strings.ToLower(strings.TrimPrefix(path.Ext(name), "."))
	if !slices.Contains(c.Extensions, kind) || len(d) > c.maxSize || !c.isGame(d) {
		return nil, fmt.Errorf("“%s” isn't a %s game. Zip files have to be unpacked first.", name, c.Name)
	}
	taken := map[string]bool{} // the same game may not exist twice, whatever its region letter
	add := func(s string) { taken[s[:min(6, len(s))]] = true }
	for _, k := range l.list.get("titles").keys {
		add(k)
	}
	for _, g := range l.games {
		add(g.Code)
	}
	for k := range l.files {
		add(k)
	}
	tries := []string{c.code(d)}
	for hash := fmt.Sprintf("%X", sha1.Sum(d)); len(hash) >= 4; hash = hash[1:] {
		tries = append(tries, hash[:4])
	}
	for _, x := range tries {
		if !goodCode.MatchString(x) || taken[c.prefix[kind]+"-"+x] {
			continue
		}
		g := &Game{Code: c.prefix[kind] + "-" + x + "_e", Publisher: "Nintendo", Released: "2001-01-01", Copyright: "©Nintendo", Players: 1, Saves: 1, rom: d, kind: kind, file: strings.TrimSuffix(name, path.Ext(name))}
		g.Title = cleanTitle(g.file)
		g.cover = emptyCover(g.Title)
		if g.details = l.usualDetails(c.prefix[kind]); g.details == nil {
			g.details = emptyDetails(c.Name)
		}
		return g, nil
	}
	return nil, errors.New("Couldn't find a free code for this game.")
}

// The details picture that most added games of this kind on the card share: the console's standard one. RELIC can't bring that picture itself, it's Nintendo's.
func (l *Library) usualDetails(letter string) []byte {
	count, most, best := map[string]int{}, 1, ""
	for _, g := range l.original {
		if strings.HasPrefix(g.Code, letter+"-") && g.details != nil {
			k := string(g.details)
			if count[k]++; count[k] > most {
				most, best = count[k], k
			}
		}
	}
	if best == "" {
		return nil
	}
	return []byte(best)
}

func (l *Library) changes() (n int) {
	for _, g := range l.games {
		if !g.same(find(l.original, g.Code)) {
			n++
		}
	}
	for _, o := range l.original {
		if find(l.games, o.Code) == nil {
			n++
		}
	}
	return
}

// Everything that has to happen on the Switch to go from the original list to the edited one.
func (l *Library) plan(deleteFiles bool) *Plan {
	p, titles, texts := &Plan{}, l.list.get("titles"), map[string]*JSON{}
	for k, v := range l.texts {
		texts[k] = v
	}
	for _, g := range l.games {
		old := find(l.original, g.Code)
		if g.same(old) {
			continue
		}
		isNew := old == nil
		if isNew {
			p.notes = append(p.notes, "Add "+g.Title)
			old = &Game{Players: -1, Saves: -1, Title: "\x00", Publisher: "\x00", Released: "\x00", Copyright: "\x00"} // differs in everything
		} else {
			p.notes = append(p.notes, "Change "+g.Title)
		}
		e := titles.get(g.Code)
		if e == nil {
			e = l.template(g.Code, g.kind)
		}
		set := func(k string, v *JSON) {
			if was := e.get(k); was == nil || was.text() != v.text() {
				e = e.with(k, v)
			}
		}
		if g.Title != old.Title {
			set("title", str(g.Title))
			set("title_ko", str(g.Title))
			set("sort_title", str(strings.ToLower(g.Title)))
		}
		if g.Publisher != old.Publisher {
			set("publisher", str(g.Publisher))
			set("sort_publisher", str(strings.ToLower(g.Publisher)))
		}
		if g.Released != old.Released {
			if set("release_date", str(g.Released)); isNew {
				set("lcla6_release_date", str(g.Released))
			}
		}
		if g.Copyright != old.Copyright {
			set("copyright", str(g.Copyright))
		}
		if g.Players != old.Players {
			set("players_count", raw(strconv.Itoa(g.Players)))
		}
		if g.Saves != old.Saves {
			set("save_count", raw(strconv.Itoa(g.Saves)))
		}
		titles = titles.with(g.Code, e)
		if g.About != old.About {
			for k := range texts {
				var v *JSON
				if g.About != "" {
					v = str(wrap(g.About))
				}
				texts[k] = texts[k].with("strings", texts[k].get("strings").with(g.aboutKey(), v))
			}
		}
		if g.rom != nil {
			p.uploads = append(p.uploads, Upload{path: g.folder() + "/" + g.Code + "." + g.kind, data: g.rom})
		}
		for _, x := range []struct {
			name     string
			now, was []byte
		}{{g.Code + ".png", g.cover, old.cover}, {g.Code + "-details.png", g.details, old.details}} {
			if x.now != nil && !bytes.Equal(x.now, x.was) {
				p.uploads = append(p.uploads, Upload{g.folder() + "/" + x.name, x.now, slices.Contains(l.files[g.Code], x.name), x.was})
			}
		}
	}
	for _, old := range l.original {
		if find(l.games, old.Code) != nil {
			continue
		}
		note := "Remove " + old.Title + " from the list"
		if deleteFiles {
			note += " and delete its files"
			for _, f := range l.files[old.Code] {
				p.deletes = append(p.deletes, old.folder()+"/"+f)
			}
		} else {
			note += " (its files stay on the card)"
		}
		p.notes = append(p.notes, note)
		titles = titles.with(old.Code, nil)
		for k := range texts {
			if s := texts[k].get("strings"); s.get(old.aboutKey()) != nil {
				texts[k] = texts[k].with("strings", s.with(old.aboutKey(), nil))
			}
		}
	}
	// The texts and then the list go last: until then the app on the Switch never sees a half-sent game.
	for _, k := range sortedKeys(texts) {
		if s := texts[k].text(); s != l.texts[k].text() {
			p.uploads = append(p.uploads, Upload{k, []byte(s), true, l.textData[k]})
		}
	}
	if s := l.list.with("titles", titles).text(); s != l.list.text() {
		p.uploads = append(p.uploads, Upload{listPath, []byte(s), true, l.listData})
	}
	return p
}

func (l *Library) template(c, kind string) *JSON {
	f, j := "/titles/"+c+"/"+c, &JSON{kind: '{'}
	fields := []field{{"code", str(c)}, {"copyright", str("")}, {"cover", str(f + ".png")}, {"details_screen", str(f + "-details.png")},
		{"lcla6_release_date", str("")}, {"players_count", raw("1")}, {"publisher", str("")},
		{"release_date", str("")}, {"rewind_interval", raw("1.5")}, {"rom", str(f + "." + kind)}, {"save_count", raw("1")}, {"simultaneous", raw("false")},
		{"sort_publisher", str("")}, {"sort_title", str("")}, {"title", str("")}, {"title_ko", str("")}, {"volume", raw("100")}}
	for _, x := range append(fields, l.console.extra[kind]...) {
		j.keys, j.vals = append(j.keys, x.key), append(j.vals, x.val)
	}
	return j
}

// Sends a plan. Keeps a copy of everything it replaces, and checks what arrived.
func (l *Library) send(p *Plan, t Transport, backups string, progress func(string, float64)) error {
	base := l.console.base() + "/"
	progress("Checking that nothing changed on the Switch…", 0)
	if d, err := t.get(base + listPath); err != nil {
		return err
	} else if !bytes.Equal(d, l.listData) {
		return errors.New("The game list on the Switch changed since you loaded it. Nothing was sent. Load it again first.")
	}
	for _, k := range sortedKeys(l.textData) {
		if d, err := t.get(base + k); err != nil {
			return err
		} else if !bytes.Equal(d, l.textData[k]) {
			return errors.New("The texts on the Switch changed since you loaded them. Nothing was sent. Load again first.")
		}
	}
	total, done := 1, 0
	for _, u := range p.uploads {
		if total += len(u.data); u.old == nil {
			if u.replaces {
				return fmt.Errorf("There's no backup of %s. Nothing was sent.", u.path)
			}
			continue
		}
		f := filepath.Join(backups, filepath.FromSlash(u.path))
		if err := errors.Join(os.MkdirAll(filepath.Dir(f), 0o755), os.WriteFile(f, u.old, 0o644)); err != nil {
			return fmt.Errorf("Couldn't make a backup, so nothing was sent.\n\n%w", err)
		}
	}
	for _, u := range p.uploads {
		progress("Sending "+path.Base(u.path)+"…", float64(done)/float64(total))
		to := base + u.path
		err := t.put(u.data, to)
		if err == nil && (strings.HasSuffix(u.path, ".lng") || u.path == listPath) {
			var d []byte
			if d, err = t.get(to); err == nil && !bytes.Equal(d, u.data) {
				err = fmt.Errorf("%s didn't arrive correctly.", u.path)
			}
		} else if err == nil {
			var in []Entry
			if in, err = t.list(path.Dir(to)); err == nil && !slices.Contains(in, Entry{path.Base(to), len(u.data), false}) {
				err = fmt.Errorf("%s didn't arrive completely.", u.path)
			}
		}
		if err != nil {
			end := "The game list wasn't changed, so your other games still work."
			if u.old != nil {
				end = "This file may be damaged on the Switch. The old version is in " + backups + "."
				if t.put(u.old, to) == nil {
					if d, e := t.get(to); e == nil && bytes.Equal(d, u.old) {
						end = "The old version of this file was put back."
					}
				}
			}
			return fmt.Errorf("%w\n\n%s", err, end)
		}
		done += len(u.data)
	}
	for _, d := range p.deletes {
		progress("Deleting "+path.Base(d)+"…", 1)
		if err := t.remove(base + d); err != nil {
			return err
		}
	}
	return nil
}
