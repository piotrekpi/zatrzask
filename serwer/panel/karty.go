package panel

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/piotrekpi/zatrzask/serwer/blokada"
)

// czasWyboru: tyle po przyłożeniu karty można wybrać, co odblokować.
const czasWyboru = 2 * time.Minute

type widokKart struct {
	Karty   []blokada.Karta
	Link    string
	Klucz   string // karta w trakcie dodawania
	Trwa    bool
	Prosta  string // link karty NTAG215 w trakcie dodawania
	Problem string
}

func (p *Panel) karty(w http.ResponseWriter, r *http.Request) { p.pokazKarty(w, http.StatusOK, "") }

func (p *Panel) pokazKarty(w http.ResponseWriter, status int, problem string) {
	v := widokKart{Karty: p.Magazyn.Karty(), Klucz: p.Magazyn.KluczNowejKarty(), Problem: problem, Trwa: len(p.zablokowane()) > 0}
	if p.Adres != "" {
		v.Link = p.Adres + "/karta"
		if s := p.Magazyn.SekretNowejProstej(); s != "" {
			v.Prosta = v.Link + "?k=" + s
		}
	}
	p.pokaz(w, status, "karty", v)
}

func (p *Panel) zmienKarty(f func(r *http.Request) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p.poZmianie(w, r, f(r), "/karty", func(tresc string) { p.pokazKarty(w, http.StatusBadRequest, tresc) })
	}
}

func (p *Panel) zablokowane() []blokada.Status {
	var z []blokada.Status
	for _, s := range p.Magazyn.Statusy() {
		if s.Blokada != nil {
			z = append(z, s)
		}
	}
	return z
}

// doOdblokowania pomija tryb bez odwrotu.
func (p *Panel) doOdblokowania() []blokada.Status {
	return slices.DeleteFunc(p.zablokowane(), func(s blokada.Status) bool { return s.Blokada.BezOdwrotu })
}

// bezOdwrotu opisuje blokady, których karta nie zdejmie, np. "iPhone do 18:30".
func (p *Panel) bezOdwrotu() string {
	var n []string
	for _, s := range p.zablokowane() {
		if s.Blokada.BezOdwrotu {
			n = append(n, s.Nazwa+" do "+kiedy(s.Blokada.Do, time.Now()))
		}
	}
	return wylicz(n)
}

type widokOdblokowania struct {
	BezOdwrotu  string
	Trwalo      string // podsumowanie po odblokowaniu
	Seria       string
	Kod         string
	Urzadzenia  []blokada.Status
	Nowa        bool // karta została właśnie dodana
	Odblokowane string
	Blad, Rada  string
}

// przylozono otwiera się z karty. Loguje sama karta: jej podpisu nie da się podrobić ani użyć drugi raz.
func (p *Panel) przylozono(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	if k := q.Get("k"); k != "" {
		p.przylozonoProsta(w, r, k)
		return
	}
	picc, podpis := q.Get("picc_data"), q.Get("cmac")
	if strings.Trim(picc+podpis, "0") == "" {
		p.pokaz(w, http.StatusBadRequest, "odblokuj", widokOdblokowania{
			Blad: "Karta nie wysyła podpisu", Rada: "W aplikacji NFC.cool włącz na karcie SUN w trybie szyfrowanym (Encrypted).",
		})
		return
	}
	_, nowa, err := p.Magazyn.Przylozono(picc, podpis)
	var formularz blokada.BladFormularza
	v, status := widokOdblokowania{}, http.StatusForbidden
	switch {
	case err == nil:
		status = http.StatusOK
		v = widokOdblokowania{Nowa: nowa, Urzadzenia: p.doOdblokowania(), BezOdwrotu: p.bezOdwrotu()}
		if len(v.Urzadzenia) > 0 {
			v.Kod = p.nowyWybor()
		}
	case errors.Is(err, blokada.ErrZuzytyLink):
		v.Blad, v.Rada = "Ten link był już użyty", "Przyłóż kartę jeszcze raz. Każde przyłożenie daje nowy link."
	case errors.Is(err, blokada.ErrKartaFabryczna):
		v.Blad, v.Rada = "Karta ma jeszcze klucz fabryczny", "W aplikacji NFC.cool ustaw Key 0 na klucz z panelu i przyłóż kartę ponownie."
	case errors.Is(err, blokada.ErrObcaKarta):
		v.Blad, v.Rada = "Nie znam tej karty", "Dodaj ją w panelu. Jeśli właśnie ją dodajesz, sprawdź, czy klucz na karcie jest taki sam jak w panelu."
	case errors.As(err, &formularz):
		v.Blad = formularz.Tresc
	default:
		status, v.Blad = http.StatusInternalServerError, "Nie udało się zapisać odczytu. Przyłóż kartę jeszcze raz."
	}
	p.pokaz(w, status, "odblokuj", v)
}

// przylozonoProsta od razu przekierowuje na adres z jednorazowym kodem,
// żeby stały link karty nie zostawał na ekranie ani w pasku adresu.
func (p *Panel) przylozonoProsta(w http.ResponseWriter, r *http.Request, sekret string) {
	nowa, err := p.Magazyn.PrzylozonoProsta(sekret)
	var formularz blokada.BladFormularza
	v := widokOdblokowania{}
	switch {
	case err == nil:
		cel := "/odblokuj?kod=" + p.nowyWybor()
		if nowa {
			cel += "&nowa=1"
		}
		http.Redirect(w, r, cel, http.StatusSeeOther)
		return
	case errors.Is(err, blokada.ErrObcaKarta):
		v.Blad, v.Rada = "Nie znam tej karty", "Dodaj ją w panelu i zapisz na niej nowy link."
	case errors.As(err, &formularz):
		v.Blad = formularz.Tresc
	default:
		v.Blad, v.Rada = "Nie udało się zapisać karty", "Przyłóż ją jeszcze raz."
	}
	p.pokaz(w, http.StatusForbidden, "odblokuj", v)
}

// wybor pokazuje, co można odblokować po przyłożeniu prostej karty.
func (p *Panel) wybor(w http.ResponseWriter, r *http.Request) {
	kod := r.URL.Query().Get("kod")
	p.mu.Lock()
	wazny := time.Now().Before(p.wybory[sha256.Sum256([]byte(kod))])
	p.mu.Unlock()
	if !wazny {
		p.pokaz(w, http.StatusForbidden, "odblokuj", widokOdblokowania{Blad: "Ten adres wygasł", Rada: "Przyłóż kartę jeszcze raz."})
		return
	}
	p.pokaz(w, http.StatusOK, "odblokuj", widokOdblokowania{Kod: kod, Urzadzenia: p.doOdblokowania(), BezOdwrotu: p.bezOdwrotu(), Nowa: r.URL.Query().Get("nowa") == "1"})
}

func (p *Panel) nowyWybor() string {
	b := make([]byte, 32)
	rand.Read(b)
	kod := base64.RawURLEncoding.EncodeToString(b)
	teraz := time.Now()
	p.mu.Lock()
	defer p.mu.Unlock()
	for k, koniec := range p.wybory {
		if teraz.After(koniec) {
			delete(p.wybory, k)
		}
	}
	p.wybory[sha256.Sum256([]byte(kod))] = teraz.Add(czasWyboru)
	return kod
}

func (p *Panel) odblokuj(w http.ResponseWriter, r *http.Request) {
	r.ParseForm()
	skrot := sha256.Sum256([]byte(r.PostForm.Get("kod")))
	id := r.PostForm["urzadzenie"]
	p.mu.Lock()
	wazny := time.Now().Before(p.wybory[skrot])
	if wazny && len(id) > 0 {
		delete(p.wybory, skrot)
	}
	p.mu.Unlock()
	switch {
	case !wazny:
		p.pokaz(w, http.StatusForbidden, "odblokuj", widokOdblokowania{Blad: "Minęły 2 minuty", Rada: "Przyłóż kartę jeszcze raz."})
		return
	case len(id) == 0:
		p.pokaz(w, http.StatusBadRequest, "odblokuj", widokOdblokowania{Kod: r.PostForm.Get("kod"), Urzadzenia: p.doOdblokowania(), BezOdwrotu: p.bezOdwrotu()})
		return
	}
	var nazwy []string
	var najdluzej time.Duration
	for _, s := range p.zablokowane() {
		for _, x := range id {
			if x == s.ID {
				nazwy = append(nazwy, s.Nazwa)
				najdluzej = max(najdluzej, time.Since(s.Blokada.Od))
			}
		}
	}
	err := p.Magazyn.Wylacz(id...)
	if errors.Is(err, blokada.ErrBezOdwrotu) {
		p.pokaz(w, http.StatusForbidden, "odblokuj", widokOdblokowania{Blad: "Trwa tryb bez odwrotu", Rada: "Skończy się sam: " + p.bezOdwrotu() + "."})
		return
	}
	if err != nil {
		p.pokaz(w, http.StatusInternalServerError, "odblokuj", widokOdblokowania{Blad: "Nie udało się odblokować", Rada: "Przyłóż kartę jeszcze raz."})
		return
	}
	p.pokaz(w, http.StatusOK, "odblokuj", widokOdblokowania{
		Odblokowane: wylicz(nazwy), Trwalo: dlugosc(najdluzej), Seria: dni(p.Magazyn.Statystyki().Seria), BezOdwrotu: p.bezOdwrotu(),
	})
}
