package blokada

import (
	"testing"
	"time"
)

func TestWyjscieAwaryjne(t *testing.T) {
	katalog := t.TempDir()
	czas := time.Date(2027, 1, 31, 20, 0, 0, 0, time.UTC)
	otworzZZegarem := func() *Magazyn {
		m := otworz(t, katalog)
		m.teraz = func() time.Time { return czas }
		return m
	}
	m := otworzZZegarem()
	trwa := func(id string) bool { s, _ := m.Urzadzenie(id); return s.Blokada != nil }
	blad := func(co string, err error) {
		t.Helper()
		if err == nil {
			t.Errorf("%s: brak błędu", co)
		}
	}
	dobrze := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	blad("bez blokady", m.ZacznijWyjscie())
	dobrze(m.Wlacz(Wybor{Telefon, "nauka"}))
	blad("bez czekania", m.UzyjWyjscia())

	dobrze(m.ZacznijWyjscie())
	dobrze(m.Wlacz(Wybor{Mac, "nauka"})) // zablokowany później, więc nie skorzysta
	czas = czas.Add(CzasCzekania - time.Second)
	dobrze(m.ZacznijWyjscie()) // nie zaczyna od nowa
	blad("za wcześnie", m.UzyjWyjscia())
	m = otworzZZegarem() // restart nie przerywa czekania
	czas = czas.Add(time.Second)
	dobrze(m.UzyjWyjscia())
	if trwa(Telefon) || !trwa(Mac) || m.Wyjscie().Zostalo != 2 {
		t.Errorf("po użyciu: telefon %v, mac %v, %+v", trwa(Telefon), trwa(Mac), m.Wyjscie())
	}
	blad("drugie użycie", m.UzyjWyjscia())

	// Nieużyte przepada i nic nie kosztuje.
	dobrze(m.ZacznijWyjscie())
	czas = czas.Add(CzasCzekania + CzasNaUzycie)
	blad("po terminie", m.UzyjWyjscia())
	if w := m.Wyjscie(); w.Trwa || w.Zostalo != 2 {
		t.Errorf("po terminie: %+v", w)
	}

	// Karta w trakcie czekania je kasuje, więc nie zadziała na następną blokadę.
	dobrze(m.ZacznijWyjscie())
	dobrze(m.Wylacz(Mac))
	dobrze(m.Wlacz(Wybor{Mac, "nauka"}))
	czas = czas.Add(CzasCzekania)
	blad("czekanie sprzed blokady", m.UzyjWyjscia())

	for range 2 {
		dobrze(m.ZacznijWyjscie())
		czas = czas.Add(CzasCzekania)
		dobrze(m.UzyjWyjscia())
		dobrze(m.Wlacz(Wybor{Mac, "nauka"}))
	}
	m = otworzZZegarem()
	blad("czwarte w miesiącu", m.ZacznijWyjscie())
	czas = time.Date(2027, 1, 31, 22, 59, 0, 0, time.UTC)
	blad("23:59 w Polsce", m.ZacznijWyjscie())
	czas = czas.Add(time.Minute) // 1 lutego w Polsce
	if m.Wyjscie().Zostalo != 3 {
		t.Error("limit nie odnowił się w nowym miesiącu")
	}
	dobrze(m.ZacznijWyjscie())
	dobrze(m.AnulujWyjscie())
	czas = czas.Add(CzasCzekania)
	blad("po anulowaniu", m.UzyjWyjscia())
	if !trwa(Mac) {
		t.Error("blokada zniknęła")
	}
}
