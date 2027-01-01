# Etap 1: resolver

Serwer odpowiada na zapytania DNS Twoich urządzeń i blokuje domeny z `serwer/uslugi.json`.

Test na własnym Macu opisuje [LOKALNIE.md](LOKALNIE.md).

## Wdrożenie na Railway

Wdrożone 1 stycznia 2027 i sprawdzone skryptem `narzedzia/sprawdz.sh`: blokowanie, odmowa dla obcych
i zachowanie blokady po restarcie. Każda zmiana w `serwer/` na gałęzi `main` wdraża się sama,
z kilkusekundową przerwą.

Wymaga planu Hobby. Ustawienia usługi:

| Ustawienie | Wartość |
|---|---|
| Repozytorium i katalog | `piotrekpi/zatrzask`, `/serwer` |
| Region | EU West (Amsterdam) |
| Dysk (volume) | zamontowany w `/dane` |
| Healthcheck | `/zdrowie` |
| Usypianie (serverless) | wyłączone |
| Zmienna `HASLO_PANELU_SKROT` | skrót hasła, patrz niżej |
| Zmienna `TRYB_TESTOWY` | losowy kod, co najmniej 20 znaków |

Jeśli masz już hasło z uruchomienia lokalnego, skopiuj jego skrót i wklej go w Railway:

```bash
pbcopy < zatrzask/serwer/dane/haslo
```

Inny skrót utworzysz na Macu w katalogu `serwer`. Wpisz hasło, naciśnij Enter i skopiuj wynik
zaczynający się od `$2a$` (hasło będzie widoczne na ekranie):

```bash
go run . skrot-hasla
```

Bez dysku serwer celowo się nie uruchomi, bo każde wdrożenie kasowałoby blokadę.
Po wdrożeniu uruchom ten sam test z adresem `https://…up.railway.app`.

## Zmienne

| Zmienna | Znaczenie |
|---|---|
| `TRYB_TESTOWY` | Włącza wyłącznik testowy. Bez niej on nie istnieje. |
| `HASLO_PANELU_SKROT` | Skrót hasła do panelu. Lokalnie zastępuje ją plik `dane/haslo`. |
| `TRYB_LOKALNY` | Zwykły DNS w sieci domowej: `mac` albo `mac+siec`. Nie działa na hostingu. |
| `ZEWNETRZNY_DNS` | Zewnętrzne resolvery DoH po spacji. Domyślnie Cloudflare, a w razie awarii Google. |
| `PUBLICZNY_HOST` | Własna domena. Domyślnie adres z Railway. |
| `INSTALATOR_WINDOWS` | Plik programu dla Windows. Domyślnie `zatrzask-windows.exe` obok serwera (dodaje go Dockerfile). |
| `KATALOG_DANYCH` | Miejsce na stan. Domyślnie dysk Railway, a lokalnie `dane/`. |

## Warto wiedzieć

- **Tajne adresy działają jak hasła.** Kto zna adres, może używać Twojego DNS.
- **Serwer nie zapisuje zapytań.** Railway zapisuje jednak w swoich logach HTTP porę
  zapytania i ścieżkę, czyli tajny adres (sprawdzone). Widzą je osoby z dostępem do projektu.
- **Zewnętrzny resolver** widzi pytane domeny, ale z adresu serwera, a nie Twojego.
- **iCloud Private Relay** nie zadziała na urządzeniach z tym DNS, także bez blokady.
  Inaczej omijałby serwer.
- **Podczas blokady** nie działają też popularne serwery DoH, np. `dns.google`.
