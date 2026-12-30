# Awaria serwera: jak odzyskać internet

> **Jeszcze niesprawdzone z tym projektem.** Nazwy w Ustawieniach mogą się różnić
> między wersjami systemu.

## Co się stanie

- **iOS 26 / macOS 26 i nowsze:** profil pozwala wrócić do zwykłego DNS. Internet powinien
  działać, ale blokada w tym czasie nie działa.
- **Windows:** po około 15 sekundach program sam przechodzi na publiczny DNS.
- **Android (Intra):** strony przestaną się otwierać, aż wyłączysz Intrę.
- **Starsze wersje iOS i macOS:** strony przestaną się otwierać, aż wykonasz kroki poniżej.

## iPhone

1. Ustawienia → Ogólne → VPN i zarządzanie urządzeniem → DNS → **Automatyczny**.
2. Jeśli to nie pomoże, w tym samym miejscu usuń profil Zatrzask.

## Mac

1. Ustawienia systemowe → Sieć → VPN i filtry → wyłącz DNS Zatrzask.
2. Jeśli to nie pomoże: Ustawienia systemowe → Ogólne → Zarządzanie urządzeniem → usuń
   profil Zatrzask.

## Windows

1. Ustawienia → Aplikacje → Zainstalowane aplikacje → Zatrzask DNS → Odinstaluj.
2. Jeśli to nie pomoże: Ustawienia → Sieć i internet → Wi-Fi (lub Ethernet) → Przypisanie serwera
   DNS → Edytuj → **Automatyczne (DHCP)**.

## Android

Otwórz Intrę i ją wyłącz. Jeśli włączono „Stały VPN”, wyłącz go w ustawieniach VPN.
