package main

import (
	"os"
	"testing"
)

func TestCovers(t *testing.T) {
	shelf := []string{"Metroid Fusion (Europe) (En,Fr,De,Es,It).png", "Metroid Fusion (Japan).png", "Metroid Fusion (USA).png", "Metroid Fusion (USA) (Beta).png", "Pokemon - Emerald Version (USA, Europe).png", "Pokemon - Emerald Version (USA, Europe) (Alternate).png", "Pokemon Pinball - Ruby _ Sapphire (USA).png", "Tetris (World) (Rev 1).png", "Tetris (Japan) (En).png"}
	for _, x := range [][3]string{{"Metroid Fusion (Europe)", "EU", "Metroid Fusion (Europe) (En,Fr,De,Es,It).png"}, {"Metroid Fusion", "US", "Metroid Fusion (USA).png"}, {"Metroid Fusion (Japan)", "JP", "Metroid Fusion (Japan).png"}, {"Pokémon Emerald", "US", "Pokemon - Emerald Version (USA, Europe).png"}, {"Pokemon Pinball - Ruby & Sapphire (Europe)", "EU", "Pokemon Pinball - Ruby _ Sapphire (USA).png"}, {"Tetris (World)", "US", "Tetris (World) (Rev 1).png"}, {"Pokemon Emerald Seaglass Version", "US", ""}, {"(USA)", "US", ""}} {
		if got := pickCover(shelf, x[0], x[1]); got != x[2] {
			t.Errorf("%s, %s: got %q, want %q", x[0], x[1], got, x[2])
		}
	}
	if n := coverNames(`<a href="../">../</a><a href="A%20%28B%2C%20C%29.png">A</a>`); len(n) != 1 || n[0] != "A (B, C).png" {
		t.Error("list", n)
	}
	if coverPointer([]byte("A (World).png")) != "A (World).png" || coverPointer([]byte{0x89, 'P', 'N', 'G'}) != "" {
		t.Error("pointer")
	}
	if os.Getenv("LIVE") == "" {
		return
	}
	gba, gb, gbc := []string{"Game Boy Advance"}, []string{"Game Boy", "Game Boy Color"}, []string{"Game Boy Color", "Game Boy"}
	for _, x := range []struct {
		title  string
		on     []string
		region string
		want   bool
	}{{"Pokemon - Emerald Version (USA, Europe)", gba, "US", true}, {"Mario vs. Donkey Kong (Europe)", gba, "EU", true}, {"Super Mario Land (World) (Rev 1)", gb, "US", true}, {"Pokemon - Yellow Version - Special Pikachu Edition (USA, Europe)", gbc, "US", true}, {"Pokemon Emerald Seaglass Version", gba, "US", false}} {
		d, err := findCover(x.title, x.on, x.region)
		if err == nil && d != nil {
			_, err = coverFrom(d)
		}
		if err != nil || (d != nil) != x.want {
			t.Error(x.title, len(d), err)
		}
	}
}
