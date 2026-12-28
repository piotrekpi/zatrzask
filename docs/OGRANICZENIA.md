# Ograniczenia i uprawnienia

Stan dokumentacji Apple: grudzień 2026. Informacje z forum są relacjami programistów
i wymagają sprawdzenia na urządzeniach.

## Czego nie da się zrobić

### iPhone
- **Wykluczyć obejścia.** Zgodę na Czas przed ekranem można cofnąć w Ustawieniach.
  `denyAppRemoval` nie gwarantuje ochrony przed usunięciem ([forum](https://developer.apple.com/forums/thread/860738)).
- **Zaznaczyć aplikacji za użytkownika.** Paczka blokuje domeny, a aplikacje trzeba raz
  wskazać w systemowym oknie. Apple nie ujawnia, co wybrano.
- **Przekroczyć limitów:** [50 aplikacji](https://developer.apple.com/documentation/managedsettings/shieldsettings/applications-swift.property)
  i [50 domen](https://developer.apple.com/documentation/managedsettings/webcontentsettings/filterpolicy/specific(_:)) naraz.
- **Monitorować odcinków krótszych niż [15 minut](https://developer.apple.com/documentation/deviceactivity/deviceactivitycenter/monitoringerror/intervaltooshort).**
  Do 10 minut wyjścia awaryjnego posłuży ostrzeżenie przed końcem dłuższego odcinka.
- **Wysyłać poleceń do Maca w tle.** Aplikacja musi być otwarta.

### Karta NFC
- Karty płatnicze i telefony się nie nadają.
- Identyfikator karty da się sklonować.

### Mac
- **Ochronić się przed administratorem.** Może on wyłączyć filtr lub usunąć aplikację.
- **Zatrzymać programu przed startem.** Wymaga to [zgody Apple na Endpoint Security](https://developer.apple.com/documentation/bundleresources/entitlements/com.apple.developer.endpoint-security.client).
  Program jest zamykany zaraz po uruchomieniu.
- **Zawsze poznać domeny.** Nazwa jest znana [tylko dla części połączeń](https://developer.apple.com/documentation/networkextension/nefiltersocketflow/remotehostname).
  Dla pozostałych czytamy ją z początku połączenia TLS. VPN i ECH mogą to ominąć.
- **Ryzyko:** [zgłoszenie z bety macOS 27](https://developer.apple.com/forums/thread/837709)
  o zaniku sieci przy minimalnym filtrze. Do sprawdzenia na początku etapu 3.

## Uprawnienia

| Co | Czego potrzeba |
|---|---|
| Family Controls | Na własnym iPhonie wersja deweloperska. Dystrybucja wymaga [zgody Apple](https://developer.apple.com/documentation/familycontrols/requesting-the-family-controls-entitlement), także dla rozszerzeń. |
| NFC | Near Field Communication Tag Reading i `NFCReaderUsageDescription` |
| Filtr na Macu | Network Extensions (Content Filter), System Extension, aplikacja w `/Applications`, zgoda w Ustawieniach |
| Sieć lokalna | `NSLocalNetworkUsageDescription`, `NSBonjourServices`; zgoda na iPhonie i na Macu od macOS 15 ([TN3179](https://developer.apple.com/documentation/technotes/tn3179-understanding-local-network-privacy)) |
