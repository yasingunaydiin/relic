#!/bin/zsh
# Builds RELIC.exe on a Mac or Linux. ZIP=1 also makes RELIC-Windows.zip for a release. Needs Go, and mingw-w64 for the icon. On Windows: go build -ldflags "-H windowsgui -s -w" -o RELIC.exe
set -e; cd "${0:h}"
python3 - <<'P'
import struct
d = open("icon.png", "rb").read()
open("relic.ico", "wb").write(struct.pack("<HHHBBBBHHII", 0, 1, 1, 0, 0, 0, 0, 1, 32, len(d), 22) + d)
P
cat > relic.rc <<'R'
1 ICON "relic.ico"
1 VERSIONINFO
FILEVERSION 1,1,0,0
PRODUCTVERSION 1,1,0,0
BEGIN
 BLOCK "StringFileInfo"
 BEGIN
  BLOCK "040904B0"
  BEGIN
   VALUE "FileDescription", "RELIC"
   VALUE "ProductName", "RELIC"
   VALUE "FileVersion", "1.1"
   VALUE "ProductVersion", "1.1"
   VALUE "LegalCopyright", "RELIC contributors, MIT licence"
  END
 END
 BLOCK "VarFileInfo"
 BEGIN
  VALUE "Translation", 0x409, 1200
 END
END
R
x86_64-w64-mingw32-windres relic.rc -O coff -o relic_windows_amd64.syso
rm relic.rc relic.ico
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "-H windowsgui -s -w" -o RELIC.exe .
if [[ -n "$ZIP" ]]; then rm -f RELIC-Windows.zip; env -u ZIP zip -qX RELIC-Windows.zip RELIC.exe LICENSES.txt; fi
