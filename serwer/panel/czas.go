package panel

import (
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/piotrekpi/zatrzask/serwer/blokada"
)

// czasZFormularza zwraca koniec blokady albo zero, gdy ma trwać do odblokowania kartą.
func czasZFormularza(czas, godzina string, teraz time.Time) (time.Time, error) {
	switch czas {
	case "":
		return time.Time{}, nil
	case "do":
		g, m, ok := blokada.Godzina(godzina)
		if !ok {
			return time.Time{}, errors.New("Podaj godzinę, do której ma trwać blokada.")
		}
		r, mies, d := teraz.In(blokada.Strefa).Date()
		do := time.Date(r, mies, d, g, m, 0, 0, blokada.Strefa)
		if !do.After(teraz) {
			do = time.Date(r, mies, d+1, g, m, 0, 0, blokada.Strefa)
		}
		return do, nil
	}
	m, err := strconv.Atoi(czas)
	if err != nil || m < 5 || m > 24*60 {
		return time.Time{}, errors.New("Wybierz czas z listy.")
	}
	return teraz.Add(time.Duration(m) * time.Minute), nil
}

// dlugosc opisuje czas krótko: "2 h 5 min".
func dlugosc(d time.Duration) string {
	m := int(d.Minutes())
	switch {
	case m < 60:
		return fmt.Sprintf("%d min", m)
	case m%60 == 0:
		return fmt.Sprintf("%d h", m/60)
	default:
		return fmt.Sprintf("%d h %d min", m/60, m%60)
	}
}

func dni(n int) string {
	if n == 1 {
		return "1 dzień"
	}
	return fmt.Sprintf("%d dni", n)
}

// kiedy podaje godzinę, a dla innego dnia także dzień.
func kiedy(t, teraz time.Time) string {
	t, teraz = t.In(blokada.Strefa), teraz.In(blokada.Strefa)
	if t.Format(time.DateOnly) == teraz.Format(time.DateOnly) {
		return t.Format("15:04")
	}
	if t.Format(time.DateOnly) == teraz.AddDate(0, 0, 1).Format(time.DateOnly) {
		return "jutra, " + t.Format("15:04")
	}
	return t.Format("2.01, 15:04")
}

func (p *Panel) przedluz(w http.ResponseWriter, r *http.Request) {
	err := p.Magazyn.Przedluz(r.PathValue("id"))
	p.poZmianie(w, r, err, "/", func(tresc string) { p.pokazGlowna(w, http.StatusBadRequest, tresc) })
}

// --- statystyki ---

var skrotyDni = []string{"Pn", "Wt", "Śr", "Cz", "Pt", "So", "Nd"}
var nazwyDni = []string{"Poniedziałek", "Wtorek", "Środa", "Czwartek", "Piątek", "Sobota", "Niedziela"}

const wysokoscWykresu = 120

type slupek struct {
	Krotko, Skrot, Nazwa, Czas string
	X, Y, Srodek, YOpisu       int
	Ksztalt                    string
	Dzis, Pusty                bool
}

type kratka struct {
	X, Y, Poziom int
	Opis         string
}

type udzial struct {
	Nazwa, Czas string
	Szerokosc   int // 0-100
}

type wierszSesji struct {
	blokada.Sesja
	Trwala, Kiedy, JakKoniec string
}

type widokStatystyk struct {
	blokada.Statystyki
	Dzis, Tydzien, Poprzedni, Lacznie, Najdluzsza, Rekord, KiedyRekord string
	Seria, NajdluzszaSeria                                             string
	Procent, Brakuje                                                   string
	Kreska                                                             int // wypełnienie pierścienia, 0-100
	CelOsiagniety                                                      bool
	Slupki                                                             []slupek
	Kratki                                                             []kratka
	WgUrzadzen, WgProfili                                              []udzial
	Ostatnie                                                           []wierszSesji
	Zdobyte                                                            int
	Cele                                                               []int
	Pusto                                                              bool
	Problem                                                            string
}

func (p *Panel) statystyki(w http.ResponseWriter, r *http.Request) {
	p.pokazStatystyki(w, http.StatusOK, "")
}

func (p *Panel) pokazStatystyki(w http.ResponseWriter, status int, problem string) {
	s := p.Magazyn.Statystyki()
	v := widokStatystyk{
		Statystyki: s, Dzis: dlugosc(s.Dzis), Tydzien: dlugosc(s.Tydzien), Poprzedni: dlugosc(s.Poprzedni),
		Lacznie: dlugosc(s.Lacznie), Najdluzsza: dlugosc(s.Najdluzsza), Rekord: dlugosc(s.Rekord.Czas),
		Seria: dni(s.Seria), NajdluzszaSeria: dni(s.NajdluzszaSeria), Cele: blokada.Cele, Problem: problem, Pusto: s.Lacznie < time.Minute,
	}
	if s.Rekord.Czas > 0 {
		v.KiedyRekord = s.Rekord.Data.Format("2.01.2006")
	}
	v.Kreska, v.CelOsiagniety, v.Brakuje = postepCelu(s)
	v.Procent = fmt.Sprintf("%d%%", procentCelu(s))

	dzis := time.Now().In(blokada.Strefa).Format(time.DateOnly)
	najwiecej := time.Hour // krótkie dni nie mają wyglądać na rekordowe
	for _, d := range s.Dni {
		najwiecej = max(najwiecej, d.Czas)
	}
	for i, d := range s.Dni {
		h := int(d.Czas * wysokoscWykresu / najwiecej)
		if d.Czas >= time.Minute {
			h = max(h, 3)
		}
		x := i*48 + 12
		y := 24 + wysokoscWykresu - h
		k := slupek{Krotko: fmt.Sprintf("%d:%02d", int(d.Czas.Hours()), int(d.Czas.Minutes())%60), Skrot: skrotyDni[i], Nazwa: nazwyDni[i], Czas: dlugosc(d.Czas), X: i * 48, Y: y, Srodek: x + 12, YOpisu: y - 7,
			Dzis: d.Data.Format(time.DateOnly) == dzis, Pusty: d.Czas < time.Minute}
		z := min(4, h)
		k.Ksztalt = fmt.Sprintf("M%d %dv%dq0-%d %d-%dh%dq%d 0 %d %dv%dz", x, 24+wysokoscWykresu, -(h - z), z, z, z, 24-2*z, z, z, z, h-z)
		v.Slupki = append(v.Slupki, k)
	}
	for t, tydzien := range s.Mapa {
		for i, d := range tydzien {
			poziom := 0
			for _, prog := range []time.Duration{time.Minute, time.Hour, 3 * time.Hour, 6 * time.Hour} {
				if d.Czas >= prog {
					poziom++
				}
			}
			v.Kratki = append(v.Kratki, kratka{t * 28, i * 28, poziom, d.Data.Format("2.01") + ": " + dlugosc(d.Czas)})
		}
	}
	v.WgUrzadzen, v.WgProfili = udzialy(s.Urzadzenia), udzialy(s.Profile)
	for _, x := range s.Ostatnie {
		jak := map[string]string{blokada.KoniecCzas: "o czasie", blokada.KoniecKarta: "karta", blokada.KoniecAwaryjny: "wyjście awaryjne"}[x.Koniec]
		v.Ostatnie = append(v.Ostatnie, wierszSesji{x, dlugosc(x.Do.Sub(x.Od)), x.Od.In(blokada.Strefa).Format("2.01, 15:04"), jak})
	}
	for _, o := range s.Odznaki {
		if o.Zdobyta {
			v.Zdobyte++
		}
	}
	p.pokaz(w, status, "statystyki", v)
}

func procentCelu(s blokada.Statystyki) int {
	return int(s.Tydzien * 100 / (time.Duration(s.Cel) * time.Hour))
}

func postepCelu(s blokada.Statystyki) (procent int, osiagniety bool, brakuje string) {
	cel := time.Duration(s.Cel) * time.Hour
	if s.Tydzien >= cel {
		return 100, true, ""
	}
	return procentCelu(s), false, dlugosc(cel - s.Tydzien + time.Minute - 1)
}

func udzialy(s []blokada.Suma) (u []udzial) {
	for i, x := range s {
		if i == 5 || x.Czas < time.Minute {
			break
		}
		u = append(u, udzial{x.Nazwa, dlugosc(x.Czas), max(2, int(x.Czas*100/s[0].Czas))})
	}
	return u
}

func (p *Panel) ustawCel(w http.ResponseWriter, r *http.Request) {
	n, _ := strconv.Atoi(r.PostFormValue("cel"))
	p.poZmianie(w, r, p.Magazyn.UstawCel(n), "/statystyki", func(tresc string) { p.pokazStatystyki(w, http.StatusBadRequest, tresc) })
}

// --- harmonogram ---

type wierszPlanu struct {
	blokada.Plan
	Opis string
}

type dzienPlanu struct {
	Nr           int
	Skrot, Nazwa string
}

type widokPlanu struct {
	Plan       blokada.Plan
	Dni        []dzienPlanu
	Urzadzenia []blokada.Status
	Profile    []wierszProfilu
	Problem    string
}

type widokPlanow struct {
	Plany   []wierszPlanu
	Trwa    bool
	Problem string
}

func (p *Panel) plany(w http.ResponseWriter, r *http.Request) { p.pokazPlany(w, http.StatusOK, "") }

func (p *Panel) pokazPlany(w http.ResponseWriter, status int, problem string) {
	v := widokPlanow{Trwa: len(p.zablokowane()) > 0, Problem: problem}
	for _, x := range p.Magazyn.Plany() {
		v.Plany = append(v.Plany, wierszPlanu{x, opisDni(x.Dni) + ", " + x.Od + "–" + x.Do})
	}
	p.pokaz(w, status, "plany", v)
}

func opisDni(d []int) string {
	switch {
	case len(d) == 7:
		return "Codziennie"
	case slices.Equal(d, []int{1, 2, 3, 4, 5}):
		return "Pn–Pt"
	case slices.Equal(d, []int{6, 7}):
		return "Weekend"
	}
	var s []string
	for _, x := range d {
		s = append(s, skrotyDni[x-1])
	}
	return strings.Join(s, ", ")
}

func (p *Panel) plan(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		x := blokada.Plan{Dni: []int{1, 2, 3, 4, 5}, Od: "08:00", Do: "14:00", Wlaczony: true}
		for _, s := range p.Magazyn.Statusy() {
			x.Urzadzenia = append(x.Urzadzenia, s.ID)
		}
		p.pokazPlan(w, http.StatusOK, x, "")
		return
	}
	for _, x := range p.Magazyn.Plany() {
		if x.ID == id {
			p.pokazPlan(w, http.StatusOK, x, "")
			return
		}
	}
	p.pokaz(w, http.StatusNotFound, "blad", "Nie ma takiego planu.")
}

func (p *Panel) pokazPlan(w http.ResponseWriter, status int, x blokada.Plan, problem string) {
	v := widokPlanu{Plan: x, Urzadzenia: p.Magazyn.Statusy(), Profile: p.wierszeProfili(), Problem: problem}
	for i := range skrotyDni {
		v.Dni = append(v.Dni, dzienPlanu{i + 1, skrotyDni[i], nazwyDni[i]})
	}
	p.pokaz(w, status, "plan", v)
}

func (p *Panel) zapiszPlan(w http.ResponseWriter, r *http.Request) {
	r.ParseForm()
	f := r.PostForm
	x := blokada.Plan{ID: f.Get("id"), Nazwa: f.Get("nazwa"), Od: f.Get("od"), Do: f.Get("do"),
		Urzadzenia: f["urzadzenie"], Profil: f.Get("profil"), Wlaczony: f.Get("wlaczony") == "1"}
	for _, d := range f["dzien"] {
		n, _ := strconv.Atoi(d)
		x.Dni = append(x.Dni, n)
	}
	p.poZmianie(w, r, p.Magazyn.ZapiszPlan(x), "/harmonogram", func(tresc string) { p.pokazPlan(w, http.StatusBadRequest, x, tresc) })
}

func (p *Panel) usunPlan(w http.ResponseWriter, r *http.Request) {
	p.poZmianie(w, r, p.Magazyn.UsunPlan(r.PathValue("id")), "/harmonogram", func(tresc string) { p.pokazPlany(w, http.StatusBadRequest, tresc) })
}
