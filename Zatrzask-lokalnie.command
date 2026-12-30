#!/bin/bash
# Uruchamia Zatrzask na tym Macu, bez hostingu. Kliknij dwa razy albo wpisz w Terminalu:
#   ./Zatrzask-lokalnie.command          uruchom
#   ./Zatrzask-lokalnie.command test     sprawdź działający serwer (w drugim oknie)
#   ./Zatrzask-lokalnie.command napraw   przywróć zwykły DNS, gdy nie działa internet
set -u
cd "$(dirname "$0")/serwer" || exit 1
PATH="$PATH:/usr/local/go/bin:/opt/homebrew/bin"
umask 077
mkdir -p dane
export PORT="${PORT:-8080}" PORT_DNS="${PORT_DNS:-53}"
KOPIA=dane/poprzedni-dns # pierwsza linia: nazwa sieci, dalej: poprzednie serwery DNS
SERWER=""

ustaw_dns() { # nazwa sieci, serwery...
  networksetup -setdnsservers "$@" 2>/dev/null || sudo networksetup -setdnsservers "$@"
}
przywroc_dns() {
  [ -f $KOPIA ] || return 0
  local linia siec="" serwery=()
  while IFS= read -r linia; do
    if [ -z "$siec" ]; then siec="$linia"; else serwery+=("$linia"); fi
  done < $KOPIA
  [ ${#serwery[@]} -gt 0 ] || serwery=(empty)
  if ustaw_dns "$siec" "${serwery[@]}"; then
    rm -f $KOPIA; echo "Przywrócono zwykły DNS ($siec)."
  else
    echo "NIE UDAŁO SIĘ przywrócić DNS. Wpisz: networksetup -setdnsservers \"$siec\" empty"; return 1
  fi
}
koniec() {
  trap '' INT TERM HUP
  przywroc_dns
  if [ -n "$SERWER" ]; then kill "$SERWER" 2>/dev/null; wait "$SERWER" 2>/dev/null; fi
}
blad() { echo; echo "BŁĄD: $*"; exit 1; }
aktywna_siec() {
  local karta
  karta="$(route -n get default 2>/dev/null | awk '/interface:/ { print $2 }')"
  [ -n "$karta" ] || return 0
  networksetup -listnetworkserviceorder | awk -v k="Device: $karta)" '
    /^\([0-9*]+\) / { sub(/^\([0-9*]+\) /, ""); nazwa = $0; next }
    index($0, k) { print nazwa; exit }'
}

case "${1:-}" in
  "") ;;
  napraw) if [ -f $KOPIA ]; then przywroc_dns; else echo "DNS nie był zmieniony przez Zatrzask."; fi; exit ;;
  test) [ -f dane/kod-testowy ] || blad "najpierw uruchom Zatrzask"
        KOD="$(cat dane/kod-testowy)" exec ../narzedzia/sprawdz.sh "http://localhost:$PORT" ;;
  *) blad "nieznane polecenie: $1" ;;
esac

command -v go >/dev/null || blad "brakuje Go. Pobierz instalator dla macOS z https://go.dev/dl/ i uruchom ten plik jeszcze raz."
przywroc_dns || exit 1 # gdyby poprzednie uruchomienie przerwał np. restart Maca

echo "Buduję serwer (za pierwszym razem potrwa to dłużej)..."
go build -o dane/zatrzask . || blad "nie udało się zbudować serwera."

if [ ! -f dane/haslo ]; then
  echo; echo "Ustal hasło do panelu (co najmniej 10 znaków, znaki się nie pokazują)."
  while :; do
    read -r -s -p "Hasło: " H1 || exit 1; echo
    read -r -s -p "Powtórz: " H2 || exit 1; echo
    if [ "$H1" != "$H2" ]; then echo "Hasła się różnią."; continue; fi
    printf '%s\n' "$H1" | KATALOG_DANYCH=dane dane/zatrzask ustaw-haslo && break
  done
  unset H1 H2
fi
[ -f dane/kod-testowy ] || openssl rand -hex 16 > dane/kod-testowy

echo
echo "Co ma używać Zatrzasku?"
echo "  1) tylko ten Mac"
echo "  2) ten Mac i iPhone w tej samej sieci Wi-Fi"
echo "  3) nic, chcę tylko obejrzeć panel"
read -r -p "Wybierz 1, 2 lub 3: " WYBOR || exit 1
case "$WYBOR" in
  1) TRYB=mac ;; 2) TRYB=mac+telefon ;; 3) TRYB="" ;; *) blad "wybierz 1, 2 lub 3" ;;
esac

SIEC=""
if [ -n "$TRYB" ]; then
  SIEC="$(aktywna_siec)"
  [ -n "$SIEC" ] || blad "nie widzę aktywnej sieci. Połącz się z Wi-Fi i wyłącz VPN."
fi

trap koniec EXIT
trap 'exit 0' INT TERM HUP
KATALOG_DANYCH=dane NASLUCH=127.0.0.1 TRYB_LOKALNY="$TRYB" TRYB_TESTOWY="$(cat dane/kod-testowy)" dane/zatrzask &
SERWER=$!
for _ in 1 2 3 4 5 6 7 8 9 10; do
  sleep 0.5
  kill -0 $SERWER 2>/dev/null || { SERWER=""; blad "serwer się nie uruchomił (powód jest wyżej)."; }
  curl -fs -m 2 "http://localhost:$PORT/zdrowie" >/dev/null && break
done

if [ -n "$TRYB" ]; then
  # DNS zmieniamy dopiero, gdy wiemy, że serwer naprawdę odpowiada.
  dig +short +time=4 +tries=2 -p "$PORT_DNS" @127.0.0.1 example.com A | grep -q '^[0-9]' ||
    blad "lokalny DNS nie odpowiada, więc nie zmieniam ustawień. Ta sieć może blokować 1.1.1.1 i 8.8.8.8."
  {
    echo "$SIEC"
    networksetup -getdnsservers "$SIEC" | grep -E '^[0-9a-fA-F.:]+$' | grep -vx '127.0.0.1'
  } > $KOPIA
  ustaw_dns "$SIEC" 127.0.0.1 || blad "nie udało się zmienić DNS."
fi

echo
echo "Zatrzask działa: http://localhost:$PORT"
[ -z "$TRYB" ] || echo "Mac ($SIEC) używa go jako DNS."
if [ "$TRYB" = mac+telefon ]; then
  KARTA="$(route -n get default | awk '/interface:/ { print $2 }')"
  echo "iPhone: Ustawienia > Wi-Fi > (i) przy sieci > Skonfiguruj DNS > Ręcznie."
  echo "        Usuń wpisane serwery i dodaj: $(ipconfig getifaddr "$KARTA")"
  echo "        Po teście wróć tam i wybierz Automatycznie."
fi
echo "Nie zamykaj tego okna. Ctrl+C kończy i przywraca zwykły DNS."
echo
open "http://localhost:$PORT"
wait $SERWER
SERWER=""
