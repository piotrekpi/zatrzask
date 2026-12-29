# Plan

Status: **propozycja 2 (blokowanie przez DNS), czeka na akceptację**.

Zmiana względem propozycji 1: strony blokuje własny serwer DNS, a nie filtr
Network Extension na Macu. Serwer zastępuje też łączność przez sieć lokalną.

## Jak to działa

1. Na iPhonie i Macu jest konfiguracja szyfrowanego DNS (DoH). Kieruje do serwera
   Zatrzasku **tylko domeny z list blokad** (`matchDomains`). Reszta internetu używa
   zwykłego DNS.
2. Blokada włączona: serwer odpowiada, że domena nie istnieje.
   Blokada wyłączona: serwer podaje prawdziwy adres z krótkim czasem ważności.
3. Aplikacje na iPhonie blokuje Czas przed ekranem (ManagedSettings). Programy na Macu
   zamyka Strażnik.
4. Po skanie karty iPhone podpisuje polecenie odblokowania, a serwer sprawdza podpis.

## Struktura

```
Zatrzask.xcodeproj
Serwer/               serwer DNS (DoH) i stan blokad, w kontenerze
Wspolne/              pakiet Swift dla obu aplikacji
  Uslugi/uslugi.json    paczki domen
  Protokol/             podpisy, szyfrowanie, parowanie
  Awaryjne/             licznik 3/miesiąc i 10 minut
  Tests/
iPhone/
  Aplikacja/            profile, NFC, parowanie, ustawienia DNS
  EkranBlokady/         rozszerzenie: wygląd blokady
  Monitor/              rozszerzenie: odliczanie w tle
Mac/
  Aplikacja/            pasek menu, listy, kod QR, ustawienia DNS
  Straznik/             zamyka programy, startuje z systemem
docs/
```

## Etapy

- [ ] **1. iPhone** - serwer DNS, profile, paczki, własne domeny, włączanie blokady
- [ ] **2. NFC** - karta główna i zapasowa, wyłączanie po skanie
- [ ] **3. Mac** - ustawienia DNS, zamykanie programów, pasek menu
- [ ] **4. Połączenie** - parowanie QR, włączanie i odblokowanie Maca z telefonu
- [ ] **5. Zabezpieczenia** - restart, wyjście awaryjne, blokada edycji, testy awarii

Po każdym etapie powstaje instrukcja testu na prawdziwych urządzeniach.
Etapy 1 i 3 mają wyłącznik testowy tylko w wersji Debug. Znika on po etapach 2 i 4.

## Decyzje projektowe

- **Odblokowanie.** Serwer wydaje jednorazowe, krótko ważne wyzwanie, a iPhone je
  podpisuje. Mac nie ma klucza, którym mógłby odblokować się sam.
- **Potwierdzenie.** iPhone osobno pokazuje, czy serwer odblokował strony i czy Mac
  potwierdził odblokowanie programów. Brak odpowiedzi nigdy nie wygląda jak sukces.
- **Awaria serwera.** Nie działają tylko domeny z list, reszta internetu działa.
- **Dostęp.** Każde urządzenie ma własny tajny adres DoH, więc obcy nie używają serwera.
- **Wyjście awaryjne.** Każde urządzenie ma własne 3 użycia w miesiącu i 10 minut
  oczekiwania. Działa także bez serwera.

## Otwarte pytania

1. Gdzie stanie serwer: gotowy hosting z HTTPS czy VPS z własną domeną.
2. Wersje iOS, macOS i Xcode (domyślnie: minimum iOS 17 i macOS 14).
3. Rodzaj karty NFC (zalecana naklejka NTAG213 lub NTAG215).
4. Czy Mac pozwala włączyć blokadę przed sparowaniem z iPhone'em (propozycja: nie).
