# Karta NFC

> Obliczenia sprawdzone na przykładzie z dokumentu NXP i na symulowanej karcie.
> **Jeszcze niesprawdzone z prawdziwą kartą.** Nazwy w aplikacji mogą się trochę różnić.

## Co jest potrzebne

- Karta lub naklejka **NTAG 424 DNA**. Na razie może być NTAG215 (opis na dole).
- iPhone XS lub nowszy.
- Aplikacja [NFC.cool Tools](https://apps.apple.com/app/id1249686798).

## Ustawienie

1. W panelu otwórz **Urządzenia → Karta NFC → Dodaj kartę**. Blokada musi być wyłączona.
2. W NFC.cool odczytaj kartę i zapisz na niej link z panelu (rodzaj: URL).
3. Na ekranie **NTAG 424** ustaw **Key 0** jako klucz **hex** z panelu.
4. Włącz **SUN** w trybie **Encrypted**. Jeśli aplikacja pyta o klucze, w obu miejscach wybierz Key 0.
5. Zamknij aplikację, przyłóż kartę do góry iPhone'a i dotknij powiadomienia.
   Strona pokaże „Karta dodana”.

Nie włączaj w aplikacji opcji Random UID, LRP ani „Never” w prawach dostępu. Części z nich nie da się cofnąć.

## Odblokowanie

Przyłóż kartę do odblokowanego iPhone'a, dotknij powiadomienia, wybierz urządzenia i naciśnij
**Odblokuj**. Masz na to 2 minuty. Mac i Windows też odblokowujesz telefonem.

Strona nie może sama włączyć czytnika NFC, bo Safari na iPhonie tego nie obsługuje. Robi to system.

## Bez karty: wyjście awaryjne

W panelu, gdy trwa blokada, wybierz **Nie mam karty** i zacznij czekanie. Po 10 minutach pojawi się
przycisk **Odblokuj**, ważny przez kolejne 10 minut. Możesz użyć go 3 razy w miesiącu. Czas i limit
liczy serwer. Rezygnacja i niewykorzystane czekanie nie zużywają limitu.

## Gdy coś nie działa

| Strona pokazuje | Co zrobić |
|---|---|
| Karta nie wysyła podpisu | Włącz SUN (krok 4) |
| Karta ma jeszcze klucz fabryczny | Ustaw Key 0 (krok 3) |
| Nie znam tej karty | Porównaj klucz na karcie z kluczem w panelu |
| Ten link był już użyty | Przyłóż kartę jeszcze raz |

## Zabezpieczenia

- Każde przyłożenie daje nowy podpisany link. Serwer przyjmuje go raz i odrzuca starsze.
- W trakcie blokady nie można dodać ani usunąć karty.
- Panel pokazuje klucz tylko do chwili dodania karty. Serwer trzyma go na swoim dysku.

## NTAG215 na czas oczekiwania

1. W panelu wybierz **Dodaj NTAG215 (tymczasowo)** i skopiuj link.
2. W NFC.cool zapisz go na karcie (rodzaj: URL). Nie blokuj karty na stałe.
3. Przyłóż kartę do iPhone'a i dotknij powiadomienia.

Ta karta wysyła zawsze ten sam link. Kto go zna, odblokuje urządzenia bez karty. Link można odczytać
z karty dowolną aplikacją NFC i zobaczyć w logach HTTP Railway. Po dodaniu NTAG 424 DNA serwer
usuwa karty NTAG215, a ich linki przestają działać.
