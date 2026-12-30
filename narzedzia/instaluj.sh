#!/bin/bash
# Instaluje lub aktualizuje serwer Zatrzask na Debianie 12 lub 13. Uruchamiaj jako root:
#   bash narzedzia/instaluj.sh [twoja.domena.pl]
# Bez domeny używa darmowego adresu z IP serwera, np. 203-0-113-7.sslip.io.
set -euo pipefail

GO=1.27.5
GO_SHA_amd64=174b28eaedab04ef98bf14ee72d24122d14f66fcde618c76028b61d9f88fff91
GO_SHA_arm64=6646f0fca41f88090aef3ebbfc2b93a80b33c329f16f8a140302809eea0ebbdb
PORT=18053
ENV=/etc/zatrzask.env
CADDYFILE=/etc/caddy/Caddyfile
ZNACZNIK="# Zatrzask: plik tworzy instaluj.sh"

stop() { echo; echo "BŁĄD: $*" >&2; exit 1; }
krok() { echo; echo "==> $*"; }

[ "$(id -u)" = 0 ] || stop "uruchom jako root (najpierw: su -)"
. /etc/os-release
[ "${ID:-}" = debian ] && [ "${VERSION_ID%%.*}" -ge 12 ] 2>/dev/null || stop "potrzebny jest Debian 12 lub nowszy"
ARCH="$(dpkg --print-architecture)"
SHA="GO_SHA_$ARCH"
[ -n "${!SHA:-}" ] || stop "nieobsługiwany procesor: $ARCH"
KOD_ZRODLOWY="$(cd "$(dirname "$0")/../serwer" && pwd)"

# Nie ruszamy cudzych stron, które już działają na tym serwerze.
if [ -f $CADDYFILE ] && ! grep -qF "$ZNACZNIK" $CADDYFILE && dpkg -V caddy 2>/dev/null | grep -q $CADDYFILE; then
  stop "Caddy obsługuje tu już inną stronę ($CADDYFILE). Nie nadpisuję jej."
fi

krok "Instaluję potrzebne pakiety"
export DEBIAN_FRONTEND=noninteractive
apt-get update -q
apt-get install -y -q ca-certificates curl iproute2 openssl
ZAJETE="$(ss -Hltnp '( sport = :80 or sport = :443 )' | grep -v '"caddy"' || true)"
[ -z "$ZAJETE" ] || { echo "$ZAJETE"; stop "port 80 lub 443 zajmuje inny program"; }
apt-get install -y -q caddy

krok "Ustalam adres"
IP="$(curl -4 -fsS -m 15 https://api.ipify.org)" || stop "nie udało się ustalić publicznego adresu IPv4"
HOST="${1:-}"
[ -n "$HOST" ] || HOST="$(sed -n 's/^PUBLICZNY_HOST=//p' $ENV 2>/dev/null || true)"
[ -n "$HOST" ] || HOST="${IP//./-}.sslip.io"
HOST="${HOST,,}"
[[ "$HOST" =~ ^[a-z0-9.-]+\.[a-z0-9-]+$ ]] || stop "podaj samą domenę, np. dns.przyklad.pl"
getent ahostsv4 "$HOST" | awk '{ print $1 }' | grep -qxF "$IP" ||
  stop "$HOST nie wskazuje na $IP. Dodaj u sprzedawcy domeny rekord A: $HOST -> $IP i spróbuj za kilka minut."
echo "https://$HOST"

krok "Buduję serwer (to może chwilę potrwać)"
TMP="$(mktemp -d)"
trap 'chmod -R u+w "$TMP" && rm -rf "$TMP"' EXIT
curl -fsSL -o "$TMP/go.tgz" "https://go.dev/dl/go$GO.linux-$ARCH.tar.gz"
echo "${!SHA}  $TMP/go.tgz" | sha256sum -c --quiet || stop "pobrany kompilator Go jest uszkodzony"
tar -C "$TMP" -xzf "$TMP/go.tgz"
(cd "$KOD_ZRODLOWY" && HOME="$TMP" GOPATH="$TMP/gopath" GOCACHE="$TMP/cache" GOTOOLCHAIN=local CGO_ENABLED=0 \
  "$TMP/go/bin/go" build -trimpath -ldflags="-s -w" -o "$TMP/zatrzask" .)
install -m 755 "$TMP/zatrzask" /usr/local/bin/zatrzask

krok "Ustawiam usługę"
id zatrzask >/dev/null 2>&1 || useradd --system --no-create-home --shell /usr/sbin/nologin zatrzask
KOD="$(sed -n 's/^TRYB_TESTOWY=//p' $ENV 2>/dev/null || true)"
[ -f $ENV ] || KOD="$(openssl rand -hex 16)"
(umask 077; cat > $ENV <<EOF
NASLUCH=127.0.0.1
PORT=$PORT
PUBLICZNY_HOST=$HOST
KATALOG_DANYCH=/var/lib/zatrzask
EOF
[ -z "$KOD" ] || echo "TRYB_TESTOWY=$KOD" >> $ENV)
cat > /etc/systemd/system/zatrzask.service <<'EOF'
[Unit]
Description=Zatrzask: DNS z blokowaniem domen
Wants=network-online.target
After=network-online.target

[Service]
ExecStart=/usr/local/bin/zatrzask
EnvironmentFile=/etc/zatrzask.env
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
# Wykluczony dziennik błędów zawierałby tajne adresy DoH.
cat > $CADDYFILE <<EOF
$ZNACZNIK
{
	log {
		exclude http.log.error
	}
}

$HOST {
	reverse_proxy 127.0.0.1:$PORT
}
EOF
systemctl daemon-reload
systemctl enable -q zatrzask caddy
systemctl restart zatrzask caddy
if command -v ufw >/dev/null && ufw status | grep -q '^Status: active'; then
  ufw allow 80/tcp >/dev/null; ufw allow 443 >/dev/null
fi
sleep 1
systemctl is-active -q zatrzask || { journalctl -u zatrzask -n 15 --no-pager; stop "serwer się nie uruchomił"; }

krok "Czekam na certyfikat HTTPS (do 90 sekund)"
for _ in $(seq 45); do
  if curl -fsS -m 5 "https://$HOST/zdrowie" >/dev/null 2>&1; then
    echo "Gotowe: https://$HOST"
    if [ -n "$KOD" ]; then
      krok "Sprawdzam działanie"
      KOD="$KOD" bash "$KOD_ZRODLOWY/../narzedzia/sprawdz.sh" "https://$HOST"
    fi
    exit 0
  fi
  sleep 2
done
stop "serwer działa, ale nie ma HTTPS. Otwórz porty 80 i 443 w zaporze w panelu dostawcy VPS i uruchom instalator ponownie. Szczegóły: journalctl -u caddy -n 30"
