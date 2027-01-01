#!/bin/bash
# Sprawdza działający serwer Zatrzask. Niczego na nim nie zmienia. Użycie: ./narzedzia/sprawdz.sh
# Wpisz tajny adres DoH urządzenia z panelu (https://.../dns/...), gdy skrypt o niego poprosi.
# Uruchom dwa razy: z wyłączoną i z włączoną blokadą tego urządzenia.
set -u
if [ -z "${DOH:-}" ]; then
  read -r -s -p "Tajny adres DoH urządzenia: " DOH; echo
fi
case "$DOH" in http*://*/dns/?*) ;; *) echo "To nie jest adres DoH z panelu."; exit 1 ;; esac
ADRES="${DOH%/dns/*}"
BLEDY=0

wynik() { # opis, oczekiwane, otrzymane
  if [ "$2" = "$3" ]; then echo "  OK    $1"; else echo "  BŁĄD  $1 (oczekiwano: $2, jest: $3)"; BLEDY=$((BLEDY + 1)); fi
}
zapytaj() { # adres DoH, domena, typ -> "zablokowana", "pusta", "adres", "http NNN" lub "kod N"
  local ramka='\000\000\001\000\000\001\000\000\000\000\000\000' czesc tresc status b n suma=0 i
  local IFS=.
  for czesc in $2; do ramka="$ramka$(printf '\\%03o' "${#czesc}")$czesc"; done
  unset IFS
  ramka="$ramka\\000\\000$(printf '\\%03o' "$3")\\000\\001"
  tresc="$(printf "$ramka" | curl -sS -m 20 -H 'Content-Type: application/dns-message' --data-binary @- \
    -o "$PLIK" -w '%{http_code}' "$1")"
  status=$?
  if [ $status -ne 0 ] || [ "$tresc" != 200 ]; then echo "http $tresc"; return; fi
  b=($(od -An -v -tu1 "$PLIK")); n=${#b[@]}
  if [ $((b[3] & 15)) -ne 0 ]; then echo "kod $((b[3] & 15))"; return; fi
  if [ $((b[6] * 256 + b[7])) -eq 0 ]; then echo pusta; return; fi
  if [ "$3" = 1 ] || [ "$3" = 28 ]; then
    for ((i = n - ($3 == 1 ? 4 : 16); i < n; i++)); do suma=$((suma + b[i])); done
    if [ $suma -eq 0 ]; then echo zablokowana; return; fi
  fi
  echo adres
}

PLIK="$(mktemp)"
trap 'rm -f "$PLIK"' EXIT

wynik "serwer odpowiada" OK "$(curl -sS -m 20 "$ADRES/zdrowie")"
echo "Obcy nie mogą używać serwera:"
wynik "zły tajny adres" "http 404" "$(zapytaj "$ADRES/dns/zgaduje" example.com 1)"
wynik "standardowy adres /dns-query" "http 404" "$(zapytaj "$ADRES/dns-query" example.com 1)"

STAN="$(curl -sS -m 20 "$ADRES/stan/${DOH##*/}")"
case "$STAN" in
  wolne)
    echo "Blokada wyłączona:"
    wynik "example.com działa" adres "$(zapytaj "$DOH" example.com 1)" ;;
  zablokowane)
    echo "Blokada włączona (profil ze wszystkimi pięcioma serwisami):"
    for d in tiktok.com www.instagram.com m.facebook.com www.youtube.com x.com; do
      wynik "$d zablokowana (IPv4)" zablokowana "$(zapytaj "$DOH" $d 1)"
    done
    wynik "www.tiktok.com zablokowana (IPv6)" zablokowana "$(zapytaj "$DOH" www.tiktok.com 28)"
    wynik "www.youtube.com zablokowana (HTTPS/65)" pusta "$(zapytaj "$DOH" www.youtube.com 65)"
    wynik "example.com nadal działa" adres "$(zapytaj "$DOH" example.com 1)" ;;
  *) wynik "tajny adres jest poprawny" wolne "$STAN" ;;
esac

echo
if [ $BLEDY = 0 ]; then echo "Wszystko działa."; else echo "Błędy: $BLEDY"; exit 1; fi
