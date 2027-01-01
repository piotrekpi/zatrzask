package blokada

import (
	"slices"
	"time"
	_ "time/tzdata" // obraz serwera nie ma bazy stref czasowych
)

// Wyjście awaryjne: bez karty, ale po czekaniu i najwyżej kilka razy w miesiącu.
const (
	WyjscNaMiesiac = 3
	CzasCzekania   = 10 * time.Minute
	// CzasNaUzycie: potem gotowe wyjście przepada, żeby nie dało się go trzymać na zapas.
	CzasNaUzycie = 10 * time.Minute
)

// Strefa wyznacza początek miesiąca i godziny pokazywane w panelu.
var Strefa = func() *time.Location {
	s, err := time.LoadLocation("Europe/Warsaw")
	if err != nil {
		panic(err)
	}
	return s
}()

type wyjscie struct {
	Od         time.Time `json:"od"`
	Urzadzenia []string  `json:"urzadzenia"` // zablokowane w chwili rozpoczęcia
}

type StanWyjscia struct {
	Zostalo    int       // użycia do końca miesiąca
	Trwa       bool      // czekanie albo gotowe do użycia
	Gotowe     time.Time // od kiedy można odblokować
	Koniec     time.Time // kiedy przepada
	Urzadzenia []string
}

func (s *stan) wyjsciaWMiesiacu(teraz time.Time) []time.Time {
	r, mies, _ := teraz.In(Strefa).Date()
	var w []time.Time
	for _, t := range s.UzyteWyjscia {
		if r2, m2, _ := t.In(Strefa).Date(); r2 == r && m2 == mies {
			w = append(w, t)
		}
	}
	return w
}

func (s *stan) stanWyjscia(teraz time.Time) StanWyjscia {
	w := StanWyjscia{Zostalo: max(0, WyjscNaMiesiac-len(s.wyjsciaWMiesiacu(teraz)))}
	if s.Wyjscie == nil {
		return w
	}
	gotowe := s.Wyjscie.Od.Add(CzasCzekania)
	if koniec := gotowe.Add(CzasNaUzycie); teraz.Before(koniec) {
		w.Trwa, w.Gotowe, w.Koniec, w.Urzadzenia = true, gotowe, koniec, slices.Clone(s.Wyjscie.Urzadzenia)
	}
	return w
}

func (m *Magazyn) Wyjscie() StanWyjscia {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.stan.stanWyjscia(m.teraz())
}

func (m *Magazyn) ZacznijWyjscie() error {
	return m.zmien(func(s *stan) error {
		w := s.stanWyjscia(m.teraz())
		switch {
		case !s.trwaBlokada():
			return zlyFormularz("Nic nie jest zablokowane.")
		case !slices.ContainsFunc(s.Urzadzenia, mozliwaDoZdjecia):
			return zlyFormularz("Trwa tryb bez odwrotu. Skończy się sam.")
		case w.Trwa:
			return nil // ponowne naciśnięcie nie zaczyna czekania od nowa
		case w.Zostalo == 0:
			return zlyFormularz("W tym miesiącu nie masz już wyjść awaryjnych.")
		}
		n := &wyjscie{Od: m.teraz().UTC()}
		for _, u := range s.Urzadzenia {
			if mozliwaDoZdjecia(u) {
				n.Urzadzenia = append(n.Urzadzenia, u.ID)
			}
		}
		s.Wyjscie = n
		return nil
	})
}

func mozliwaDoZdjecia(u Urzadzenie) bool { return u.Blokada != nil && !u.Blokada.BezOdwrotu }

func (m *Magazyn) AnulujWyjscie() error {
	return m.zmien(func(s *stan) error { s.Wyjscie = nil; return nil })
}

// UzyjWyjscia odblokowuje urządzenia, które były zablokowane, gdy zaczęło się czekanie.
func (m *Magazyn) UzyjWyjscia() error {
	return m.zmien(func(s *stan) error {
		teraz := m.teraz()
		w := s.stanWyjscia(teraz)
		switch {
		case !w.Trwa:
			return zlyFormularz("To wyjście awaryjne wygasło. Zacznij od nowa.")
		case teraz.Before(w.Gotowe):
			return zlyFormularz("Jeszcze chwila. Wyjście awaryjne otworzy się po 10 minutach.")
		case w.Zostalo == 0:
			return zlyFormularz("W tym miesiącu nie masz już wyjść awaryjnych.")
		}
		for _, id := range w.Urzadzenia {
			if u := s.urzadzenie(id); u != nil && mozliwaDoZdjecia(*u) {
				s.zakoncz(u, teraz, KoniecAwaryjny)
			}
		}
		s.UzyteWyjscia = append(s.wyjsciaWMiesiacu(teraz), teraz.UTC())
		s.Wyjscie = nil
		return nil
	})
}

// pominWWyjsciu: urządzenie odblokowane kartą nie może skorzystać z czekania, które zaczęło się
// przed jego następną blokadą.
func (s *stan) pominWWyjsciu(id string) {
	if s.Wyjscie == nil {
		return
	}
	n := *s.Wyjscie
	n.Urzadzenia = slices.DeleteFunc(slices.Clone(n.Urzadzenia), func(x string) bool { return x == id })
	if s.Wyjscie = &n; len(n.Urzadzenia) == 0 {
		s.Wyjscie = nil
	}
}
