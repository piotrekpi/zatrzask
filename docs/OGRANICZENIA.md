# Ograniczenia i wymagania

Stan na grudzień 2026.

## Profil DNS

- Działa od iOS 14 i macOS 11. W wersji 27 jest [oznaczony jako przestarzały](https://developer.apple.com/documentation/devicemanagement/dnssettings),
  ale nadal dopuszcza ręczną instalację ([schemat Apple](https://github.com/apple/device-management/blob/release/mdm/profiles/com.apple.dnsSettings.managed.yaml)).
- Następca od wersji 27: [`com.apple.configuration.network.dns-settings`](https://developer.apple.com/documentation/devicemanagement/networkdnssettings).
- `AllowFailover` (powrót do zwykłego DNS przy awarii) działa od iOS 26 i macOS 26.
- Zakaz wyłączania DNS działa tylko na urządzeniach nadzorowanych.

## Co może ominąć blokadę

- Wyłączenie DNS lub usunięcie profilu w Ustawieniach.
- VPN, iCloud Private Relay i „Bezpieczny DNS” w Chrome, Edge i Brave.
- Zainstalowanie DNS innego, niezablokowanego urządzenia z panelu.
- Aplikacje z własnym DNS lub stałymi adresami IP.
- Otwarte połączenia i pamięć podręczna DNS: strona może jeszcze chwilę działać.
- Właściciel serwera: ma dostęp do hostingu, więc może zmienić kod lub zatrzymać usługę.

DNS widzi domenę, a nie podstronę. Nie zamyka też aplikacji: otworzą się, ale bez treści.

## Windows i Android

- Zobacz [URZADZENIA.md](URZADZENIA.md).
- Na komputerze z Windows nie zadziałają nazwy z domowej sieci (np. `drukarka.lan`) ani strony
  logowania w publicznym Wi-Fi. Na ten czas zatrzymaj usługę „Zatrzask DNS”.

## Karta NFC

- iPhone XS lub nowszy [odczytuje kartę bez aplikacji](https://developer.apple.com/documentation/corenfc/adding-support-for-background-tag-reading).
  Telefon musi być w użyciu, bez trybu samolotowego i z zamkniętym aparatem.
- Do odblokowania telefon potrzebuje internetu.

## Hosting

Wybrany jest [własny VPS](VPS.md). Dla Railway:

- [Plan Free usypia usługi](https://docs.railway.com/pricing/free-plan), więc się nie nadaje.
- [Plan Hobby: 5 USD miesięcznie, w tym 5 USD zużycia](https://docs.railway.com/pricing/plans).
- Usługa z dyskiem ma [krótką przerwę przy każdym wdrożeniu](https://docs.railway.com/volumes/reference).
