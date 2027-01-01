# Plan

Status: **zaakceptowany (wersja 3)**.
Zastępuje poprzednie: bez Czasu przed ekranem i bez aplikacji na iPhone'a.

## Jak to działa

1. Instalator (na iPhonie i Macu profil `.mobileconfig`) kieruje cały DNS urządzenia na jego tajny adres DoH.
2. Gdy blokada jest włączona, serwer dla domen z list i ich subdomen zwraca `0.0.0.0` / `::`,
   a na zapytania HTTPS (65) pustą odpowiedź. Resztę przekazuje do zewnętrznego resolvera.
3. Przyłożenie karty NTAG 424 DNA otwiera na iPhonie jednorazowy, podpisany adres.
4. Serwer sprawdza podpis i licznik, a strona pyta, które urządzenia odblokować.

## Struktura

```
serwer/               Go: jeden program z resolverem i panelem
  resolver/             DoH, reguły, przekazywanie zapytań
  blokada/              stan urządzeń, profile, wyjście awaryjne
  karta/                podpis SUN i licznik
  panel/                logowanie i strony WWW po polsku
  instalator/           profil dla iPhone'a i Maca, adres dopisywany do pliku .exe
  agent/                program dla Windows
  filtry/               pobieranie list: reklamy, 18+, oszustwa, hazard
  uslugi.json           domeny serwisów do wyboru w profilu
  Dockerfile
mac/                  Swift: aplikacja w pasku menu, budowana skryptem
Wdroz-na-serwer.command    instaluje i aktualizuje serwer na VPS
Zatrzask-lokalnie.command  uruchamia wszystko na Macu, bez hostingu
docs/                 instrukcje: hosting, profile, karta, testy, awaria
```

## Etapy

- [x] **1. Resolver** - DoH, tajne adresy, reguły, testy, wdrożenie na Railway
- [x] **2. Panel** - logowanie, usługi, własne domeny, wyjątki, profile, blokada
- [ ] **3. Urządzenia** - dowolna liczba, osobne profile, [instalatory](URZADZENIA.md) dla iOS, macOS, Windows i Androida
- [x] **4. NFC** - [karta](KARTA.md), licznik, strona odblokowania, wyjście awaryjne. NTAG215 sprawdzona w praktyce, NTAG 424 DNA jeszcze nie
- [ ] **5. Mac** - aplikacja w pasku menu

Po każdym etapie powstaje instrukcja testu. Blokadę wyłącza karta
albo wyjście awaryjne. Wyłącznik testowy jest usunięty z kodu.

## Decyzje projektowe

- **Stan** jest tylko na serwerze, osobno dla każdego urządzenia, w pliku na trwałym dysku.
- **Podczas blokady** reguły można zaostrzać, ale nie łagodzić. Dotyczy to też profili,
  wyjątków, kart i tajnych adresów.
- **Adres z karty** jest zużywany przy pierwszym otwarciu. Potem przeglądarka ma 2 minuty
  na wybór, co odblokować.
- **Aplikacja na Maca** ma własny token: może czytać stan i włączać blokadę, nic więcej.
- **Wyjście awaryjne** jest w panelu: łącznie 3 użycia w miesiącu, po 10 minutach.
  Gotowe wyjście przepada po kolejnych 10 minutach.
  Czas liczy serwer, więc zmiana zegara w telefonie nic nie daje.
- **Prywatność.** Zapytań nie zapisujemy. Zostaje tylko godzina ostatniego kontaktu
  urządzenia, żeby wykryć wyłączony DNS.
- **Dostęp.** Bez poprawnego tajnego adresu resolver odmawia odpowiedzi. Dodatkowo
  działa limit zapytań.

## Klucze

| Sekret | Gdzie |
|---|---|
| Klucz AES karty | na karcie, w aplikacji NFC.cool i na dysku serwera |
| Hasło do panelu | menedżer haseł; na serwerze tylko skrót |
| Tajne adresy DoH | w profilach na urządzeniach i na dysku serwera |

Żaden sekret nie trafia do repo.

## Otwarte pytania

1. Wersje iOS i macOS.
2. Model iPhone'a (odczyt karty bez aplikacji: XS lub nowszy).
