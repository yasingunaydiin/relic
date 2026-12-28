package main

import (
	_ "embed"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

var brackets = regexp.MustCompile(`\s*[\(\[][^\)\]]*[\)\]]`)

// "Pokemon - Emerald Version (USA, Europe)" -> "Pokémon Emerald Version"
func cleanTitle(s string) string {
	t := brackets.ReplaceAllString(s, "")
	t = strings.NewReplacer("_", " ").Replace(t)
	t = strings.ReplaceAll(strings.ReplaceAll(t, "Pokemon - ", "Pokémon "), "Pokemon", "Pokémon")
	if t = strings.TrimSpace(t); t == "" {
		return s
	}
	return t
}

// Letter widths in hundredths, for a font of 20 points.
//
//go:embed widths.txt
var widthList string
var widths = func() map[rune]int {
	m := map[rune]int{}
	for _, x := range strings.Split(strings.TrimSpace(widthList), ",") {
		k, v, _ := strings.Cut(x, ":")
		a, _ := strconv.Atoi(k)
		b, _ := strconv.Atoi(v)
		m[rune(a)] = b
	}
	return m
}()

func width(s string) (w int) {
	for _, r := range s {
		if x, ok := widths[r]; ok {
			w += x
		} else if !unicode.Is(unicode.Mn, r) {
			w += 2000
		}
	}
	return
}

// The app on the Switch doesn't wrap lines itself: a line may be about as wide as 50 digits.
func wrap(s string) string {
	limit := width(strings.Repeat("0", 50))
	pars := strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n")
	for i, par := range pars {
		var lines []string
		line := ""
		for _, w := range strings.Split(par, " ") {
			if w == "" {
				continue
			}
			next := w
			if line != "" {
				next = line + " " + w
			}
			if line != "" && width(next) > limit {
				lines = append(lines, line)
				line = w
			} else {
				line = next
			}
		}
		pars[i] = strings.Join(append(lines, line), "\n")
	}
	return strings.Join(pars, "\n")
}
func unwrap(s string) string {
	p := strings.Split(s, "\n\n")
	for i := range p {
		p[i] = strings.ReplaceAll(p[i], "\n", " ")
	}
	return strings.Join(p, "\n\n")
}
func lineCount(s string) int { return strings.Count(wrap(s), "\n") + 1 }
func pages(s string) int     { return max(1, (lineCount(s)+9)/10) }

// Lower case, without accents.
func fold(s string) string {
	return strings.ToLower(strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Mn, r) {
			return -1
		}
		return r
	}, norm.NFD.String(s)))
}
