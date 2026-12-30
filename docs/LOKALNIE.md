# Uruchomienie na własnym Macu

Bez hostingu i bez kosztów. Mac i iPhone naprawdę korzystają z tego DNS, dopóki okno
Terminala jest otwarte.

> Skrypt testowałem na Linuksie z bash 3.2 i atrapami poleceń macOS. Na prawdziwym Macu
> jeszcze nie był uruchamiany.

## Uruchomienie

1. Zainstaluj [Go](https://go.dev/dl/) (instalator dla macOS).
2. Pobierz projekt i uruchom:

```bash
git clone https://github.com/piotrekpi/zatrzask.git
```

```bash
./zatrzask/Zatrzask-lokalnie.command
```

3. Ustal hasło do panelu i wybierz, kto ma używać DNS: tylko Mac albo Mac i iPhone.
4. Panel otworzy się w przeglądarce. macOS może zapytać o hasło administratora przy zmianie
   DNS i o zgodę na połączenia przychodzące. Zgoda jest potrzebna tylko dla iPhone'a.

**iPhone** (ta sama sieć Wi-Fi): Ustawienia → Wi-Fi → (i) przy sieci → Skonfiguruj DNS →
Ręcznie. Usuń wpisane serwery i dodaj adres, który pokazał skrypt. Po teście wróć tam
i wybierz **Automatycznie**, inaczej ta sieć przestanie działać na telefonie.

## Co sprawdzić

- [ ] Panel pokazuje przy urządzeniu „DNS: ostatni kontakt: przed chwilą”.
- [ ] Włączam blokadę, czekam minutę: tiktok.com i instagram.com się nie otwierają, a wikipedia.org tak.
- [ ] Aplikacje TikTok i Instagram na iPhonie nie wczytują nowych treści.
- [ ] Aktywnego profilu nie da się złagodzić.
- [ ] Ctrl+C w Terminalu i internet na Macu działa normalnie.

W Chrome, Edge i Brave wyłącz „Bezpieczny DNS”, jeśli wybrano w nim konkretnego dostawcę.
Test automatyczny, w drugim oknie, gdy blokada iPhone'a jest wyłączona:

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

- Karty NFC i profili `.mobileconfig`: potrzebują publicznego adresu HTTPS.
- Działania poza domem i po uśpieniu Maca.

Do czasu karty blokadę wyłącza przycisk „Wyłącz blokadę testowo”.
Po zatrzymaniu serwera możesz zacząć od nowa, usuwając katalog `serwer/dane` (hasło, profile, stan blokady).
Tryb „Mac i iPhone” obsługuje wszystkie urządzenia w tej samej sieci, więc używaj go w domu.
