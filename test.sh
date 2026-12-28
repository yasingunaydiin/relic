#!/bin/zsh
# Runs all tests on made-up cards, straight and over FTP on this Mac. Add "live" to also look up real games and covers online.
set -e; cd "${0:h}"; T=$(mktemp -d); trap 'kill $F 2>/dev/null; rm -rf "$T"' EXIT
L=(src/{Console,JSON,Library,Transport}.swift)
swiftc -O -swift-version 5 tests/main.swift tests/sample.swift $L -o "$T/tests" & A=$!
swiftc -swift-version 5 tests/lookup/main.swift src/{Lookup,Covers}.swift $L -o "$T/lookup" & B=$!; wait $A; wait $B
for i in 1 2 3 4; do "$T/tests" sample "$T/card$i"; done
python3 tests/ftpserver.py "$T/card3" 5203 2>/dev/null & F=($!); python3 tests/ftpserver.py "$T/card4" 5204 2>/dev/null & F+=($!); sleep 1
P=(); run() { local n=$1; shift; "$@" > "$T/$n.txt" 2>&1 & P+=($!) }
run gba "$T/tests" gba "$T/card1"; run gb "$T/tests" gb "$T/card2"; run gba-ftp "$T/tests" gba "$T/card3" 127.0.0.1:5203; run gb-ftp "$T/tests" gb "$T/card4" 127.0.0.1:5204; run lookup "$T/lookup" $1
bad=0; for p in $P; do wait $p || bad=1; done
for f in "$T"/*.txt; do echo "== ${f:t:r}: $(grep -c '^ok' "$f") ok, $(tail -1 "$f")"; grep -E '^(FAIL|ERR)|error' "$f" || true; done
[[ $(cat "$T/card3.most" "$T/card4.most") == "11" ]] && echo "ok    never more than one FTP connection at once" || { echo "FAIL  too many FTP connections at once"; bad=1 }
exit $bad
