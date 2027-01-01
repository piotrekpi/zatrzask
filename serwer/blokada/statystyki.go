package blokada

import (
	"slices"
	"time"
)

const (
	// Krótszy dzień nie liczy się do serii.
	minDzienSerii = 15 * time.Minute
	domyslnyCel   = 10 // godzin w tygodniu
	tygodniMapy   = 12
)

var Cele = []int{3, 5, 10, 15, 20, 30, 40, 60}

type Dzien struct {
	Data time.Time // północ w Polsce
	Czas time.Duration
}

type Suma struct {
	Nazwa string
	Czas  time.Duration
}

type Odznaka struct {
	Znak, Nazwa, Opis string
	Zdobyta           bool
}

// Statystyki liczą czas, w którym zablokowane było choć jedno urządzenie, więc dwa naraz
// nie dają podwójnego wyniku. Wyjątkiem są Urzadzenia i Profile.
type Statystyki struct {
	Dzis, Tydzien, Poprzedni, Lacznie time.Duration
	Najdluzsza                        time.Duration // bez trwającej
	Rekord                            Dzien
	Seria, NajdluzszaSeria            int // dni z rzędu
	Sesji                             int
	Cel                               int       // godzin w tygodniu
	Dni                               []Dzien   // bieżący tydzień od poniedziałku
	Mapa                              [][]Dzien // tygodnie od najstarszego
	Urzadzenia, Profile               []Suma    // ostatnie 30 dni, od najdłuższego
	Ostatnie                          []Sesja   // od najnowszej
	Odznaki                           []Odznaka
}

func (m *Magazyn) UstawCel(godzin int) error {
	return m.zmien(func(s *stan) error {
		if !slices.Contains(Cele, godzin) {
			return zlyFormularz("Wybierz cel z listy.")
		}
		s.Cel = godzin
		return nil
	})
}

type odcinek struct{ od, do time.Time }

func polnoc(t time.Time) time.Time {
	r, m, d := t.In(Strefa).Date()
	return time.Date(r, m, d, 0, 0, 0, 0, Strefa)
}

func (m *Magazyn) Statystyki() Statystyki {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.stan.statystyki(m.teraz())
}

func (s *stan) statystyki(teraz time.Time) Statystyki {
	w := Statystyki{Cel: s.Cel}
	if w.Cel == 0 {
		w.Cel = domyslnyCel
	}
	var zakonczone, wszystkie []odcinek
	sesje := slices.Clone(s.Sesje)
	for _, x := range sesje {
		zakonczone = append(zakonczone, odcinek{x.Od, x.Do})
	}
	wszystkie = slices.Clone(zakonczone)
	for _, u := range s.Urzadzenia {
		if u.Blokada == nil || !teraz.After(u.Blokada.Od) {
			continue
		}
		wszystkie = append(wszystkie, odcinek{u.Blokada.Od, teraz})
		x := Sesja{Urzadzenie: u.Nazwa, Od: u.Blokada.Od, Do: teraz}
		for _, p := range s.Profile {
			if p.ID == u.Blokada.Profil {
				x.Profil = p.Nazwa
			}
		}
		sesje = append(sesje, x)
	}
	for _, o := range polacz(zakonczone) {
		w.Najdluzsza = max(w.Najdluzsza, o.do.Sub(o.od))
		w.Sesji++
	}

	dni := map[string]time.Duration{}
	for _, o := range polacz(wszystkie) {
		w.Lacznie += o.do.Sub(o.od)
		for od := o.od; od.Before(o.do); {
			p := polnoc(od)
			do := p.AddDate(0, 0, 1)
			if o.do.Before(do) {
				do = o.do
			}
			dni[p.Format(time.DateOnly)] += do.Sub(od)
			od = do
		}
	}
	dzien := func(t time.Time) Dzien { return Dzien{t, dni[t.Format(time.DateOnly)]} }
	dzis := polnoc(teraz)
	w.Dzis = dzien(dzis).Czas
	poniedzialek := dzis.AddDate(0, 0, 1-dzienTygodnia(dzis))
	for i := range 7 {
		d := dzien(poniedzialek.AddDate(0, 0, i))
		w.Dni = append(w.Dni, d)
		w.Tydzien += d.Czas
		w.Poprzedni += dzien(poniedzialek.AddDate(0, 0, i-7)).Czas
	}
	for t := tygodniMapy - 1; t >= 0; t-- {
		var tydzien []Dzien
		for i := range 7 {
			if d := poniedzialek.AddDate(0, 0, i-7*t); !d.After(dzis) {
				tydzien = append(tydzien, dzien(d))
			}
		}
		w.Mapa = append(w.Mapa, tydzien)
	}
	w.seriaIRekord(dni, dzis)
	w.sumy(sesje, teraz)
	slices.Reverse(sesje)
	for _, x := range sesje {
		if x.Koniec != "" && len(w.Ostatnie) < 8 {
			w.Ostatnie = append(w.Ostatnie, x)
		}
	}
	w.odznaki(s.Sesje)
	return w
}

// polacz skleja nachodzące na siebie odcinki.
func polacz(o []odcinek) []odcinek {
	o = slices.Clone(o)
	slices.SortFunc(o, func(a, b odcinek) int { return a.od.Compare(b.od) })
	var w []odcinek
	for _, x := range o {
		if n := len(w); n > 0 && !x.od.After(w[n-1].do) {
			if x.do.After(w[n-1].do) {
				w[n-1].do = x.do
			}
			continue
		}
		w = append(w, x)
	}
	return w
}

func (w *Statystyki) seriaIRekord(dni map[string]time.Duration, dzis time.Time) {
	klucze := make([]string, 0, len(dni))
	for k := range dni {
		klucze = append(klucze, k)
	}
	slices.Sort(klucze)
	seria, poprzedni := 0, time.Time{}
	for _, k := range klucze {
		d, _ := time.ParseInLocation(time.DateOnly, k, Strefa)
		if dni[k] > w.Rekord.Czas {
			w.Rekord = Dzien{d, dni[k]}
		}
		if dni[k] < minDzienSerii {
			continue
		}
		if !poprzedni.IsZero() && poprzedni.AddDate(0, 0, 1).Equal(d) {
			seria++
		} else {
			seria = 1
		}
		poprzedni = d
		w.NajdluzszaSeria = max(w.NajdluzszaSeria, seria)
	}
	// Seria trwa, dopóki dzisiejszy dzień się nie skończy.
	if poprzedni.Equal(dzis) || poprzedni.Equal(dzis.AddDate(0, 0, -1)) {
		w.Seria = seria
	}
}

func (w *Statystyki) sumy(sesje []Sesja, teraz time.Time) {
	granica := teraz.AddDate(0, 0, -30)
	dodaj := func(l *[]Suma, nazwa string, ile time.Duration) {
		i := slices.IndexFunc(*l, func(x Suma) bool { return x.Nazwa == nazwa })
		if i < 0 {
			*l, i = append(*l, Suma{Nazwa: nazwa}), len(*l)
		}
		(*l)[i].Czas += ile
	}
	for _, x := range sesje {
		od := x.Od
		if od.Before(granica) {
			od = granica
		}
		if ile := x.Do.Sub(od); ile > 0 {
			dodaj(&w.Urzadzenia, x.Urzadzenie, ile)
			dodaj(&w.Profile, x.Profil, ile)
		}
	}
	malejaco := func(a, b Suma) int { return int(b.Czas - a.Czas) }
	slices.SortStableFunc(w.Urzadzenia, malejaco)
	slices.SortStableFunc(w.Profile, malejaco)
}

func (w *Statystyki) odznaki(sesje []Sesja) {
	doKonca, bezOdwrotu, rano := 0, false, false
	for _, x := range sesje {
		if x.Koniec == KoniecCzas && x.Do.Sub(x.Od) >= MinCzas {
			doKonca++
			bezOdwrotu = bezOdwrotu || x.BezOdwrotu
		}
		g := x.Od.In(Strefa).Hour()
		rano = rano || g >= 4 && g < 7 && x.Do.Sub(x.Od) >= 30*time.Minute
	}
	w.Odznaki = []Odznaka{
		{"1", "Pierwszy krok", "Zakończ pierwszą blokadę", w.Sesji > 0},
		{"1 h", "Godzina spokoju", "Godzina bez przerwy", w.Najdluzsza >= time.Hour},
		{"4 h", "Głęboka praca", "4 godziny bez przerwy", w.Najdluzsza >= 4*time.Hour},
		{"7:00", "Ranny ptaszek", "Pół godziny, start przed 7:00", rano},
		{"5×", "Do końca", "5 blokad na czas bez skracania", doKonca >= 5},
		{"!", "Bez odwrotu", "Ukończ tryb bez odwrotu", bezOdwrotu},
		{"7", "Tydzień z rzędu", "Seria 7 dni", w.NajdluzszaSeria >= 7},
		{"30", "Miesiąc z rzędu", "Seria 30 dni", w.NajdluzszaSeria >= 30},
		{"100", "Setka", "100 godzin łącznie", w.Lacznie >= 100*time.Hour},
	}
}
