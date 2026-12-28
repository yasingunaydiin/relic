package main

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"unicode/utf8"
)

// Finds a game's cover in libretro's public collection. RELIC itself brings no covers.
var coverLists = map[string][]string{} // every picture's name, by console
var coverLock sync.Mutex

func findCover(title string, platforms []string, region string) ([]byte, error) {
	for _, p := range platforms {
		all, err := coverList(p)
		if err != nil {
			return nil, err
		}
		name := pickCover(all, title, region)
		for i := 0; i < 3 && name != ""; i++ {
			d, err := webGet("https://raw.githubusercontent.com/libretro-thumbnails/Nintendo_-_" + strings.ReplaceAll(p, " ", "_") + "/master/Named_Boxarts/" + url.PathEscape(name))
			if err != nil || d == nil {
				return nil, err
			}
			if name = coverPointer(d); name == "" {
				return d, nil
			}
		}
	}
	return nil, nil
}

func coverList(console string) ([]string, error) {
	coverLock.Lock()
	defer coverLock.Unlock()
	if l := coverLists[console]; l != nil {
		return l, nil
	}
	d, err := webGet("https://thumbnails.libretro.com/" + url.PathEscape("Nintendo - "+console) + "/Named_Boxarts/")
	if err != nil {
		return nil, err
	}
	l := coverNames(string(d))
	if len(l) == 0 {
		return nil, errors.New("no list")
	}
	coverLists[console] = l
	return l, nil
}

// Nothing without an error means that the file doesn't exist.
func webGet(address string) ([]byte, error) {
	r, err := http.NewRequest("GET", address, nil)
	if err != nil {
		return nil, err
	}
	r.Header.Set("User-Agent", "RELIC/1.1 (https://github.com/yasingunaydiin/relic)")
	x, err := web.Do(r)
	if err != nil {
		return nil, err
	}
	defer x.Body.Close()
	if x.StatusCode == 404 {
		return nil, nil
	}
	if x.StatusCode != 200 {
		return nil, fmt.Errorf("status %d", x.StatusCode)
	}
	return io.ReadAll(io.LimitReader(x.Body, 32<<20))
}

var hrefs = regexp.MustCompile(`<a href="([^"]*)"`)

func coverNames(page string) (out []string) {
	for _, m := range hrefs.FindAllStringSubmatch(page, -1) {
		if n, err := url.PathUnescape(strings.ReplaceAll(m[1], "&amp;", "&")); err == nil && strings.HasSuffix(n, ".png") && !strings.Contains(n, "/") {
			out = append(out, n)
		}
	}
	return
}

// Some files in the collection only hold the name of another one.
func coverPointer(d []byte) string {
	s := strings.TrimSpace(string(d))
	if len(d) >= 400 || !utf8.Valid(d) || !strings.HasSuffix(s, ".png") || strings.Contains(s, "/") {
		return ""
	}
	return s
}

var notInNames = regexp.MustCompile("[&*/:`<>?\\\\|\"]")
var notTheGame = regexp.MustCompile(`\((Demo|Beta|Proto|Sample|Kiosk|Alternate|Pirate|Hack)|\[`)

// The same file name, else the same title: first from the game's own region, then the plainest name. A fan-made game never gets the cover of the game it's based on.
func pickCover(all []string, title, region string) string {
	file := notInNames.ReplaceAllString(title, "_") + ".png"
	if slices.Contains(all, file) {
		return file
	}
	want, best, least := coverKey(title), "", []int(nil)
	order := map[string][]string{"US": {"USA", "World", "Europe", "Japan"}, "EU": {"Europe", "World", "USA", "Japan"}, "JP": {"Japan", "World", "USA", "Europe"}}[region]
	for _, n := range all {
		if want == "" || coverKey(strings.TrimSuffix(n, ".png")) != want || notTheGame.MatchString(n) {
			continue
		}
		at := slices.IndexFunc(order, func(r string) bool { return regexp.MustCompile(`\([^)]*` + r).MatchString(n) })
		if at < 0 {
			at = 4
		}
		rank := []int{at, strings.Count(n, "(") + strings.Count(n, "["), utf8.RuneCountInString(n)}
		if c := slices.Compare(rank, least); best == "" || c < 0 || c == 0 && n < best {
			best, least = n, rank
		}
	}
	return best
}
func coverKey(s string) string {
	return strings.Join(slices.DeleteFunc(gameWords(s), func(w string) bool { return w == "and" }), "")
}
