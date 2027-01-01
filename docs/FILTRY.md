# Filtry

Filtry działają stale, osobno na każdym urządzeniu. Blokada z profilu działa niezależnie od nich.

| Filtr | Listy |
|---|---|
| Reklamy i śledzenie | [HaGeZi Multi Pro](https://github.com/hagezi/dns-blocklists), [OISD Big](https://oisd.nl), [AdGuard DNS](https://github.com/AdguardTeam/AdGuardSDNSFilter), [polskie filtry CertyficateIT](https://github.com/MajkiIT/polish-ads-filter) |
| Strony 18+ | HaGeZi NSFW, OISD NSFW, HaGeZi: wyszukiwarki bez SafeSearch |
| Oszustwa i wirusy | [CERT Polska](https://cert.pl/lista-ostrzezen/), [KADhosts](https://github.com/PolishFiltersTeam/KADhosts), HaGeZi Threat Intelligence |
| Hazard | HaGeZi Gambling, [rejestr Ministerstwa Finansów](https://hazard.mf.gov.pl) |

Serwer pobiera listy sam, co 12 godzin, i trzyma je na swoim dysku. Gdy lista jest niedostępna albo
uszkodzona (za krótka lub blokująca np. google.com), zostaje jej ostatnia dobra wersja.

## Dlaczego te listy

Pomiar z 1 stycznia 2027, porównanych 19 list:

| | Zestaw testowy d3ward | EasyList | EasyPrivacy |
|---|---|---|---|
| HaGeZi Pro | 95% | 90% | 37% |
| OISD Big | 93% | 76% | 16% |
| AdGuard DNS | 79% | 100% | 74% |
| **Wybrany zestaw** | **98%** | **100%** | **78%** |

Z 233 sprawdzonych zwykłych usług (banki, sklepy, uczelnie, praca, rozrywka) zestaw blokuje jedną: branch.io.
Ostrzejsze listy (HaGeZi Pro++ i Ultimate, GoodbyeAds) dodają 1–4 punkty procentowe, ale blokują też zwykłe strony.

## Jak to działa

- Reklamodawca ukryty za nazwą strony (CNAME) też jest blokowany.
- Filtr 18+ kieruje Google, Bing i DuckDuckGo na ich serwery z bezpiecznym wyszukiwaniem.
- Włączenie filtra działa najpóźniej po 5 minutach.
- W trakcie blokady urządzenia nie można wyłączyć jego filtrów ani dodać wyjątków.

## Czego nie zatrzymają

- Reklam w YouTube, Instagramie, Facebooku, TikToku i X: przychodzą z [tych samych adresów co treść](https://adguard.com/en/support/adguard-mini-android/about/about_the_settings/video_browser/youtube_hard_to_block.html).
- Pojedynczych treści 18+ na X, Reddicie czy Telegramie. Można zablokować cały serwis w profilu.

Kliknięcie reklamy w Google może skończyć się błędem. Zwykłe wyniki działają.

Ikony serwisów: [Simple Icons](https://simpleicons.org) (CC0). Znaki towarowe należą do ich właścicieli.
