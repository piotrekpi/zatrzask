# Urządzenia i instalatory

Każde urządzenie ma własny tajny adres DNS, własny profil i własną blokadę. Telefon może
blokować X, a komputer YouTube, i jedno nie wpływa na drugie.

**Dodawanie:** panel → Urządzenia → Dodaj urządzenie. Strona urządzenia pokaże przycisk instalacji,
kod QR i link ważny 30 minut. Instalatory wymagają publicznego adresu HTTPS, czyli wdrożenia na
hosting. W domowej sieci DNS ustawia się ręcznie, a kroki są w panelu.

| System | Co się instaluje | Co sprawdzono |
|---|---|---|
| iPhone, iPad | profil `.mobileconfig` | poprawność pliku; na urządzeniu jeszcze nie |
| Mac | ten sam profil | poprawność pliku; na urządzeniu jeszcze nie |
| Windows 10 i 11 | program `.exe`, który działa jako usługa | w Wine; na prawdziwym Windowsie jeszcze nie |
| Android | aplikacja [Intra](https://play.google.com/store/apps/details?id=app.intra) z Twoim adresem | nazwy opcji w kodzie Intry; na telefonie jeszcze nie |

## Windows

- Instalator najpierw sprawdza połączenie z serwerem, a gdy usługa nie zadziała, cofa zmiany.
- Program odbiera DNS komputera na `127.0.0.1` i wysyła zapytania na serwer przez HTTPS.
- Poprzedni DNS wraca po odinstalowaniu i po zatrzymaniu usługi. W trakcie blokady program
  nie da się odinstalować zwykłą drogą.
- Nie ma płatnego podpisu, więc Windows pokaże ostrzeżenie. Smart App Control w Windows 11
  może go całkiem zablokować.
- Gdy serwer nie odpowiada przez co najmniej 15 sekund, program używa publicznego DNS, żeby
  nie odciąć internetu. Blokada wtedy nie działa.

## Android

Wbudowany „Prywatny DNS” przyjmuje samą nazwę serwera i łączy się na porcie 853. Railway
[sam przydziela port](https://docs.railway.com/networking/tcp-proxy), więc to ustawienie nie zadziała.
Na własnym VPS byłoby to możliwe, ale serwer jeszcze tego nie obsługuje. Dlatego potrzebna jest aplikacja. Intra zajmuje w telefonie miejsce VPN, więc nie działa razem z innym VPN.
