package panel

import (
	"net/http"
	"time"

	"github.com/piotrekpi/zatrzask/serwer/blokada"
)

type widokWyjscia struct {
	blokada.StanWyjscia
	Zablokowane  string
	Nazwy        string // co odblokuje trwające wyjście
	MoznaUzyc    bool
	Sekundy      int // do następnej zmiany na stronie
	GodzinaStart string
	GodzinaKonca string
	BezOdwrotu   string
	Problem      string
}

func (p *Panel) wyjscie(w http.ResponseWriter, r *http.Request) { p.pokazWyjscie(w, http.StatusOK, "") }

func (p *Panel) pokazWyjscie(w http.ResponseWriter, status int, problem string) {
	v := widokWyjscia{StanWyjscia: p.Magazyn.Wyjscie(), BezOdwrotu: p.bezOdwrotu(), Problem: problem}
	var wszystkie, wybrane []string
	for _, s := range p.doOdblokowania() {
		wszystkie = append(wszystkie, s.Nazwa)
		for _, id := range v.Urzadzenia {
			if id == s.ID {
				wybrane = append(wybrane, s.Nazwa)
			}
		}
	}
	v.Zablokowane, v.Nazwy = wylicz(wszystkie), wylicz(wybrane)
	if v.Trwa {
		v.MoznaUzyc = !time.Now().Before(v.Gotowe)
		zmiana := v.Gotowe
		if v.MoznaUzyc {
			zmiana = v.Koniec
		}
		v.Sekundy = max(1, int(time.Until(zmiana).Seconds())+1)
		v.GodzinaStart = v.Gotowe.In(blokada.Strefa).Format("15:04")
		v.GodzinaKonca = v.Koniec.In(blokada.Strefa).Format("15:04")
	}
	p.pokaz(w, status, "wyjscie", v)
}

func (p *Panel) zmienWyjscie(f func() error, dokad string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p.poZmianie(w, r, f(), dokad, func(tresc string) { p.pokazWyjscie(w, http.StatusBadRequest, tresc) })
	}
}
