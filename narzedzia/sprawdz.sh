#!/bin/bash
# Sprawdza działający serwer Zatrzask. Użycie: ./narzedzia/sprawdz.sh https://adres-serwera
# Kod testowy (zmienna TRYB_TESTOWY z serwera) wpisujesz, gdy skrypt o niego poprosi.
# Skrypt włącza i wyłącza blokadę pierwszego urządzenia z panelu, więc uruchamiaj go, gdy
# nie jest zablokowane. Do pełnego testu potrzebne są co najmniej dwa urządzenia.
set -u
ADRES="${1:?Podaj adres serwera, np. https://zatrzask.up.railway.app}"
ADRES="${ADRES%/}"
if [ -z "${KOD:-}" ]; then
  read -r -s -p "Kod testowy: " KOD; echo
fi
BLEDY=0

wynik() { # opis, oczekiwane, otrzymane
  if [ "$2" = "$3" ]; then echo "  OK    $1"; else echo "  BŁĄD  $1 (oczekiwano: $2, jest: $3)"; BLEDY=$((BLEDY + 1)); fi
}
api() { # metoda, ścieżka; kod trafia do curl przez wejście, a nie przez listę procesów
  printf 'header = "Authorization: Bearer %s"\n' "$KOD" | curl -sS -m 20 -K - -X "$1" "$ADRES$2"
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
WLACZONA=0
sprzatnij() { rm -f "$PLIK"; [ $WLACZONA = 1 ] && api POST "/test/wylacz/$ID" >/dev/null; }
trap sprzatnij EXIT

wynik "serwer odpowiada" OK "$(curl -sS -m 20 "$ADRES/zdrowie")"
STAN="$(api GET /test/stan)"
ID="$(echo "$STAN" | awk 'NR == 1 { print $1 }')"
PIERWSZE="$(echo "$STAN" | awk 'NR == 1 { print $3 }')"
DRUGIE="$(echo "$STAN" | awk 'NR == 2 && $2 == "wylaczona" { print $3 }')"
if [ -z "$PIERWSZE" ] || [ -z "$DRUGIE" ]; then
  echo "  BŁĄD  zły kod testowy, brak trybu testowego albo drugie urządzenie jest zablokowane"; exit 1
fi
if [ "$(echo "$STAN" | awk 'NR == 1 { print $2 }')" != wylaczona ]; then
  echo "  BŁĄD  blokada pierwszego urządzenia już trwa, więc kończę bez zmian"; exit 1
fi

echo "Obcy nie mogą używać serwera:"
wynik "zły tajny adres" "http 404" "$(zapytaj "$ADRES/dns/zgaduje" example.com 1)"
wynik "standardowy adres /dns-query" "http 404" "$(zapytaj "$ADRES/dns-query" example.com 1)"

echo "Blokada wyłączona:"
wynik "example.com działa" adres "$(zapytaj "$PIERWSZE" example.com 1)"
wynik "tiktok.com działa" adres "$(zapytaj "$PIERWSZE" tiktok.com 1)"

echo "Blokada pierwszego urządzenia włączona:"
wynik "włączenie" OK "$(api POST "/test/wlacz/$ID/nauka")"; WLACZONA=1
for d in tiktok.com www.instagram.com m.facebook.com www.youtube.com x.com; do
  wynik "$d zablokowana (IPv4)" zablokowana "$(zapytaj "$PIERWSZE" $d 1)"
done
wynik "www.tiktok.com zablokowana (IPv6)" zablokowana "$(zapytaj "$PIERWSZE" www.tiktok.com 28)"
wynik "www.youtube.com zablokowana (HTTPS/65)" pusta "$(zapytaj "$PIERWSZE" www.youtube.com 65)"
wynik "example.com nadal działa" adres "$(zapytaj "$PIERWSZE" example.com 1)"
wynik "drugie urządzenie nie jest zablokowane" adres "$(zapytaj "$DRUGIE" tiktok.com 1)"
wynik "zmiana profilu odrzucona" "blokada już trwa" "$(api POST "/test/wlacz/$ID/noc")"

echo "Po wyłączeniu:"
wynik "wyłączenie" OK "$(api POST "/test/wylacz/$ID")"; WLACZONA=0
wynik "tiktok.com znowu działa" adres "$(zapytaj "$PIERWSZE" tiktok.com 1)"

echo
if [ $BLEDY = 0 ]; then echo "Wszystko działa."; else echo "Błędy: $BLEDY"; exit 1; fi
