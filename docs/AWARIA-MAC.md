# Awaria filtra na Macu

> Kroki na podstawie dokumentacji i forum Apple. **Jeszcze niesprawdzone z tą aplikacją.**
> Nazwy w Ustawieniach mogą się różnić między wersjami macOS.

Wykonuj po kolei, aż wróci internet:

1. **Wyłącz filtr:** Ustawienia systemowe → Sieć → Filtry → Zatrzask.
2. **Usuń aplikację:** przenieś Zatrzask z `/Applications` do Kosza i potwierdź usunięcie
   rozszerzenia. [System odinstaluje je razem z aplikacją](https://developer.apple.com/documentation/systemextensions/installing-system-extensions-and-drivers).
3. **Uruchom Maca ponownie.** Czasem rozszerzenie znika dopiero wtedy.

Listę zainstalowanych rozszerzeń pokaże:

```bash
systemextensionsctl list
```

`systemextensionsctl uninstall` [wymaga wyłączenia ochrony SIP](https://developer.apple.com/forums/thread/785261).
To ostateczność: po usunięciu rozszerzenia SIP trzeba włączyć z powrotem.
