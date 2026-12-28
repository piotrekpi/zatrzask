# Plan

Status: **propozycja, czeka na akceptację**.

## Struktura

```
Zatrzask.xcodeproj
Wspolne/              pakiet Swift dla obu aplikacji
  Uslugi/uslugi.json    paczki domen
  Protokol/             szyfrowanie, podpisy, parowanie
  Awaryjne/             licznik 3/miesiąc i 10 minut
  Tests/
iPhone/
  Aplikacja/            profile, NFC, parowanie, ekran blokady
  EkranBlokady/         rozszerzenie: wygląd blokady
  Monitor/              rozszerzenie: odliczanie w tle
Mac/
  Aplikacja/            pasek menu, listy, kod QR
  Straznik/             zamyka programy, startuje z systemem
  Filtr/                System Extension, stan blokady
docs/
```

## Etapy

- [ ] **1. iPhone** - profile, paczki, własne domeny, włączanie blokady
- [ ] **2. NFC** - karta główna i zapasowa, wyłączanie po skanie
- [ ] **3. Mac** - filtr domen, zamykanie programów, pasek menu
- [ ] **4. Połączenie** - parowanie QR, włączanie i odblokowanie Maca z telefonu
- [ ] **5. Zabezpieczenia** - restart, wyjście awaryjne, blokada edycji, testy awarii

Po każdym etapie powstaje instrukcja testu na prawdziwych urządzeniach.
Etapy 1 i 3 mają wyłącznik testowy tylko w wersji Debug. Znika on po etapach 2 i 4.

## Decyzje projektowe

- **Odblokowanie Maca.** Mac wysyła jednorazowe, krótko ważne wyzwanie, a iPhone je
  podpisuje. Podpis sprawdza System Extension, a nie aplikacja w pasku menu.
- **Potwierdzenie.** iPhone pokazuje „Odblokowany” dopiero po podpisanym potwierdzeniu
  z Maca. W innym razie: „Brak potwierdzenia, Mac może być nadal zablokowany”.
- **Sieć.** Bonjour i Network framework, także z połączeniem bezpośrednim (peer-to-peer),
  bo sieci uczelniane często izolują urządzenia.
- **Wyjście awaryjne.** Każde urządzenie ma własne 3 użycia w miesiącu. Zmiana zegara
  nie skraca 10 minut, a restart zaczyna odliczanie od nowa.
- **Filtr przepuszcza w razie wątpliwości.** Poza blokadą nie sprawdza ruchu.

## Otwarte pytania

1. Wersje iOS, macOS i Xcode (domyślnie: minimum iOS 17 i macOS 14).
2. Rodzaj karty NFC (zalecana naklejka NTAG213 lub NTAG215).
3. Czy Mac pozwala włączyć blokadę przed sparowaniem z iPhone'em (propozycja: nie).
