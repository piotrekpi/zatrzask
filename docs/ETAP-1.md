# Etap 1: resolver

Serwer odpowiada na zapytania DNS dwóch urządzeń i blokuje domeny z `serwer/uslugi.json`.
Panelu jeszcze nie ma, więc blokadę przełącza skrypt testowy.

## Test na Macu (bez Railway i bez kosztów)

Potrzebny jest [Go](https://go.dev/dl/): pobierz instalator dla macOS i kliknij dalej.

Pobierz repo:

```bash
git clone https://github.com/piotrekpi/zatrzask.git
```

W pierwszym oknie Terminala uruchom serwer i zostaw je otwarte:

```bash
cd zatrzask/serwer && TRYB_TESTOWY=moj-lokalny-kod-testowy go run .
```

W drugim oknie uruchom test. Gdy zapyta o kod, wpisz `moj-lokalny-kod-testowy`
(znaki się nie pokazują):

```bash
cd zatrzask && ./narzedzia/sprawdz.sh http://localhost:8080
```

Na końcu powinno być `Wszystko działa.` Serwer zatrzymasz przez Ctrl+C.
Ten test nie zmienia ustawień DNS Maca.

## Wdrożenie na Railway

Wymaga planu Hobby. Ustawienia usługi:

| Ustawienie | Wartość |
|---|---|
| Repozytorium i katalog | `piotrekpi/zatrzask`, `/serwer` |
| Region | EU West (Amsterdam) |
| Dysk (volume) | zamontowany w `/dane` |
| Healthcheck | `/zdrowie` |
| Usypianie (serverless) | wyłączone |
| Zmienna `TRYB_TESTOWY` | losowy kod, co najmniej 20 znaków |

Bez dysku serwer celowo się nie uruchomi, bo każde wdrożenie kasowałoby blokadę.
Po wdrożeniu uruchom ten sam test z adresem `https://…up.railway.app`.

## Zmienne

| Zmienna | Znaczenie |
|---|---|
| `TRYB_TESTOWY` | Włącza wyłącznik testowy. Bez niej on nie istnieje. |
| `ZEWNETRZNY_DNS` | Zewnętrzne resolvery DoH po spacji. Domyślnie Cloudflare, a w razie awarii Google. |
| `PUBLICZNY_HOST` | Własna domena. Domyślnie adres z Railway. |
| `KATALOG_DANYCH` | Miejsce na stan. Domyślnie dysk Railway, a lokalnie `dane/`. |

## Warto wiedzieć

- **Tajne adresy działają jak hasła.** Kto zna adres, może używać Twojego DNS.
- **Serwer nie zapisuje zapytań.** Railway może jednak zapisywać w swoich logach HTTP porę
  zapytania i ścieżkę, czyli tajny adres. Widzisz je Ty w swoim projekcie.
- **Zewnętrzny resolver** widzi pytane domeny, ale z adresu serwera, a nie Twojego.
- **iCloud Private Relay** nie zadziała na urządzeniach z tym DNS, także bez blokady.
  Inaczej omijałby serwer.
- **Podczas blokady** nie działają też popularne serwery DoH, np. `dns.google`.
