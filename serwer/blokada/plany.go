package blokada

import (
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

const maksPlanow = 10

// Plan włącza blokadę sam, w wybrane dni i godziny (czas polski).
type Plan struct {
	ID         string            `json:"id"`
	Nazwa      string            `json:"nazwa"`
	Dni        []int             `json:"dni"` // 1 = poniedziałek ... 7 = niedziela; dzień rozpoczęcia
	Od         string            `json:"od"`  // "08:00"
	Do         string            `json:"do"`  // wcześniejsza niż Od: kończy się następnego dnia
	Urzadzenia []string          `json:"urzadzenia"`
	Profil     string            `json:"profil"`
	Wlaczony   bool              `json:"wlaczony"`
	Ostatnio   map[string]string `json:"ostatnio,omitempty"` // urządzenie -> dzień, w którym plan już zadziałał
}

// Godzina czyta "HH:MM".
func Godzina(tekst string) (godz, min int, ok bool) {
	t, err := time.Parse("15:04", tekst)
	return t.Hour(), t.Minute(), err == nil
}

func dzienTygodnia(t time.Time) int { return (int(t.Weekday())+6)%7 + 1 }

// okno mówi, czy plan właśnie trwa, kiedy się skończy i którego dnia się zaczął.
func (p Plan) okno(teraz time.Time) (koniec time.Time, klucz string, trwa bool) {
	og, om, ok1 := Godzina(p.Od)
	dg, dm, ok2 := Godzina(p.Do)
	if !ok1 || !ok2 {
		return
	}
	r, mies, d := teraz.In(Strefa).Date()
	for _, przesuniecie := range []int{0, -1} {
		start := time.Date(r, mies, d+przesuniecie, og, om, 0, 0, Strefa)
		koniec = time.Date(r, mies, d+przesuniecie, dg, dm, 0, 0, Strefa)
		if p.Do <= p.Od {
			koniec = time.Date(r, mies, d+przesuniecie+1, dg, dm, 0, 0, Strefa)
		}
		if slices.Contains(p.Dni, dzienTygodnia(start)) && !teraz.Before(start) && teraz.Before(koniec) {
			return koniec, start.Format(time.DateOnly), true
		}
	}
	return time.Time{}, "", false
}

func (m *Magazyn) Plany() []Plan {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return slices.Clone(m.stan.Plany)
}

// ZapiszPlan dodaje plan albo zmienia istniejący. Jeśli jego godziny właśnie trwają,
// zadziała dopiero następnym razem, żeby zapisanie nie zablokowało nikogo z zaskoczenia.
func (m *Magazyn) ZapiszPlan(p Plan) error {
	return m.zmien(func(s *stan) error {
		p.Nazwa = strings.Join(strings.Fields(p.Nazwa), " ")
		_, _, ok1 := Godzina(p.Od)
		_, _, ok2 := Godzina(p.Do)
		p.Urzadzenia = slices.DeleteFunc(slices.Clone(p.Urzadzenia), func(id string) bool { return s.urzadzenie(id) == nil })
		p.Dni = slices.DeleteFunc(slices.Clone(p.Dni), func(d int) bool { return d < 1 || d > 7 })
		slices.Sort(p.Dni)
		p.Dni = slices.Compact(p.Dni)
		i := slices.IndexFunc(s.Plany, func(x Plan) bool { return x.ID == p.ID })
		switch {
		case p.Nazwa == "" || utf8.RuneCountInString(p.Nazwa) > 40:
			return zlyFormularz("Nazwa planu musi mieć od 1 do 40 znaków.")
		case len(p.Dni) == 0:
			return zlyFormularz("Wybierz co najmniej jeden dzień.")
		case !ok1 || !ok2 || p.Od == p.Do:
			return zlyFormularz("Podaj dwie różne godziny, np. 08:00 i 14:00.")
		case len(p.Urzadzenia) == 0:
			return zlyFormularz("Wybierz co najmniej jedno urządzenie.")
		case !slices.ContainsFunc(s.Profile, func(x Profil) bool { return x.ID == p.Profil }):
			return ErrNieznanyProfil
		case p.ID != "" && i < 0:
			return zlyFormularz("Nie ma takiego planu.")
		case p.ID != "" && s.trwaBlokada():
			return zlyFormularz("Trwa blokada, więc możesz tylko dodać nowy plan.")
		case p.ID == "" && len(s.Plany) >= maksPlanow:
			return zlyFormularz("Możesz mieć najwyżej %d planów.", maksPlanow)
		}
		p.Ostatnio = nil
		if _, klucz, trwa := p.okno(m.teraz()); trwa {
			p.Ostatnio = map[string]string{}
			for _, u := range p.Urzadzenia {
				p.Ostatnio[u] = klucz
			}
		}
		s.Plany = slices.Clone(s.Plany)
		if p.ID == "" {
			p.ID = nowyToken()[:10]
			s.Plany = append(s.Plany, p)
		} else {
			s.Plany[i] = p
		}
		return nil
	})
}

func (m *Magazyn) UsunPlan(id string) error {
	return m.zmien(func(s *stan) error {
		if s.trwaBlokada() {
			return zlyFormularz("Trwa blokada, więc nie można usunąć planu.")
		}
		s.Plany = slices.DeleteFunc(slices.Clone(s.Plany), func(p Plan) bool { return p.ID == id })
		return nil
	})
}
