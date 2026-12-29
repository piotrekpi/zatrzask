# Ograniczenia i uprawnienia

Stan dokumentacji Apple: grudzień 2026. Informacje z forum są relacjami programistów
i wymagają sprawdzenia na urządzeniach.

## Czego nie da się zrobić

### DNS (oba urządzenia)
- **Włączyć za użytkownika.** Konfigurację DNS [trzeba raz włączyć w Ustawieniach](https://developer.apple.com/documentation/networkextension/nednssettingsmanager).
- **Zabronić jej wyłączenia.** [Blokada wyłączania działa tylko na urządzeniach nadzorowanych](https://developer.apple.com/documentation/devicemanagement/dnssettings).
  Aplikacja może wykryć wyłączenie i o nim przypomnieć.
- **Objąć programów z własnym DNS.** Chrome, Edge i Brave na Macu [mogą pomijać systemowy DNS](https://cleanbrowsing.org/support/troubleshooting/chrome-edge-macos-profiles).
  Trzeba w nich wyłączyć „Bezpieczny DNS”. VPN także może ominąć blokadę.
- **Przerwać otwartych połączeń.** Już załadowana strona może chwilę działać.
- **Blokować części strony.** DNS widzi domenę, a nie adres konkretnej podstrony.
- **Do sprawdzenia na urządzeniach:** `matchDomains` w ustawieniach systemowego DNS,
  działanie z iCloud Private Relay oraz [`allowFailover`](https://developer.apple.com/documentation/networkextension/nednssettings/allowfailover) (od iOS 26 i macOS 26).

### iPhone
- **Wykluczyć obejścia.** Zgodę na Czas przed ekranem można cofnąć w Ustawieniach.
  `denyAppRemoval` nie gwarantuje ochrony przed usunięciem ([forum](https://developer.apple.com/forums/thread/860738)).
- **Zaznaczyć aplikacji za użytkownika.** Paczka blokuje domeny, a aplikacje trzeba raz
  wskazać w systemowym oknie. Apple nie ujawnia, co wybrano.
- **Przekroczyć limitów:** [50 aplikacji](https://developer.apple.com/documentation/managedsettings/shieldsettings/applications-swift.property) naraz.
  Domeny blokuje DNS, więc limit 50 domen z ManagedSettings ich nie dotyczy.
- **Monitorować odcinków krótszych niż [15 minut](https://developer.apple.com/documentation/deviceactivity/deviceactivitycenter/monitoringerror/intervaltooshort).**
  Do 10 minut wyjścia awaryjnego posłuży ostrzeżenie przed końcem dłuższego odcinka.

### Karta NFC
- Karty płatnicze i telefony się nie nadają.
- Identyfikator karty da się sklonować.

### Mac
- **Ochronić się przed administratorem.** Może on wyłączyć DNS lub usunąć aplikację.
- **Zatrzymać programu przed startem.** Wymaga to [zgody Apple na Endpoint Security](https://developer.apple.com/documentation/bundleresources/entitlements/com.apple.developer.endpoint-security.client).
  Program jest zamykany zaraz po uruchomieniu.

## Uprawnienia

| Co | Czego potrzeba |
|---|---|
| Family Controls | Na własnym iPhonie wersja deweloperska. Dystrybucja wymaga [zgody Apple](https://developer.apple.com/documentation/familycontrols/requesting-the-family-controls-entitlement), także dla rozszerzeń. |
| NFC | Near Field Communication Tag Reading i `NFCReaderUsageDescription` |
| DNS | Network Extensions (DNS Settings) w obu aplikacjach i włączenie w Ustawieniach |
