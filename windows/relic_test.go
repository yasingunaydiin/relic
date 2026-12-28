package main

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// A made-up SD card in the shape the apps use, so the tests need no real games or lists.
func sample(t *testing.T, root string) {
	put := func(d []byte, p string) {
		if err := (Card{root}).put(d, p); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range consoles {
		l := &Library{console: c}
		names, codes := []string{"Comet Courier", "Garden of Gears", "Lantern Lake", "Paper Knights"}, []string{"TEST", "1001", "1002", "1003"}
		var titles, texts []string
		entry := func(id, kind, name, more string) {
			e := l.template(id, kind).with("title", str(name)).with("title_ko", str(name)).with("sort_title", str(strings.ToLower(name))).with("release_date", str("2001-02-03")).with("publisher", str("Sample")).text()
			titles = append(titles, fmt.Sprintf("%q:%s%s}", id, e[:len(e)-1], more))
		}
		for i := 1; i < 4; i++ { // the app's own games have no folder here
			k := c.Extensions[0]
			entry(fmt.Sprintf("%s-900%d_e", c.prefix[k], i), k, fmt.Sprintf("Built-in Game %d™", i), `,"own":[1,0.90000000000000002]`)
		}
		for i, name := range names {
			kind := c.Extensions[len(c.Extensions)-1]
			id := c.prefix[kind] + "-" + codes[i] + "_e"
			entry(id, kind, name, "")
			texts = append(texts, fmt.Sprintf(`"META_TITLE_COMMENT_%s":"%s is made up.\n\nIt has \"quotes\"."`, strings.ReplaceAll(id, "-", "_"), name))
			f := c.base() + "/romfs/titles/" + id + "/" + id
			put([]byte("game"), f+"."+kind)
			put(emptyCover(name), f+".png")
			put(emptyDetails("Usual"), f+"-details.png")
		}
		put([]byte("x"), c.base()+"/romfs/titles/Z-0000_e/Z-0000_e.gba")
		put([]byte(`{"titles":{`+strings.Join(titles, ",")+`}}`), c.base()+"/"+listPath)
		put([]byte(`{"exploded_strings":{"A":[{"type":"TEXT","value":"Tab\tand \\ slash"}]},"strings":{"OTHER":"Stays",`+strings.Join(texts, ",")+`}}`), c.base()+"/"+textFolder+"/en/strings.lng")
	}
}
func rom(c *Console) (string, []byte) {
	d := make([]byte, 1<<20)
	for i := range d {
		d[i] = byte(i * 7)
	}
	if c == gba {
		d[0xB2] = 0x96
		copy(d[0xAC:], "TEST")
		return "Pokemon - Test Version (USA, Europe).gba", d
	}
	copy(d[0x13F:], "TEST\x80")
	var sum byte
	for _, b := range d[0x134:0x14D] {
		sum = sum - b - 1
	}
	d[0x14D] = sum
	return "Pokemon - Test Version (USA, Europe).gbc", d
}

type counting struct {
	Transport
	seen   []string
	broken string
}

func (c *counting) list(p string) ([]Entry, error) {
	c.seen = append(c.seen, p)
	return c.Transport.list(p)
}
func (c *counting) get(p string) ([]byte, error) {
	c.seen = append(c.seen, p)
	return c.Transport.get(p)
}
func (c *counting) put(d []byte, p string) error {
	if c.broken != "" && strings.HasSuffix(p, c.broken) {
		return errors.New("connection lost")
	}
	return c.Transport.put(d, p)
}

func TestCard(t *testing.T) {
	for _, c := range consoles {
		t.Run(c.ID, func(t *testing.T) { t.Parallel(); root := t.TempDir(); sample(t, root); whole(t, c, Card{root}) })
	}
}
func TestFTP(t *testing.T) {
	if os.Getenv("LIVE") == "" {
		rest = 10 * time.Millisecond
	}
	for _, c := range consoles {
		t.Run(c.ID, func(t *testing.T) {
			root := t.TempDir()
			sample(t, root)
			free, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			host := free.Addr().String()
			free.Close()
			s := exec.Command("python3", "../tests/ftpserver.py", root, host[10:])
			if err := s.Start(); err != nil {
				t.Skip("needs Python")
			}
			defer s.Process.Kill()
			for range 50 {
				if x, err := net.Dial("tcp", host); err == nil {
					x.Close()
					time.Sleep(200 * time.Millisecond) // this one is gone before the counting matters
					break
				}
				time.Sleep(100 * time.Millisecond)
			}
			whole(t, c, FTP{host})
			if most, _ := os.ReadFile(root + ".most"); string(most) != "1" {
				t.Errorf("%s connections at once", most)
			}
			os.Remove(root + ".most")
		})
	}
}

func whole(t *testing.T, c *Console, card Transport) {
	is := func(ok bool, what string) {
		t.Helper()
		if !ok {
			t.Error("not true:", what)
		}
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	quiet, noShow := func(string) {}, func(string, float64) {}
	l, err := load(c, card, nil, nil, quiet)
	must(err)
	is(len(l.original) == 4 && l.builtIn == 3 && slices.Equal(l.unlisted, []string{"Z-0000_e"}), "finds the games")
	is(l.list.text() == string(l.listData), "the list survives reading and writing byte for byte")
	for k, v := range l.texts {
		is(v.text() == string(l.textData[k]), "texts survive byte for byte")
	}
	p := l.plan(false)
	is(len(p.uploads) == 0 && l.changes() == 0, "no edits means nothing to send")
	name, d := rom(c)
	g, err := l.newGame(`C:\Games\`+name, d)
	must(err)
	is(!strings.Contains(g.Code, "TEST") && g.Title == "Pokémon Test Version", "a taken code gets another one, the title is cleaned: "+g.Code+" "+g.Title)
	is(bytes.Equal(g.details, l.original[0].details), "starts with the usual details picture")
	g.About = "A first paragraph that is long enough to need more than a single line on the Switch, so it gets wrapped.\n\nSecond \"part\"."
	l.games = append(slices.Clone(l.games), g)
	first := *l.games[0]
	first.Title = "Changed title"
	l.games[0] = &first
	p = l.plan(false)
	is(l.changes() == 2 && len(p.uploads) == 5 && len(p.deletes) == 0, "sends 3 game files, texts and list")
	is(strings.HasSuffix(p.uploads[3].path, ".lng") && p.uploads[4].path == listPath && p.uploads[3].replaces && p.uploads[4].replaces && !p.uploads[0].replaces, "texts and list go last")
	_, err = l.newGame("x."+g.kind, []byte("nope"))
	is(err != nil, "refuses files that aren't games")
	_, err = l.newGame("x.zip", d)
	is(err != nil, "refuses zip files")
	backups := t.TempDir()
	err = l.send(p, &counting{Transport: card, broken: "." + g.kind}, backups, noShow)
	now, _ := card.get(c.base() + "/" + listPath)
	is(err != nil && bytes.Equal(now, l.listData), "a lost connection leaves the list alone")
	err = l.send(p, &counting{Transport: card, broken: ".titlesdb"}, backups, noShow)
	is(err != nil, "a failure at the last file is told")
	if b, _ := card.get(c.base() + "/" + textFolder + "/en/strings.lng"); !bytes.Equal(b, l.textData[textFolder+"/en/strings.lng"]) {
		must(card.put(l.textData[textFolder+"/en/strings.lng"], c.base()+"/"+textFolder+"/en/strings.lng"))
	}
	must(l.send(p, card, backups, noShow))
	old, err := os.ReadFile(filepath.Join(backups, listPath))
	is(err == nil && bytes.Equal(old, l.listData), "the old list is backed up")
	m, err := load(c, card, nil, nil, quiet)
	must(err)
	n := find(m.original, g.Code)
	if n == nil {
		t.Fatal("the new game isn't there")
	}
	is(n.Title == g.Title && n.About == g.About && bytes.Equal(n.cover, g.cover) && bytes.Equal(n.details, g.details), "its details come back the same")
	is(find(m.original, first.Code).Title == "Changed title", "the changed title is there")
	got, err := card.get(c.base() + "/" + g.folder() + "/" + g.Code + "." + g.kind)
	is(err == nil && bytes.Equal(got, d), "the game file is identical")
	few := &counting{Transport: card}
	q, err := load(c, few, l, p, quiet)
	must(err)
	is(len(q.original) == len(m.original) && len(few.seen) <= 6, fmt.Sprint("a short reading after a send: ", len(few.seen)))
	for i := range q.original {
		a, b := *q.original[i], *m.original[i]
		is(a.same(&b), "and it finds the same: "+a.Title)
	}
	is(l.send(p, card, backups, noShow) != nil, "refuses to overwrite a list that changed meanwhile")
	m.games = slices.DeleteFunc(m.games, func(x *Game) bool { return x.Code == g.Code })
	is(len(m.plan(false).deletes) == 0 && len(m.plan(true).deletes) == 3, "deletes files only when asked")
	for i, x := range m.games {
		if x.Code == first.Code {
			m.games[i] = l.original[0]
		}
	}
	must(m.send(m.plan(true), card, backups, noShow))
	z, err := load(c, card, nil, nil, quiet)
	must(err)
	is(bytes.Equal(z.listData, l.listData) && bytes.Equal(z.textData[textFolder+"/en/strings.lng"], l.textData[textFolder+"/en/strings.lng"]), "undoing everything gives back the exact original files")
	fresh := Card{t.TempDir()} // a card with only the app's own two files
	must(fresh.put(l.listData, c.base()+"/"+listPath))
	must(fresh.put(l.textData[textFolder+"/en/strings.lng"], c.base()+"/"+textFolder+"/en/strings.lng"))
	f, err := load(c, fresh, nil, nil, quiet)
	must(err)
	x, err := f.newGame(name, d)
	must(err)
	f.games = append(f.games, x)
	must(f.send(f.plan(false), fresh, backups, noShow))
	f, err = load(c, fresh, nil, nil, quiet)
	is(err == nil && len(f.original) == 1, "a first game can be added")
}

func TestLookup(t *testing.T) {
	on, em := []string{"Game Boy Advance"}, "{{Video game release|JP|September 16, 2004|NA|May 1, 2005|EU|21 October 2005}}"
	two := "{{collapsible list|title=x|'''[[Nintendo Entertainment System|NES]]'''{{vgrelease|NA=October 1, 1988}}'''GBA'''{{vgrelease|NA=June 11, 2001}}}}"
	red := "{{ubl|'''''Pocket Monsters Red'' and ''Green'''''|{{Video game release|JP|February 27, 1996}}|'''''Pokémon Red'' and ''Blue'''''|{{Video game release|NA|September 28, 1998|EU|October 5, 1999}}|'''''Pokémon Yellow'''''|{{Video game release|NA|October 18, 1999}}}}"
	for _, x := range []struct{ got, want string }{
		{releaseDate(em, on, "US", true, ""), "2005-05-01"}, {releaseDate(em, on, "EU", true, ""), "2005-10-21"}, {releaseDate(em, on, "JP", true, ""), "2004-09-16"},
		{releaseDate(two, on, "US", false, ""), "2001-06-11"}, {releaseDate(two, []string{"Game Boy"}, "US", false, ""), ""}, {releaseDate("2004", on, "US", true, ""), ""},
		{releaseDate(red, []string{"Game Boy"}, "US", true, "Pokemon - Red Version (USA)"), "1998-09-28"}, {releaseDate(red, []string{"Game Boy"}, "US", true, "Pokémon Yellow"), "1999-10-18"},
		{gameKey("Legend of Zelda, The - The Minish Cap (USA)"), gameKey("The Legend of Zelda: The Minish Cap")},
		{fmt.Sprint(gameKey("Pokemon Emerald Seaglass Version") == gameKey("Pokémon Emerald")), "false"},
		{strings.Join(sentences("Made by J. Doe and Mr. Roe. It sold 1.5 million. Was it good? Yes."), "|"), "Made by J. Doe and Mr. Roe.|It sold 1.5 million.|Was it good?|Yes."},
	} {
		if x.got != x.want {
			t.Errorf("got %q, want %q", x.got, x.want)
		}
	}
	if os.Getenv("LIVE") == "" {
		return
	}
	gbc, dmg := []string{"Game Boy Color", "Game Boy"}, []string{"Game Boy", "Game Boy Color"}
	for _, x := range []struct {
		title  string
		on     []string
		region string
		want   string
	}{{"Pokemon - Emerald Version (USA, Europe)", on, "US", "2005-05-01"}, {"Pokemon - LeafGreen Version (USA, Europe) (Rev 1)", on, "US", "2004-09-07"}, {"Metroid Fusion (Europe)", on, "EU", "2002-11-22"},
		{"Pokemon Emerald Seaglass Version", on, "US", ""}, {"Pokemon - Crystal Version (USA)", gbc, "US", "2001-07-30"}, {"Tetris (World)", dmg, "US", "1989-07-31"}, {"Pokemon - Red Version (USA, Europe)", dmg, "US", "1998-09-28"}} {
		f, err := lookup(x.title, x.on, x.region)
		if err != nil {
			t.Error(x.title, err)
		} else if f == nil && x.want != "" || f != nil && f.released != x.want {
			t.Errorf("%s: %+v", x.title, f)
		} else if f != nil {
			t.Logf("%s, %s\n%s", f.link(), f.released, wrap(f.about))
		}
		time.Sleep(3 * time.Second)
	}
}

func TestDamagedLists(t *testing.T) {
	for _, s := range []string{"", "{", `{"a":}`, `{"a":1,}`, `[1 2]`, `{"a":"\ud800"}`, "{\"a\":\"\xff\"}", `{"a":nul}`, `{} x`, strings.Repeat("[", 5000)} {
		if _, err := parseJSON([]byte(s)); err == nil {
			t.Errorf("accepts %.20q", s)
		}
	}
}
func TestPictures(t *testing.T) {
	for _, x := range [][2]int{{600, 600}, {300, 500}, {1, 1}} {
		i := image.NewNRGBA(image.Rect(0, 0, x[0], x[1]))
		for n := range i.Pix {
			i.Pix[n] = 255
		}
		d, err := coverFrom(toPNG(i))
		if err != nil {
			t.Fatal(err)
		}
		p, _ := readPicture(d)
		side := color.NRGBAModel.Convert(p.At(5, 256)).(color.NRGBA).R
		if p.Bounds().Dx() != 512 || p.Bounds().Dy() != 512 || (side > 200) != (x[0] == x[1]) {
			t.Error(x, p.Bounds(), side)
		}
	}
	if _, err := coverFrom([]byte("nope")); err == nil {
		t.Error("accepts something that isn't a picture")
	}
}

func TestOnlyItsOwnWindow(t *testing.T) {
	m := newModel(t.TempDir())
	h := m.handler("127.0.0.1:9")
	for _, x := range []struct {
		host, key string
		want      int
	}{{"127.0.0.1:9", m.key, 200}, {"127.0.0.1:9", "", 403}, {"127.0.0.1:9", "x", 403}, {"evil.example:9", m.key, 403}} {
		for _, p := range []string{"/", "/state"} {
			r := httptest.NewRequest("GET", "http://"+x.host+p+"?key="+x.key, nil)
			w := httptest.NewRecorder()
			if h.ServeHTTP(w, r); w.Code != x.want {
				t.Error(p, x, w.Code)
			}
		}
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "http://127.0.0.1:9/do/send?key="+m.key, strings.NewReader("{}")))
	if w.Code != 400 {
		t.Error("sends without a list", w.Code)
	}
}
