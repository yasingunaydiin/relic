package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode"
)

// Finds a game's description and release date on Wikipedia. Only the game's title and the console's name are sent.
type Found struct{ page, about, released string }

func (f *Found) link() string {
	return "https://en.wikipedia.org/wiki/" + url.PathEscape(strings.ReplaceAll(f.page, " ", "_"))
}

type answer struct {
	Batchcomplete bool
	Error         *struct{ Code string }
	Query         struct{ Pages []page }
}
type page struct {
	Title     string
	Index     int
	Extract   string
	Redirects []struct{ Title string }
	Revisions []struct {
		Slots map[string]struct{ Content string }
	}
}

// Wikipedia also says "200 OK" when the search failed or only a part fitted in the answer.
func (a *answer) whole() bool { return a.Error == nil && a.Batchcomplete }

var web = &http.Client{Timeout: 20 * time.Second}

func lookup(title string, platforms []string, region string) (*Found, error) {
	q := url.Values{"action": {"query"}, "format": {"json"}, "formatversion": {"2"}, "generator": {"search"}, "gsrsearch": {cleanTitle(title) + " " + platforms[0]}, "gsrlimit": {"5"},
		"prop": {"extracts|revisions|redirects"}, "exintro": {"1"}, "explaintext": {"1"}, "exlimit": {"5"}, "rvprop": {"content"}, "rvslots": {"main"}, "rvsection": {"0"}, "rdprop": {"title"}, "rdlimit": {"500"}}
	for _, again := range []bool{true, false} {
		r, _ := http.NewRequest("GET", "https://en.wikipedia.org/w/api.php?"+q.Encode(), nil)
		r.Header.Set("User-Agent", "RELIC/1.0 (https://github.com/yasingunaydiin/relic)")
		x, err := web.Do(r)
		if err != nil {
			return nil, errors.New("Couldn't reach Wikipedia. Check your internet connection.")
		}
		d, err := io.ReadAll(io.LimitReader(x.Body, 32<<20))
		x.Body.Close()
		if x.StatusCode == 429 {
			return nil, errors.New("Wikipedia is getting too many requests. Try again in a few minutes.")
		}
		if err != nil || x.StatusCode != 200 {
			return nil, fmt.Errorf("Wikipedia didn't answer (%d). Try again later.", x.StatusCode)
		}
		var a answer
		if json.Unmarshal(d, &a) == nil && a.whole() {
			return pick(&a, title, platforms, region), nil
		}
		if again {
			time.Sleep(3 * time.Second)
		}
	}
	return nil, errors.New("Wikipedia is busy and gave no complete answer. Try again in a moment.")
}

// Only a page with exactly this name counts, so a fan-made game never gets the text of the game it's based on.
func pick(a *answer, title string, platforms []string, region string) *Found {
	want, pages := gameKey(title), slices.Clone(a.Query.Pages)
	sort.SliceStable(pages, func(i, j int) bool { return pages[i].Index < pages[j].Index })
	var best *Found
	for _, p := range pages {
		hit := gameKey(p.Title) == want
		for _, r := range p.Redirects {
			hit = hit || gameKey(r.Title) == want
		}
		if !hit || len(p.Revisions) == 0 {
			continue
		}
		box := cleanWiki(p.Revisions[0].Slots["main"].Content)
		list, ok := infobox("platforms", box)
		if !ok {
			list, _ = infobox("platform", box)
		}
		on, right, own := consoleNames(list), false, false
		for _, x := range platforms {
			right = right || on[x]
			own = own || strings.Contains(p.Title, "(") && strings.Contains(p.Title, x)
		}
		if !right || best != nil && !own {
			continue
		}
		f := &Found{page: p.Title, about: summary(p.Extract)}
		if s, ok := infobox("released", box); ok {
			f.released = releaseDate(s, platforms, region, len(on) == 1, title)
		}
		if best = f; own {
			break
		}
	}
	return best
}

// "Legend of Zelda, The - The Minish Cap (USA)" and "The Legend of Zelda: The Minish Cap" are the same.
func gameWords(s string) []string {
	s = fold(strings.ReplaceAll(brackets.ReplaceAllString(s, ""), "&", " and "))
	w := strings.FieldsFunc(s, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) && !unicode.IsMark(r) })
	return slices.DeleteFunc(w, func(x string) bool { return x == "the" || x == "version" })
}
func gameKey(s string) string { return strings.Join(gameWords(s), "") }

var noise = regexp.MustCompile(`(?s)<!--.*?-->|<ref[^>]*/>|<ref.*?</ref>`)

func cleanWiki(s string) string {
	return strings.ReplaceAll(noise.ReplaceAllString(s, ""), "&nbsp;", " ")
}

// One field of the info box, up to the next "|" that isn't inside a link or a template.
func infobox(name, w string) (string, bool) {
	at := regexp.MustCompile(`(?i)\|\s*` + name + `\s*=`).FindStringIndex(w)
	if at == nil {
		return "", false
	}
	depth, rest := 0, w[at[1]:]
	for i, c := range rest {
		switch c {
		case '{', '[':
			depth++
		case '}', ']':
			depth--
		}
		if depth < 0 || depth == 0 && c == '|' {
			rest = rest[:i]
			break
		}
	}
	return strings.TrimSpace(rest), true
}

var links = regexp.MustCompile(`\[\[(?:[^\]|]*\|)?([^\]]*)\]\]`)
var tags = regexp.MustCompile(`<[^>]*>`)

// The console names in a field: what links show, or plain text between list marks.
func consoleNames(s string) map[string]bool {
	out := map[string]bool{}
	for _, p := range strings.FieldsFunc(tags.ReplaceAllString(links.ReplaceAllString(s, "$1"), "|"), func(r rune) bool { return strings.ContainsRune("|{}*,\n'/", r) }) {
		p = strings.TrimSpace(p)
		if p == "" || strings.Contains(p, "=") || slices.Contains([]string{"ubl", "plainlist", "unbulleted list", "hlist", "flatlist", "collapsible list"}, strings.ToLower(p)) {
			continue
		}
		if full, ok := map[string]string{"GBA": "Game Boy Advance", "GBC": "Game Boy Color", "GB": "Game Boy"}[p]; ok {
			p = full
		}
		out[p] = true
	}
	return out
}

var labels = regexp.MustCompile(`'''+(.+?)'''+`)
var several = regexp.MustCompile(`\(.*(Game Boy|GBA|GBC|NES|DS|Wii|Switch|PC)`)

const day = `([A-Z][a-z]+ \d{1,2}, \d{4}|\d{1,2} [A-Z][a-z]+ \d{4}|\{\{[Ss]tart date[^}]*\}\}|\d{4}-\d{2}-\d{2})`

var anyDay = regexp.MustCompile(day)
var regionDay = regexp.MustCompile(`\b([A-Z]{2,4}(?:/[A-Z]{2,4})*)\s*[|=:]\s*` + day)

func releaseDate(s string, platforms []string, region string, only bool, title string) string {
	// A bold name before each group of dates: consoles, or games if the page is about more than one.
	if l := labels.FindAllStringSubmatchIndex(s, -1); l != nil {
		at := -1
		for _, p := range platforms {
			for i, x := range l {
				if at < 0 && consoleNames(s[x[2]:x[3]])[p] {
					at = i
				}
			}
		}
		mine := gameWords(title)
		for i, x := range l {
			in := gameWords(s[x[2]:x[3]])
			if at < 0 && len(mine) > 0 && !slices.ContainsFunc(mine, func(w string) bool { return !slices.Contains(in, w) }) {
				at = i
			}
		}
		if at < 0 {
			return ""
		}
		end := len(s)
		if at+1 < len(l) {
			end = l[at+1][0]
		}
		s = s[l[at][1]:end]
	} else if !only && several.MatchString(s) { // no telling which console a date belongs to
		return ""
	}
	by := map[string]string{}
	for _, m := range regionDay.FindAllStringSubmatch(s, -1) {
		for _, k := range strings.Split(m[1], "/") {
			if _, ok := by[k]; !ok {
				by[k] = isoDate(m[2])
			}
		}
	}
	if len(by) == 0 {
		return isoDate(anyDay.FindString(s))
	}
	us, eu, jp, ww := []string{"NA", "US", "USA"}, []string{"EU", "PAL", "EUR", "UK"}, []string{"JP", "JPN", "JA"}, []string{"WW", "INT"}
	order := slices.Concat(us, ww, eu, jp)
	switch region {
	case "EU":
		order = slices.Concat(eu, ww, us, jp)
	case "JP":
		order = slices.Concat(jp, ww, us, eu)
	}
	for _, k := range order {
		if by[k] != "" {
			return by[k]
		}
	}
	return ""
}

var digits = regexp.MustCompile(`\d+`)

func isoDate(s string) string {
	if strings.HasPrefix(s, "{{") {
		n := digits.FindAllString(s, 3)
		if len(n) < 3 {
			return ""
		}
		s = n[0] + "-" + n[1] + "-" + n[2]
	}
	for _, f := range []string{"January 2, 2006", "Jan 2, 2006", "2 January 2006", "2 Jan 2006", "2006-1-2"} {
		if t, err := time.Parse(f, s); err == nil {
			return t.Format("2006-01-02")
		}
	}
	return ""
}

var foreign = regexp.MustCompile(`\s*\([^()]*[^\x00-\x{24F}\x{2010}-\x{2122}][^()]*\)`)
var leftovers = regexp.MustCompile(`\s*\(\s*[;,]?\s*\)|\[[a-z0-9]+\]`)
var sentenceEnd = regexp.MustCompile(`[.!?]["”’')\]]*\s+`)
var shortWord = regexp.MustCompile(`(?:^|[\s(])(?:[A-Z]|Mr|Mrs|Ms|Dr|St|Jr|Sr|vs|No|Vol|Inc|Ltd|Co|Bros|etc|e\.g|i\.e|U\.S)\.$`)

func sentences(s string) (out []string) {
	from := 0
	for _, m := range sentenceEnd.FindAllStringIndex(s, -1) {
		next := []rune(s[m[1]:])
		if len(next) == 0 || unicode.IsLower(next[0]) || shortWord.MatchString(strings.TrimSpace(s[from:m[1]])) {
			continue
		}
		out, from = append(out, strings.TrimSpace(s[from:m[1]])), m[1]
	}
	if r := strings.TrimSpace(s[from:]); r != "" {
		out = append(out, r)
	}
	return
}

// Whole sentences from the start of the article, about one page on the Switch.
func summary(s string) string {
	out := ""
	for _, par := range strings.Split(s, "\n") {
		par = strings.TrimSpace(leftovers.ReplaceAllString(foreign.ReplaceAllString(par, ""), "")) // names in Japanese
		for i, x := range sentences(par) {
			next := x
			if out != "" && i == 0 {
				next = out + "\n\n" + x
			} else if out != "" {
				next = out + " " + x
			}
			if out != "" && lineCount(next) > 10 {
				return out
			}
			out = next
		}
	}
	return out
}
