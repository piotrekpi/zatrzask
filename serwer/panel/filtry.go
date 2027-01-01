package panel

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/piotrekpi/zatrzask/serwer/blokada"
	"github.com/piotrekpi/zatrzask/serwer/filtry"
)

type urzadzenieFiltra struct {
	ID, Nazwa, Typ string
	Wlaczony       bool
	Zamkniety      bool // trwa blokada, więc nie można wyłączyć
}

type widokFiltra struct {
	filtry.Filtr
	Stan       string
	Problem    bool
	Urzadzenia []urzadzenieFiltra
}

type widokFiltrow struct {
	Filtry   []widokFiltra
	Wyjatki  string
	Trwa     bool
	Zapisano bool
	Problem  string
}

func (p *Panel) filtry(w http.ResponseWriter, r *http.Request) {
	wybor := map[string][]string{}
	for _, s := range p.Magazyn.Statusy() {
		wybor[s.ID] = s.Filtry
	}
	p.pokazFiltry(w, http.StatusOK, wybor, strings.Join(p.Magazyn.WyjatkiFiltrow(), "\n"), "", r.URL.Query().Has("zapisano"))
}

func (p *Panel) pokazFiltry(w http.ResponseWriter, status int, wybor map[string][]string, wyjatki, problem string, zapisano bool) {
	v := widokFiltrow{Wyjatki: wyjatki, Problem: problem, Zapisano: zapisano}
	urzadzenia := p.Magazyn.Statusy()
	for _, f := range filtry.Wszystkie {
		x := widokFiltra{Filtr: f}
		x.Stan, x.Problem = p.stanFiltra(f.ID)
		for _, s := range urzadzenia {
			zamkniety := s.Blokada != nil && slices.Contains(s.Filtry, f.ID)
			v.Trwa = v.Trwa || s.Blokada != nil
			x.Urzadzenia = append(x.Urzadzenia, urzadzenieFiltra{
				ID: s.ID, Nazwa: s.Nazwa, Typ: s.Typ, Zamkniety: zamkniety,
				Wlaczony: zamkniety || slices.Contains(wybor[s.ID], f.ID),
			})
		}
		v.Filtry = append(v.Filtry, x)
	}
	p.pokaz(w, status, "filtry", v)
}

func (p *Panel) stanFiltra(id string) (opis string, problem bool) {
	if p.Filtry == nil {
		return "Filtr nie działa", true
	}
	s := p.Filtry.Stan(id)
	if s.Domeny == 0 {
		return "Listy jeszcze się pobierają. Odśwież stronę za chwilę.", true
	}
	opis = liczba(s.Domeny) + " adresów, lista pobrana " + opisCzasu(time.Since(s.Pobrano))
	if len(s.Braki) > 0 {
		return opis + ". Brakuje: " + strings.Join(s.Braki, ", "), true
	}
	return opis, time.Since(s.Pobrano) > 72*time.Hour
}

func liczba(n int) string {
	if n < 1000 {
		return fmt.Sprint(n)
	}
	return fmt.Sprintf("%d tys.", (n+500)/1000)
}

func (p *Panel) zapiszFiltry(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		p.pokaz(w, http.StatusBadRequest, "blad", "Formularz jest za duży lub uszkodzony.")
		return
	}
	wybor := map[string][]string{}
	for _, f := range filtry.Wszystkie {
		for _, id := range r.PostForm["filtr-"+f.ID] {
			wybor[id] = append(wybor[id], f.ID)
		}
	}
	wyjatki := r.PostForm.Get("wyjatki")
	err := p.Magazyn.ZapiszFiltry(wybor, podziel(wyjatki))
	p.poZmianie(w, r, err, "/filtry?zapisano", func(tresc string) {
		p.pokazFiltry(w, http.StatusBadRequest, wybor, wyjatki, tresc, false)
	})
}

// nazwyFiltrow zwraca np. "Reklamy i śledzenie, Hazard".
func nazwyFiltrow(s blokada.Status) string {
	var n []string
	for _, f := range filtry.Wszystkie {
		if slices.Contains(s.Filtry, f.ID) {
			n = append(n, f.Nazwa)
		}
	}
	return strings.Join(n, ", ")
}
