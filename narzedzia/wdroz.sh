#!/bin/bash
# Uruchamiasz na Macu. Buduje serwer Zatrzask, wysyła go na VPS i tam instaluje lub aktualizuje:
#   ./narzedzia/wdroz.sh root@adres-serwera dns.twojadomena.pl
# Przy aktualizacji domeny nie trzeba podawać. Inny port SSH: PORT_SSH=2222 ./narzedzia/wdroz.sh ...
set -eu
CEL="${1:-}"; DOMENA="${2:-}"
if [ -z "$CEL" ]; then
  echo "Użycie: $0 użytkownik@adres-serwera dns.twojadomena.pl"; exit 1
fi
case "$DOMENA" in *[!a-zA-Z0-9.-]*) echo "BŁĄD: podaj samą domenę, np. dns.twojadomena.pl"; exit 1 ;; esac
cd "$(dirname "$0")/.."
PATH="$PATH:/usr/local/go/bin:/opt/homebrew/bin"
command -v go >/dev/null || { echo "BŁĄD: brakuje Go. Pobierz je z https://go.dev/dl/"; exit 1; }

TMP="$(mktemp -d /tmp/zatrzask.XXXXXX)" # krótka ścieżka, bo macOS ogranicza długość nazwy gniazda SSH
# Jedno połączenie na wszystko, żeby hasło do SSH wpisać tylko raz.
ssh_vps() {
  ssh -p "${PORT_SSH:-22}" -o ControlMaster=auto -o ControlPath="$TMP/ssh" -o ControlPersist=300 "$@"
}
sprzatnij() { ssh -o ControlPath="$TMP/ssh" -O exit "$CEL" 2>/dev/null || true; rm -rf "$TMP"; }
trap sprzatnij EXIT

echo "Buduję program (za pierwszym razem potrwa to dłużej)..."
mkdir "$TMP/paczka"
zbuduj() { # system, procesor, plik, pakiet
  (cd serwer && CGO_ENABLED=0 GOOS="$1" GOARCH="$2" go build -trimpath -ldflags="-s -w" -o "$TMP/paczka/$3" "$4")
}
zbuduj linux amd64 zatrzask-amd64 .
zbuduj linux arm64 zatrzask-arm64 .
zbuduj windows amd64 zatrzask-windows.exe ./agent
cp narzedzia/instaluj.sh narzedzia/sprawdz.sh "$TMP/paczka/"

echo "Wysyłam na $CEL..."
COPYFILE_DISABLE=1 tar -C "$TMP/paczka" -czf - . |
  ssh_vps "$CEL" 'rm -rf zatrzask-instalacja && mkdir -m 700 zatrzask-instalacja && tar -xzf - -C zatrzask-instalacja'

# shellcheck disable=SC2029 # domena ma się podstawić tutaj; sprawdzono jej znaki wyżej
ssh_vps -t "$CEL" "S=; [ \"\$(id -u)\" = 0 ] || S=sudo; \$S bash zatrzask-instalacja/instaluj.sh $DOMENA; k=\$?; rm -rf zatrzask-instalacja; exit \$k"
