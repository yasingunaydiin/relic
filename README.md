<p align="center"><img src="docs/icon.png" width="128" alt="RELIC icon: four books, one of them red"></p>
<h1 align="center">RELIC</h1>
<p align="center">Retro Library Customizer: a Mac and Windows app that adds your own games to the Game Boy, Game Boy Color and Game Boy Advance apps on a modded Nintendo Switch.</p>

![RELIC with a made-up library](docs/screenshot.png)

- Drag in a `.gb`, `.gbc` or `.gba` file, and send it to the Switch over FTP or straight to its SD card.
- Finds the cover, description and release date online. You can change all of them.
- Edit or remove games you added before, also ones added with other tools.
- Shows every file it will add, replace or delete before anything happens.
- Backs up every file it replaces, checks what arrived, and sends the game list last, so an interrupted transfer doesn't break the list.

## Read this first
- RELIC is unofficial. It isn't made, approved or supported by Nintendo.
- **It contains no games, no pictures and no files from Nintendo, and it won't help you find games.** Use games you're allowed to use.
- It's for a Switch with [Atmosphère](https://github.com/Atmosphere-NX/Atmosphere). Modding a console can get it banned from online services. Use it at your own risk.
- The Mac app has been tried on one Switch, over FTP: changing and adding a GBA game. Game Boy games, removing games and using the SD card directly have only been tested on copies of the files. Reports are welcome.
- The Windows app is new. It gives the same results as the Mac app in the tests, but it hasn't been tried on a real Windows PC or with a real Switch yet.

## What you need
- A Mac with macOS 14 or newer, Intel or Apple, or a PC with Windows 10 or 11.
- A Switch with Atmosphère and the Game Boy or Game Boy Advance app.
- For FTP: an FTP app on the Switch, such as [ftpd](https://github.com/mtheall/ftpd).
- The app's own game list on the SD card (see below).

### The game list
RELIC adds games to the app's own list, so that list has to be on the card. **If you've added games with another tool before, it already is.**

If not, copy these two files out of your own installed app, for example with [nxdumptool](https://github.com/DarkMatterCore/nxdumptool), and put them on the card. RELIC doesn't include them, because they're Nintendo's. This first setup works in the tests, but hasn't been tried on a console yet.

```
atmosphere/contents/<app>/romfs/titles/lclassics.titlesdb
atmosphere/contents/<app>/romfs/bootapp/resources/strings/<language>/strings.lng
```
`<app>` is `010012F017576000` for Game Boy Advance and `0100C62011050000` for Game Boy. `<language>` is the one your Switch uses, such as `en`.

## Install
**Mac**
1. Download `RELIC.zip` from the [releases page](https://github.com/yasingunaydiin/relic/releases), unzip it and move RELIC to your Applications folder.
2. Open it. macOS will warn you, because the app isn't signed with a paid Apple developer account. Go to **System Settings > Privacy & Security** and choose **Open Anyway**.

**Windows**
1. Download `RELIC-Windows.zip` from the [releases page](https://github.com/yasingunaydiin/relic/releases) and unzip it. There's nothing to install.
2. Open `RELIC.exe`. Windows may warn you, because the app isn't signed with a paid certificate. Choose **More info > Run anyway**.
3. If Windows asks whether RELIC may use your network, allow it: that's how it reaches the Switch.

The window is shown by Microsoft Edge, which comes with Windows. RELIC itself runs only on your PC.

Or build it yourself: `./build.sh` for the Mac app (needs Xcode's command line tools), `windows/build.sh` for the Windows app (needs Go and mingw-w64).

## Use
1. Close the Game Boy app on the Switch and open the FTP app. Type the address it shows into RELIC, or choose **Use an SD Card Instead**.
2. Drag in a game and check what RELIC found. Click the cover to choose another picture.
3. Click **Review**, read what will happen, and click **Send to Switch**.

Backups are in `~/Library/Application Support/RELIC/Backups` on a Mac and in `%APPDATA%\RELIC\Backups` on Windows. They hold the replaced lists and texts, not your save games: back those up with a save manager such as [JKSV](https://github.com/J-D-K/JKSV).

RELIC sends a game's title and console to Wikipedia to look it up. For the cover it gets a list of pictures from libretro, and the matching picture from libretro's page on GitHub. It sends nothing else to the internet.

## For developers
- The Mac app is written in Swift (`src`), the Windows app in Go (`windows`). Both follow the same rules and write the same files.
- `./test.sh` runs all tests on made-up cards, including over FTP on your own Mac. `./test.sh live` also looks up real games online. For the Windows app: `go test` in `windows`, with `LIVE=1` for the online part.
- [docs/FORMAT.md](docs/FORMAT.md) describes the files the apps use.

## Thanks
- [CaVE Database Manager](http://darkakuma.z-net.us/p/cave-database-manager-v15.html), the Windows program that showed this was possible. RELIC shares no code with it.
- Covers come from [libretro's thumbnail collection](https://github.com/libretro-thumbnails). They belong to their owners and aren't part of RELIC.
- Descriptions come from [Wikipedia](https://en.wikipedia.org), under [CC BY-SA 4.0](https://creativecommons.org/licenses/by-sa/4.0/).

Nintendo Switch, Game Boy, Game Boy Color and Game Boy Advance are trademarks of Nintendo. [MIT licence](LICENSE).
