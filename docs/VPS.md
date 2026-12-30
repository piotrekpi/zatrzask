# Wdrożenie na własny VPS

Program buduje Twój Mac i wysyła go na serwer przez SSH. VPS nie potrzebuje dostępu do repo.

> Sprawdzone na Debianie 12 i Ubuntu 24.04 w kontenerach, z testowym certyfikatem. Na prawdziwym
> VPS i z certyfikatem Let's Encrypt jeszcze nie.

## Czego potrzebujesz

- VPS z Debianem 12+ albo Ubuntu 24.04+, publicznym adresem IPv4 i wolnymi portami 80 i 443.
  Jeśli działa tam już inna strona, instalator przerwie pracę i niczego nie zmieni.
- Domeny lub subdomeny. U sprzedawcy domeny dodaj rekord:

| Typ | Nazwa | Wartość |
|---|---|---|
| A | `dns` | adres IP Twojego VPS |

  Nie dodawaj rekordu AAAA. W Cloudflare wyłącz przy nim pomarańczową chmurkę.
- Go na Macu (jest już, jeśli działa u Ciebie wersja lokalna).

## Instalacja

Na Macu, z własnym użytkownikiem, adresem i domeną:

```bash
./zatrzask/narzedzia/wdroz.sh root@ADRES-IP dns.twojadomena.pl
```

Skrypt zapyta o hasło do SSH (jeśli nie używasz klucza) i o nowe hasło do panelu. Na końcu
uruchomi test i poda adres panelu. Certyfikat HTTPS odnawia się sam.

Port SSH inny niż 22: dopisz na początku np. `PORT_SSH=2222 `.

Serwer zaczyna z czystą listą urządzeń. Profile i urządzenia z wersji lokalnej dodaj jeszcze raz.

## Aktualizacja

```bash
git -C zatrzask pull
```

```bash
./zatrzask/narzedzia/wdroz.sh root@ADRES-IP
```

Hasło, profile, urządzenia i trwająca blokada zostają.

## Przydatne polecenia na VPS

| Co | Polecenie (jako root) |
|---|---|
| Czy działa | `systemctl status zatrzask caddy` |
| Ostatnie błędy | `journalctl -u zatrzask -u caddy -n 50` |
| Nowe hasło do panelu | `rm /var/lib/zatrzask/haslo`, a potem aktualizacja |
| Kopia zapasowa | skopiuj `/var/lib/zatrzask` (zawiera tajne adresy) |

Aktualizacje systemu na VPS są po Twojej stronie.

## Usuwanie

Najpierw odinstaluj Zatrzask na wszystkich urządzeniach, bo inaczej mogą stracić internet. Potem na VPS:

```bash
systemctl disable --now zatrzask caddy
```

```bash
rm -r /etc/zatrzask.env /etc/systemd/system/zatrzask.service /usr/local/lib/zatrzask /var/lib/zatrzask
```
