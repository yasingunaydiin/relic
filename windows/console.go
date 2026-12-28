package main

import (
	"regexp"
	"strings"
)

// What differs between the NSO apps. A new console needs an entry here, and its own list format checked against real files.
type field struct {
	key string
	val *JSON
}
type Console struct {
	ID, Name, titleID string
	Extensions        []string
	maxSize           int
	extra             map[string][]field // list fields only this console has, by file type
	prefix            map[string]string  // first letter of a game's code, by file type
	isGame            func([]byte) bool
	code              func([]byte) string
}

func (c *Console) base() string { return "atmosphere/contents/" + c.titleID }

func palette(platform string) []field {
	n := str("None")
	return []field{{"DMG_MGB-Default", n}, {"DMG_MGB-Nostalgic", n}, {"CGB-Default", n}, {"CGB-Nostalgic", n}, {"platform", str(platform)}}
}

var gba = &Console{ID: "gba", Name: "Game Boy Advance", titleID: "010012F017576000", Extensions: []string{"gba"}, maxSize: 32 << 20,
	extra:  map[string][]field{"gba": {{"fadein", &JSON{kind: '[', vals: []*JSON{raw("3"), raw("0")}}}, {"title_zhHans", str("ー")}, {"title_zhHant", str("ー")}}},
	prefix: map[string]string{"gba": "A"},
	isGame: func(d []byte) bool { return len(d) > 0xC0 && d[0xB2] == 0x96 },
	code:   func(d []byte) string { return string(d[0xAC:0xB0]) }}

var gb = &Console{ID: "gb", Name: "Game Boy / Color", titleID: "0100C62011050000", Extensions: []string{"gb", "gbc"}, maxSize: 8 << 20,
	extra:  map[string][]field{"gb": palette("DMG"), "gbc": palette("CGB")},
	prefix: map[string]string{"gb": "D", "gbc": "C"},
	isGame: func(d []byte) bool { // the header has its own checksum
		if len(d) < 0x8000 {
			return false
		}
		var sum byte
		for _, b := range d[0x134:0x14D] {
			sum = sum - b - 1
		}
		return sum == d[0x14D]
	},
	code: func(d []byte) string {
		if d[0x143]&0x80 != 0 {
			return string(d[0x13F:0x143])
		}
		return ""
	}}

var consoles = []*Console{gba, gb}

// The names Wikipedia uses for the consoles of a game, the likeliest first.
func (c *Console) platforms(code string) []string {
	if c.ID != "gb" {
		return []string{c.Name}
	}
	if strings.HasPrefix(code, "C") {
		return []string{"Game Boy Color", "Game Boy"}
	}
	return []string{"Game Boy", "Game Boy Color"}
}

var regions = []struct {
	name *regexp.Regexp
	code string
}{{regexp.MustCompile(`\([^)]*USA`), "US"}, {regexp.MustCompile(`\([^)]*World`), "US"}, {regexp.MustCompile(`\([^)]*Europe`), "EU"}, {regexp.MustCompile(`\([^)]*Japan`), "JP"}}

// Where a game was sold, for its release date: from its file name, else from the game itself.
func (c *Console) region(file string, d []byte) string {
	for _, r := range regions {
		if r.name.MatchString(file) {
			return r.code
		}
	}
	if c.ID == "gba" && len(d) > 0xB0 {
		if d[0xAF] == 'J' {
			return "JP"
		}
		if strings.IndexByte("PDFISXY", d[0xAF]) >= 0 {
			return "EU"
		}
	}
	return "US"
}
