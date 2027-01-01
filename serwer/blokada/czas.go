package blokada

import (
	"context"
	"errors"
	"log/slog"
	"maps"
	"slices"
	"time"
)

const (
	MinCzas = 5 * time.Minute
	// MaksCzas chroni przed zablokowaniem się na wiele dni w trybie bez odwrotu. Godzina zapasu
	// jest na zmianę czasu z letniego na zimowy.
	MaksCzas   = 25 * time.Hour
	Przedluzka = 30 * time.Minute
)

var ErrBezOdwrotu = errors.New("trwa tryb bez odwrotu")

// Jak skończyła się blokada.
const (
	KoniecCzas     = "czas"
	KoniecKarta    = "karta"
	KoniecAwaryjny = "awaryjne"
)

// Sesja to zakończona blokada jednego urządzenia. Nie zawiera niczego o odwiedzanych stronach.
type Sesja struct {
	Urzadzenie string    `json:"urzadzenie"` // nazwa, bo urządzenie można potem usunąć
	Profil     string    `json:"profil"`
	Od         time.Time `json:"od"`
	Do         time.Time `json:"do"`
	Koniec     string    `json:"koniec"`
	BezOdwrotu bool      `json:"bez_odwrotu,omitempty"`
}

const maksSesji = 3000 // najstarsze znikają

// WlaczNa działa jak Wlacz, ale blokada sama się skończy. Zerowy czas: bez końca.
// W trybie bez odwrotu nie skróci jej ani karta, ani wyjście awaryjne.
func (m *Magazyn) WlaczNa(do time.Time, bezOdwrotu bool, wybory ...Wybor) error {
	return m.zmien(func(s *stan) error {
		if len(wybory) == 0 {
			return ErrNieznaneUrzadzenie
		}
		teraz := m.teraz()
		switch zostalo := do.Sub(teraz); {
		case do.IsZero() && bezOdwrotu:
			return zlyFormularz("Tryb bez odwrotu wymaga wybrania czasu.")
		case do.IsZero():
		case zostalo < MinCzas-time.Minute:
			return zlyFormularz("Blokada musi trwać co najmniej 5 minut.")
		case zostalo > MaksCzas:
			return zlyFormularz("Blokada na czas może trwać najwyżej 24 godziny.")
		}
		for _, w := range wybory {
			if !slices.ContainsFunc(s.Profile, func(p Profil) bool { return p.ID == w.Profil }) {
				return ErrNieznanyProfil
			}
			u := s.urzadzenie(w.Urzadzenie)
			if u == nil {
				return ErrNieznaneUrzadzenie
			}
			if u.Blokada != nil {
				return ErrJuzZablokowane
			}
			u.Profil = w.Profil
			u.Blokada = &Blokada{Profil: w.Profil, Od: teraz.UTC().Truncate(time.Second), BezOdwrotu: bezOdwrotu}
			if !do.IsZero() {
				u.Blokada.Do = do.UTC().Truncate(time.Second)
			}
		}
		return nil
	})
}

// Przedluz dodaje pół godziny do blokady na czas.
func (m *Magazyn) Przedluz(id string) error {
	return m.zmien(func(s *stan) error {
		u := s.urzadzenie(id)
		switch {
		case u == nil:
			return ErrNieznaneUrzadzenie
		case u.Blokada == nil || u.Blokada.Do.IsZero():
			return zlyFormularz("Ta blokada nie ma ustawionego końca.")
		}
		b := *u.Blokada
		b.Do = b.Do.Add(Przedluzka)
		if b.Do.Sub(m.teraz()) > MaksCzas {
			return zlyFormularz("Blokada na czas może trwać najwyżej 24 godziny.")
		}
		u.Blokada = &b
		return nil
	})
}

// zakoncz zapisuje sesję w statystykach i zdejmuje blokadę.
func (s *stan) zakoncz(u *Urzadzenie, do time.Time, jak string) {
	b := u.Blokada
	if b == nil {
		return
	}
	profil := ""
	for _, p := range s.Profile {
		if p.ID == b.Profil {
			profil = p.Nazwa
		}
	}
	if do.After(b.Od) {
		s.Sesje = append(slices.Clip(s.Sesje), Sesja{u.Nazwa, profil, b.Od, do.UTC().Truncate(time.Second), jak, b.BezOdwrotu})
		if n := len(s.Sesje) - maksSesji; n > 0 {
			s.Sesje = slices.Clone(s.Sesje[n:])
		}
	}
	u.Blokada = nil
	s.pominWWyjsciu(u.ID)
	if jak != KoniecCzas { // harmonogram nie może od razu zablokować z powrotem
		s.pominWPlanach(u.ID, do)
	}
}

// uplyw kończy blokady, którym minął czas, i zaczyna te z harmonogramu. Zwraca, czy coś zmienił.
func (s *stan) uplyw(teraz time.Time) (zmiana bool) {
	for i := range s.Urzadzenia {
		u := &s.Urzadzenia[i]
		if u.Blokada != nil && !u.Blokada.Do.IsZero() && !teraz.Before(u.Blokada.Do) {
			s.zakoncz(u, u.Blokada.Do, KoniecCzas)
			zmiana = true
		}
	}
	for i := range s.Plany {
		p := &s.Plany[i]
		koniec, klucz, trwa := p.okno(teraz)
		if !p.Wlaczony || !trwa {
			continue
		}
		for _, id := range p.Urzadzenia {
			u := s.urzadzenie(id)
			if u == nil || u.Blokada != nil || p.Ostatnio[id] == klucz {
				continue
			}
			u.Blokada = &Blokada{Profil: p.Profil, Od: teraz.UTC().Truncate(time.Second), Do: koniec.UTC()}
			s.odnotuj(i, id, klucz)
			zmiana = true
		}
	}
	return zmiana
}

// odnotuj pamięta, że plan zadziałał już danego dnia. Zmienia kopie, bo stary stan musi zostać bez zmian.
func (s *stan) odnotuj(plan int, urzadzenie, klucz string) {
	s.Plany = slices.Clone(s.Plany)
	o := maps.Clone(s.Plany[plan].Ostatnio)
	if o == nil {
		o = map[string]string{}
	}
	o[urzadzenie] = klucz
	s.Plany[plan].Ostatnio = o
}

func (s *stan) pominWPlanach(urzadzenie string, teraz time.Time) {
	for i := range s.Plany {
		if _, klucz, trwa := s.Plany[i].okno(teraz); trwa {
			s.odnotuj(i, urzadzenie, klucz)
		}
	}
}

// Tyknij stosuje zmiany wynikające z upływu czasu.
func (m *Magazyn) Tyknij() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	nowy := m.kopia()
	if !nowy.uplyw(m.teraz()) {
		return nil
	}
	return m.zatwierdz(nowy)
}

// Pilnuj co sekundę sprawdza końce blokad i harmonogram.
func (m *Magazyn) Pilnuj(ctx context.Context) {
	for {
		przerwa := time.Second
		if err := m.Tyknij(); err != nil {
			slog.Error("nie udało się zapisać stanu", "blad", err)
			przerwa = 30 * time.Second
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(przerwa):
		}
	}
}
