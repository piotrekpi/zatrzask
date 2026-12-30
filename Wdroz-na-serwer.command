#!/bin/bash
# Instaluje lub aktualizuje Zatrzask na serwerze VPS. Uruchom na swoim komputerze (potrzebne Go):
#   ./Wdroz-na-serwer.command root@abc123.mikrus.xyz 10123
# Argumenty: użytkownik@serwer, port SSH i (nieobowiązkowo) port Zatrzasku oraz jego publiczny adres.
# Na Mikrusie dwa ostatnie skrypt ustala sam. Na serwerze zmienia tylko pliki i usługę "zatrzask".
set -u
cd "$(dirname "$0")/serwer" || exit 1
PATH="$PATH:/usr/local/go/bin:/opt/homebrew/bin"
umask 077
blad() { echo; echo "BŁĄD: $*"; exit 1; }
krok() { echo; echo "==> $*"; }

CEL="${1:-}"; PORT_SSH="${2:-22}"; PORT="${3:-}"; ADRESY="${4:-}"
if [ -z "$CEL" ]; then
  echo "Podaj dane do SSH, tak jak w poleceniu ssh."
  read -r -p "Użytkownik i serwer (np. root@abc123.mikrus.xyz): " CEL || exit 1
  read -r -p "Port SSH: " PORT_SSH || exit 1
fi
NAZWA="${CEL#*@}"
case "$NAZWA" in
  *.mikrus.xyz)
    # Mikrus: porty 20000 + numer i 30000 + numer, a HTTPS dają darmowe subdomeny.
    PORT="${PORT:-$((PORT_SSH + 10000))}"
    ADRESY="${ADRESY:-${NAZWA%%.*}-$PORT.wykr.es ${NAZWA%%.*}-$PORT.mikrus.cloud}" ;;
esac
case "$PORT_SSH$PORT" in *[!0-9]*) blad "port musi być liczbą" ;; esac
[ -n "$PORT" ] && [ -n "$ADRESY" ] || blad "podaj też port Zatrzasku i publiczny adres HTTPS, np. 8080 dns.przyklad.pl"
command -v go >/dev/null || blad "brakuje Go. Pobierz instalator z https://go.dev/dl/"

TMP="$(mktemp -d /tmp/zatrzask.XXXXXX)" || exit 1
polacz() { ssh -p "$PORT_SSH" -o ControlMaster=auto -o ControlPath="$TMP/ssh" -o ControlPersist=300 "$CEL" "$@"; }
koniec() { polacz -O exit 2>/dev/null; rm -rf "$TMP"; }
trap koniec EXIT
trap 'exit 1' INT TERM HUP

krok "Łączę się z $CEL (hasło do serwera podajesz raz, nie widać go podczas pisania)"
INFO="$(polacz "PORT=$PORT bash -s" <<'ZDALNIE'
[ "$(id -u)" = 0 ] || { echo "BLAD zaloguj się jako root"; exit; }
[ -d /run/systemd/system ] || { echo "BLAD na serwerze nie działa systemd"; exit; }
command -v curl >/dev/null && command -v ss >/dev/null || { echo "BLAD brakuje programów curl i iproute2"; exit; }
KTO="$(ss -Hltnp "sport = :$PORT" | grep -v '"zatrzask"')"
[ -z "$KTO" ] || { echo "BLAD port $PORT zajmuje już inny program"; exit; }
STAN=nowy; [ -f /etc/zatrzask.env ] && STAN=aktualizacja
echo "OK $(uname -m) $STAN"
ZDALNIE
)" || blad "nie udało się połączyć"
INFO="$(echo "$INFO" | grep -E '^(OK|BLAD) ' | tail -1)"
case "$INFO" in
  "OK x86_64 "*) ARCH=amd64 ;;
  "OK aarch64 "*) ARCH=arm64 ;;
  BLAD*) blad "${INFO#BLAD }" ;;
  *) blad "nieznany serwer: $INFO" ;;
esac

SKROT=""
if [ "${INFO##* }" = nowy ]; then
  krok "Ustal hasło do panelu"
  echo "Co najmniej 10 znaków, inne niż hasło do serwera. Panel będzie dostępny w internecie."
  while :; do
    read -r -s -p "Hasło: " H1 || exit 1; echo
    read -r -s -p "Powtórz: " H2 || exit 1; echo
    if [ "$H1" != "$H2" ]; then echo "Hasła się różnią."; continue; fi
    SKROT="$(printf '%s\n' "$H1" | go run . skrot-hasla)" && [ -n "$SKROT" ] && break
  done
  unset H1 H2
fi

krok "Buduję program"
CGO_ENABLED=0 GOOS=linux GOARCH=$ARCH go build -trimpath -ldflags="-s -w" -o "$TMP/zatrzask" . &&
  CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o "$TMP/zatrzask-windows.exe" ./agent ||
  blad "nie udało się zbudować programu"

krok "Wysyłam na serwer"
(cd "$TMP" && COPYFILE_DISABLE=1 tar -cf - zatrzask zatrzask-windows.exe) |
  polacz 'mkdir -p /opt/zatrzask/nowe && tar -xf - -C /opt/zatrzask/nowe' || blad "nie udało się wysłać plików"
# Skrót hasła idzie przez wejście, a nie w poleceniu, które widać na liście procesów.
printf '%s\n' "$SKROT" | polacz 'umask 077; cat > /opt/zatrzask/nowe/skrot' || blad "nie udało się wysłać plików"

krok "Uruchamiam"
WYNIK="$(polacz "PORT=$PORT ADRESY='$ADRESY' bash -s" <<'ZDALNIE'
set -u
K=/opt/zatrzask; ENV=/etc/zatrzask.env; NOWY=0
blad() { echo "BLAD $*"; exit; }
id zatrzask >/dev/null 2>&1 || useradd --system --no-create-home --shell /usr/sbin/nologin zatrzask || blad "nie można utworzyć użytkownika"
mkdir -p /var/lib/zatrzask && chown zatrzask: /var/lib/zatrzask && chmod 700 /var/lib/zatrzask
if [ ! -f $ENV ]; then
  NOWY=1
  (umask 077; {
    echo "PORT=$PORT"; echo "KATALOG_DANYCH=/var/lib/zatrzask"; echo "PUBLICZNY_HOST=${ADRESY%% *}"
    echo "HASLO_PANELU_SKROT=$(cat $K/nowe/skrot)"
    echo "TRYB_TESTOWY=$(od -An -N16 -tx1 /dev/urandom | tr -d ' \n')"
  } > $ENV)
fi
rm -f $K/nowe/skrot
chmod 755 $K $K/nowe/zatrzask; chmod 644 $K/nowe/zatrzask-windows.exe
[ ! -f $K/zatrzask ] || cp -p $K/zatrzask $K/zatrzask.poprzedni
mv -f $K/nowe/zatrzask $K/nowe/zatrzask-windows.exe $K/ && rmdir $K/nowe
cat > /etc/systemd/system/zatrzask.service <<'USLUGA'
[Unit]
Description=Zatrzask: DNS z blokowaniem domen
Wants=network-online.target
After=network-online.target

[Service]
ExecStart=/opt/zatrzask/zatrzask
EnvironmentFile=/etc/zatrzask.env
User=zatrzask
NoNewPrivileges=true
Restart=always
RestartSec=3

[Install]
WantedBy=multi-user.target
USLUGA
PORT="$(sed -n 's/^PORT=//p' $ENV)"
systemctl daemon-reload; systemctl enable -q zatrzask
dziala() {
  systemctl restart zatrzask
  for _ in 1 2 3 4 5 6 7 8 9 10; do
    sleep 0.5; [ "$(curl -s -m 2 "http://127.0.0.1:$PORT/zdrowie")" = OK ] && return 0
  done
  return 1
}
if ! dziala; then
  journalctl -u zatrzask -n 5 --no-pager -o cat | sed 's/^/  /'
  if [ -f $K/zatrzask.poprzedni ]; then
    mv -f $K/zatrzask.poprzedni $K/zatrzask; dziala && blad "nowa wersja nie działa, więc wróciła poprzednia"
  fi
  systemctl disable -q --now zatrzask; [ $NOWY = 0 ] || rm -f $ENV
  blad "serwer się nie uruchomił"
fi
echo "OK $(sed -n 's/^PUBLICZNY_HOST=//p' $ENV)"
ZDALNIE
)"
echo "$WYNIK" | grep -vE '^(OK|BLAD) '
WYNIK="$(echo "$WYNIK" | grep -E '^(OK|BLAD) ' | tail -1)"
case "$WYNIK" in OK*) HOST="${WYNIK#OK }" ;; *) blad "${WYNIK#BLAD }" ;; esac

krok "Sprawdzam publiczny adres"
odpowiada() {
  local _
  for _ in 1 2 3 4 5; do [ "$(curl -s -m 8 "https://$1/zdrowie")" = OK ] && return 0; sleep 2; done
  return 1
}
if ! odpowiada "$HOST"; then
  NOWY_HOST=""
  if [ "${INFO##* }" = nowy ]; then
    for A in $ADRESY; do
      if [ "$A" != "$HOST" ] && odpowiada "$A"; then NOWY_HOST="$A"; break; fi
    done
  fi
  [ -n "$NOWY_HOST" ] || blad "serwer działa, ale nie odpowiada pod https://$HOST. Zajrzyj do docs/VPS.md"
  HOST="$NOWY_HOST"
  polacz "sed -i 's/^PUBLICZNY_HOST=.*/PUBLICZNY_HOST=$HOST/' /etc/zatrzask.env && systemctl restart zatrzask" || blad "nie udało się zmienić adresu"
  odpowiada "$HOST" || blad "serwer przestał odpowiadać pod https://$HOST"
fi
echo "https://$HOST działa."

if [ "${INFO##* }" = nowy ]; then
  krok "Test blokowania"
  KOD="$(polacz "sed -n 's/^TRYB_TESTOWY=//p' /etc/zatrzask.env")" ../narzedzia/sprawdz.sh "https://$HOST" || blad "test nie przeszedł"
fi

echo
echo "Gotowe. Panel: https://$HOST"
echo "Dodaj urządzenia w zakładce Urządzenia i zainstaluj na nich DNS."
command -v open >/dev/null && open "https://$HOST"
exit 0
