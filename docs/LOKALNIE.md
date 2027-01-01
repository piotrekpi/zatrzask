# Uruchomienie na własnym Macu

Bez hostingu i bez kosztów. Mac i inne urządzenia w domowej sieci naprawdę korzystają z tego DNS, dopóki okno
Terminala jest otwarte.

## Uruchomienie

1. Zainstaluj [Go](https://go.dev/dl/) (instalator dla macOS).
2. Pobierz projekt i uruchom:

```bash
git clone https://github.com/piotrekpi/zatrzask.git
```

```bash
./zatrzask/Zatrzask-lokalnie.command
```

3. Ustal hasło do panelu i wybierz, kto ma używać DNS: tylko Mac albo Mac i inne urządzenia.
4. Panel otworzy się w przeglądarce. macOS może zapytać o hasło administratora przy zmianie
   DNS i o zgodę na połączenia przychodzące. Zgoda jest potrzebna tylko dla innych urządzeń.

**Inne urządzenia** (ta sama sieć Wi-Fi): panel → Urządzenia → wybierz lub dodaj urządzenie
i wykonaj pokazane kroki. Wpisz też jego adres IP, bo po nim Zatrzask je rozpoznaje. Urządzenie
bez wpisanego adresu jest traktowane jak iPhone z listy. Po teście przywróć na nim automatyczny DNS,
inaczej ta sieć przestanie na nim działać.

## Co sprawdzić

- [ ] Panel pokazuje przy urządzeniu „Połączony”.
- [ ] Włączam blokadę, czekam minutę: tiktok.com i instagram.com się nie otwierają, a wikipedia.org tak.
- [ ] Aplikacje TikTok i Instagram na iPhonie nie wczytują nowych treści.
- [ ] Telefon z profilem blokującym X i Mac z profilem blokującym YouTube: każde blokuje tylko swoje.
- [ ] Aktywnego profilu nie da się złagodzić.
- [ ] Ctrl+C w Terminalu i internet na Macu działa normalnie.

W Chrome, Edge i Brave wyłącz „Bezpieczny DNS”, jeśli wybrano w nim konkretnego dostawcę.
Test automatyczny, w drugim oknie, gdy blokada jest wyłączona:

```bash
./zatrzask/Zatrzask-lokalnie.command test
```

## Gdy nie działa internet

Skrypt sam przywraca poprzedni DNS. Jeśli Mac wyłączył się w trakcie testu:

```bash
./zatrzask/Zatrzask-lokalnie.command napraw
```

Ręcznie: Ustawienia systemowe → Sieć → Wi-Fi → Szczegóły → DNS → usuń `127.0.0.1`.

## Czego nie da się sprawdzić lokalnie

- Karty NFC i instalatorów: potrzebują publicznego adresu HTTPS.
- Działania poza domem i po uśpieniu Maca.

Blokadę wyłącza lokalnie tylko wyjście awaryjne (10 minut czekania, 3 razy w miesiącu).
Po zatrzymaniu serwera możesz zacząć od nowa, usuwając katalog `serwer/dane` (hasło, profile, stan blokady).
Opcja 2 obsługuje wszystkie urządzenia w tej samej sieci, więc używaj go w domu.
