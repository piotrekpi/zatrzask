# Wdrożenie na VPS

Skrypt uruchamiasz na Macu. Buduje program, wysyła go przez SSH i włącza usługę `zatrzask`.
Tym samym poleceniem później aktualizujesz: hasło, profile i trwająca blokada zostają.

> Sprawdzone na serwerze testowym z Debianem 12. Na prawdziwym Mikrusie jeszcze nie.

## Mikrus

Potrzebne: Go na Macu i dane SSH z panelu Mikrusa.

```bash
./zatrzask/Wdroz-na-serwer.command root@NAZWA.mikrus.xyz PORT_SSH
```

Skrypt poprosi o hasło do serwera i o ustalenie hasła do panelu. Użyje portu 20000 + numer serwera
i [darmowej subdomeny z HTTPS](https://wiki.mikr.us/darmowa_subdomena_dla_vps/), np. `abc123-20123.wykr.es`.
Na koniec sam sprawdzi blokowanie.

## Inny serwer

Podaj też port i domenę. HTTPS musi już obsługiwać np. Caddy lub nginx, który przekazuje ruch na ten port
i ustawia nagłówek `X-Real-IP`.

```bash
./zatrzask/Wdroz-na-serwer.command root@SERWER 22 8080 dns.przyklad.pl
```

## Co jest na serwerze

| Ścieżka | Zawartość |
|---|---|
| `/opt/zatrzask` | program i instalator dla Windows |
| `/etc/zatrzask.env` | ustawienia, skrót hasła do panelu, kod testowy |
| `/var/lib/zatrzask` | urządzenia, profile i stan blokady |

Logi (bez pytanych domen):

```bash
journalctl -u zatrzask -n 50
```

Usunięcie z serwera. Najpierw odinstaluj DNS na urządzeniach:

```bash
systemctl disable --now zatrzask && rm -rf /opt/zatrzask /etc/zatrzask.env /etc/systemd/system/zatrzask.service /var/lib/zatrzask
```

## Bezpieczeństwo

- Hasło do SSH zmienisz na serwerze poleceniem `passwd`. Nikomu go nie podawaj, także w czacie.
- Szyfrowanie kończy się na serwerach Mikrusa i Cloudflare, więc technicznie mogą one widzieć pytane domeny.
- Port Zatrzasku jest dostępny także bez HTTPS. Panel otwieraj tylko przez adres `https://`.
- Aktualizacje systemu na VPS są po Twojej stronie.
