# The files RELIC changes
Everything is in `atmosphere/contents/<app>/romfs` on the SD card. Atmosphère lays these files over the ones in the installed app.

| | Game Boy Advance | Game Boy / Color |
|---|---|---|
| App | `010012F017576000` | `0100C62011050000` |
| Game codes | `A-XXXX_e` | `C-XXXX_e` for `.gbc`, `D-XXXX_e` for `.gb` |
| Extra fields in the list | `fadein`, `title_zhHans`, `title_zhHant` | `DMG_MGB-Default`, `DMG_MGB-Nostalgic`, `CGB-Default`, `CGB-Nostalgic`, `platform` |

- `titles/lclassics.titlesdb`: the game list, as JSON: `{"titles":{CODE:{…}}}`. It also holds the app's own games. RELIC keeps everything it doesn't change exactly as it was.
- `titles/CODE/CODE.gba` (or `.gb`, `.gbc`), `CODE.png` (cover, 512x512) and `CODE-details.png` (400x300).
- `bootapp/resources/strings/LANGUAGE/strings.lng`: JSON with the app's texts. A description is `strings.META_TITLE_COMMENT_A_XXXX_e`. The app doesn't wrap lines: one fits about 50 digits, and a page has 10 lines.

A code is taken from the game itself if it's free, and otherwise from the game file's checksum. A game that has its own folder is seen as added by the user. A new game gets the details picture that most added games of that kind on the card already share, or a plain red one.

The FTP app on the Switch can crash when it gets too much at once, so RELIC makes one connection at a time and rests after each.

A new console needs an entry in `src/Console.swift`, checked against that app's real files.
