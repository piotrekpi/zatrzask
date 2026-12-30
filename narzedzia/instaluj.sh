#!/bin/bash
# Działa na serwerze VPS (Debian 12+, Ubuntu 24.04+). Wysyła go i uruchamia narzedzia/wdroz.sh.
# Pierwsza instalacja: instaluj.sh dns.twojadomena.pl. Aktualizacja: bez domeny.
set -euo pipefail
cd "$(dirname "$0")"

PORT=18053
ENV=/etc/zatrzask.env
DANE=/var/lib/zatrzask
PROGRAM=/usr/local/lib/zatrzask
CADDYFILE=/etc/caddy/Caddyfile
ZNACZNIK="# Zatrzask: plik tworzy instaluj.sh"

stop() { echo; echo "BŁĄD: $*" >&2; exit 1; }
krok() { echo; echo "==> $*"; }

# --- sprawdzanie: do końca tej części nic się na serwerze nie zmienia poza drobnymi pakietami ---

[ "$(id -u)" = 0 ] || stop "uruchom jako root"
. /etc/os-release
case "${ID:-}" in debian) MINIMUM=12 ;; ubuntu) MINIMUM=24 ;; *) MINIMUM="" ;; esac
[ -n "$MINIMUM" ] && [ "${VERSION_ID%%.*}" -ge "$MINIMUM" ] 2>/dev/null ||
  stop "potrzebny jest Debian 12+ albo Ubuntu 24.04+, a tu jest: ${PRETTY_NAME:-nieznany system}"
NOWY="zatrzask-$(dpkg --print-architecture)"
[ -f "$NOWY" ] || stop "nieobsługiwany procesor: $(uname -m)"

# Nie ruszamy cudzych stron, które już działają na tym serwerze. Podmienić wolno tylko plik nasz
# albo nietknięty plik z pakietu. dpkg -V zgłasza zmiany kodem błędu, więc czytamy jego tekst.
if [ -f $CADDYFILE ] && ! grep -qF "$ZNACZNIK" $CADDYFILE &&
  { ! dpkg -S $CADDYFILE >/dev/null 2>&1 || [[ "$(dpkg -V caddy 2>&1 || true)" == *"$CADDYFILE"* ]]; }; then
  stop "Caddy obsługuje tu już inną stronę ($CADDYFILE). Nic nie zmieniam."
fi

krok "Sprawdzam serwer i domenę"
export DEBIAN_FRONTEND=noninteractive
apt-get update -qq
apt-get install -y -qq ca-certificates curl iproute2 openssl >/dev/null
ZAJETE="$(ss -Hltnp '( sport = :80 or sport = :443 )' | grep -v '"caddy"' || true)"
[ -z "$ZAJETE" ] || { echo "$ZAJETE"; stop "port 80 lub 443 zajmuje inny program. Nic nie zmieniam."; }

HOST="${1:-}"
[ -n "$HOST" ] || HOST="$(sed -n 's/^PUBLICZNY_HOST=//p' $ENV 2>/dev/null || true)"
HOST="${HOST,,}"
[[ "$HOST" =~ ^[a-z0-9.-]+\.[a-z0-9-]+$ ]] || stop "podaj domenę, np. dns.twojadomena.pl"
IP="$(curl -4 -fsS -m 15 https://api.ipify.org)" || stop "nie udało się ustalić publicznego adresu IPv4"
ADRESY="$(getent ahostsv4 "$HOST" | awk '{ print $1 }' || true)"
grep -qxF "$IP" <<< "$ADRESY" ||
  stop "$HOST nie wskazuje na $IP. Dodaj u sprzedawcy domeny rekord A: $HOST -> $IP i spróbuj za kilka minut. W Cloudflare wyłącz przy nim pomarańczową chmurkę."
IP6="$(getent ahostsv6 "$HOST" | awk '$1 ~ /:/ && $1 !~ /^::ffff:/ && !byl++ { print $1 }' || true)"
[ -z "$IP6" ] || grep -qF " $IP6/" <<< "$(ip -6 addr show scope global)" ||
  stop "$HOST ma też rekord AAAA ($IP6), który nie wskazuje na ten serwer. Usuń go u sprzedawcy domeny."
echo "https://$HOST"

# --- instalacja ---

krok "Instaluję"
apt-get install -y -qq caddy >/dev/null
install -d -m 755 $PROGRAM
install -m 755 "$NOWY" $PROGRAM/zatrzask
install -m 644 zatrzask-windows.exe $PROGRAM/zatrzask-windows.exe
id zatrzask >/dev/null 2>&1 || useradd --system --no-create-home --shell /usr/sbin/nologin zatrzask
install -d -m 700 -o zatrzask -g zatrzask $DANE

if [ ! -f $DANE/haslo ]; then
  echo; echo "Ustal hasło do panelu (co najmniej 10 znaków, znaki się nie pokazują)."
  while :; do
    read -r -s -p "Hasło: " H1 || exit 1; echo
    read -r -s -p "Powtórz: " H2 || exit 1; echo
    if [ "$H1" != "$H2" ]; then echo "Hasła się różnią."; continue; fi
    printf '%s\n' "$H1" | runuser -u zatrzask -- env KATALOG_DANYCH=$DANE $PROGRAM/zatrzask ustaw-haslo && break
  done
  unset H1 H2
fi

KOD="$(sed -n 's/^TRYB_TESTOWY=//p' $ENV 2>/dev/null || true)"
[ -f $ENV ] || KOD="$(openssl rand -hex 16)"
(umask 077; cat > $ENV <<EOF
NASLUCH=127.0.0.1
PORT=$PORT
PUBLICZNY_HOST=$HOST
KATALOG_DANYCH=$DANE
EOF
[ -z "$KOD" ] || echo "TRYB_TESTOWY=$KOD" >> $ENV)

cat > /etc/systemd/system/zatrzask.service <<EOF
[Unit]
Description=Zatrzask: DNS z blokowaniem domen
Wants=network-online.target
After=network-online.target

[Service]
ExecStart=$PROGRAM/zatrzask
EnvironmentFile=$ENV
User=zatrzask
StateDirectory=zatrzask
StateDirectoryMode=0700
Restart=always
RestartSec=2
NoNewPrivileges=yes
ProtectSystem=strict
ProtectHome=yes
PrivateTmp=yes
PrivateDevices=yes
ProtectKernelTunables=yes
ProtectControlGroups=yes
RestrictAddressFamilies=AF_INET AF_INET6 AF_UNIX
CapabilityBoundingSet=

[Install]
WantedBy=multi-user.target
EOF
# Wykluczony dziennik błędów zawierałby tajne adresy DoH. X-Real-IP musi ustawiać Caddy, bo na nim
# opiera się limit prób logowania, a klient mógłby wpisać tam cokolwiek.
cat > $CADDYFILE <<EOF
$ZNACZNIK
{
	log {
		exclude http.log.error
	}
}

$HOST {
	reverse_proxy 127.0.0.1:$PORT {
		header_up X-Real-IP {remote_host}
	}
}
EOF
systemctl daemon-reload
systemctl enable -q zatrzask caddy
systemctl restart zatrzask caddy
if command -v ufw >/dev/null && [[ "$(LC_ALL=C ufw status)" == *"Status: active"* ]]; then
  ufw allow 80/tcp >/dev/null; ufw allow 443 >/dev/null
fi
sleep 1
systemctl is-active -q zatrzask || { journalctl -u zatrzask -n 15 --no-pager; stop "serwer się nie uruchomił"; }

krok "Czekam na certyfikat HTTPS (do 90 sekund)"
for _ in $(seq 45); do
  if curl -fsS -m 5 "https://$HOST/zdrowie" >/dev/null 2>&1; then
    if [ -n "$KOD" ]; then
      krok "Sprawdzam działanie"
      KOD="$KOD" bash ./sprawdz.sh "https://$HOST" || echo "Test nie przeszedł. Jeśli trwa blokada, to normalne: serwer działa, a test wykonasz po jej zakończeniu."
    fi
    echo; echo "Gotowe. Panel: https://$HOST"
    exit 0
  fi
  sleep 2
done
stop "serwer działa, ale nie ma HTTPS. Otwórz porty 80 i 443 w zaporze w panelu dostawcy VPS i uruchom instalację ponownie. Szczegóły: journalctl -u caddy -n 30"
