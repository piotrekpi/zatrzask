// Package panel to strony WWW: logowanie, blokada, urządzenia i profile.
package panel

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"embed"
	"encoding/base64"
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"
	"golang.org/x/time/rate"

	"github.com/piotrekpi/zatrzask/serwer/blokada"
	"github.com/piotrekpi/zatrzask/serwer/filtry"
)

//go:embed szablony/*.html
var plikiSzablonow embed.FS

//go:embed statyczne
var plikiStatyczne embed.FS

const (
	ciasteczko  = "zatrzask_sesja"
	czasSesji   = 30 * 24 * time.Hour
	maksFormula = 256 << 10
)

type Panel struct {
	Magazyn *blokada.Magazyn
	Uslugi  *blokada.Uslugi
	Filtry  *filtry.Silnik
	Skrot   []byte // skrót bcrypt hasła
	Adres   string // publiczny adres https://...; pusty przy pracy lokalnej
	Lokalny string // tryb lokalny: "", "mac" albo "mac+siec"
	Windows string // plik instalatora dla Windows

	szablony map[string]*template.Template
	mu       sync.Mutex
	sesje    map[[32]byte]time.Time // skrót ciasteczka -> koniec ważności
	proby    map[string]*rate.Limiter
	wszyscy  *rate.Limiter // próby logowania ze wszystkich adresów razem
	kody     map[string]kodInstalacji
	wybory   map[[32]byte]time.Time // skrót kodu po przyłożeniu karty -> koniec ważności
}

// SkrotHasla sprawdza hasło i zwraca jego skrót do zapisania.
func SkrotHasla(haslo string) ([]byte, error) {
	if len([]rune(haslo)) < 10 {
		return nil, errors.New("hasło musi mieć co najmniej 10 znaków")
	}
	if len(haslo) > 72 {
		return nil, errors.New("hasło jest za długie (najwyżej 72 bajty)")
	}
	return bcrypt.GenerateFromPassword([]byte(haslo), 12)
}

func (p *Panel) Handler() (http.Handler, error) {
	if _, err := bcrypt.Cost(p.Skrot); err != nil {
		return nil, errors.New("skrót hasła do panelu jest niepoprawny")
	}
	p.sesje, p.proby, p.kody = map[[32]byte]time.Time{}, map[string]*rate.Limiter{}, map[string]kodInstalacji{}
	p.wybory = map[[32]byte]time.Time{}
	p.wszyscy = rate.NewLimiter(rate.Every(3*time.Second), 30)
	p.szablony = map[string]*template.Template{}
	for _, n := range []string{"logowanie", "glowna", "profile", "profil", "urzadzenia", "noweurzadzenie", "urzadzenie", "instalacja", "filtry", "karty", "odblokuj", "wyjscie", "statystyki", "plany", "plan", "blad"} {
		t, err := template.New("").Funcs(template.FuncMap{"zawiera": slices.Contains[[]string], "ma": slices.Contains[[]int]}).
			ParseFS(plikiSzablonow, "szablony/uklad.html", "szablony/"+n+".html")
		if err != nil {
			return nil, err
		}
		p.szablony[n] = t
	}
	statyczne, err := fs.Sub(plikiStatyczne, "statyczne")
	if err != nil {
		return nil, err
	}
	mux := http.NewServeMux()
	mux.Handle("GET /statyczne/", http.StripPrefix("/statyczne/", http.FileServerFS(statyczne)))
	mux.HandleFunc("GET /logowanie", p.stronaLogowania)
	mux.HandleFunc("POST /logowanie", p.zaloguj)
	mux.HandleFunc("POST /wyloguj", p.chronione(p.wyloguj))
	mux.HandleFunc("GET /{$}", p.chronione(p.glowna))
	mux.HandleFunc("POST /blokada", p.chronione(p.wlacz))
	mux.HandleFunc("GET /profile", p.chronione(p.profile))
	mux.HandleFunc("GET /profile/nowy", p.chronione(p.nowyProfil))
	mux.HandleFunc("GET /profile/{id}", p.chronione(p.profil))
	mux.HandleFunc("POST /profile/zapisz", p.chronione(p.zapiszProfil))
	mux.HandleFunc("POST /profile/{id}/usun", p.chronione(p.usunProfil))
	mux.HandleFunc("GET /filtry", p.chronione(p.filtry))
	mux.HandleFunc("POST /filtry", p.chronione(p.zapiszFiltry))
	mux.HandleFunc("GET /urzadzenia", p.chronione(p.urzadzenia))
	mux.HandleFunc("GET /urzadzenia/nowe", p.chronione(p.noweUrzadzenie))
	mux.HandleFunc("POST /urzadzenia/nowe", p.chronione(p.dodajUrzadzenie))
	mux.HandleFunc("GET /urzadzenia/{id}", p.chronione(p.urzadzenie))
	mux.HandleFunc("POST /urzadzenia/{id}", p.chronione(p.zmienUrzadzenie))
	mux.HandleFunc("POST /urzadzenia/{id}/usun", p.chronione(p.usunUrzadzenie))
	mux.HandleFunc("POST /przedluz/{id}", p.chronione(p.przedluz))
	mux.HandleFunc("GET /statystyki", p.chronione(p.statystyki))
	mux.HandleFunc("POST /statystyki/cel", p.chronione(p.ustawCel))
	mux.HandleFunc("GET /harmonogram", p.chronione(p.plany))
	mux.HandleFunc("GET /harmonogram/nowy", p.chronione(p.plan))
	mux.HandleFunc("GET /harmonogram/{id}", p.chronione(p.plan))
	mux.HandleFunc("POST /harmonogram/zapisz", p.chronione(p.zapiszPlan))
	mux.HandleFunc("POST /harmonogram/{id}/usun", p.chronione(p.usunPlan))
	mux.HandleFunc("GET /wyjscie", p.chronione(p.wyjscie))
	mux.HandleFunc("POST /wyjscie/start", p.chronione(p.zmienWyjscie(p.Magazyn.ZacznijWyjscie, "/wyjscie")))
	mux.HandleFunc("POST /wyjscie/uzyj", p.chronione(p.zmienWyjscie(p.Magazyn.UzyjWyjscia, "/")))
	mux.HandleFunc("POST /wyjscie/anuluj", p.chronione(p.zmienWyjscie(p.Magazyn.AnulujWyjscie, "/wyjscie")))
	mux.HandleFunc("GET /karty", p.chronione(p.karty))
	mux.HandleFunc("POST /karty/dodaj", p.chronione(p.zmienKarty(func(r *http.Request) error {
		return p.Magazyn.ZacznijDodawanieKarty(r.PostFormValue("rodzaj") == "prosta")
	})))
	mux.HandleFunc("POST /karty/anuluj", p.chronione(p.zmienKarty(func(*http.Request) error { return p.Magazyn.AnulujDodawanieKarty() })))
	mux.HandleFunc("POST /karty/{id}/usun", p.chronione(p.zmienKarty(func(r *http.Request) error { return p.Magazyn.UsunKarte(r.PathValue("id")) })))
	// Bez logowania: wystarcza podpis karty.
	mux.HandleFunc("GET /karta", p.przylozono)
	mux.HandleFunc("GET /odblokuj", p.wybor)
	mux.HandleFunc("POST /odblokuj", p.odblokuj)
	// Bez logowania, bo otwiera je instalowane urządzenie. Chroni je jednorazowy kod.
	mux.HandleFunc("GET /instaluj/{kod}", p.instalacja)
	mux.HandleFunc("GET /instaluj/{kod}/{plik}", p.plikInstalacji)
	// CrossOriginProtection odrzuca formularze wysłane z obcych stron (CSRF).
	return p.naglowki(http.NewCrossOriginProtection().Handler(mux)), nil
}

func (p *Panel) naglowki(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := w.Header()
		n.Set("Content-Security-Policy", "default-src 'none'; style-src 'self'; script-src 'self'; img-src 'self'; manifest-src 'self'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'")
		n.Set("X-Content-Type-Options", "nosniff")
		n.Set("Referrer-Policy", "same-origin")
		if p.Adres != "" {
			n.Set("Strict-Transport-Security", "max-age=31536000")
		}
		if !strings.HasPrefix(r.URL.Path, "/statyczne/") {
			n.Set("Cache-Control", "no-store")
		}
		r.Body = http.MaxBytesReader(w, r.Body, maksFormula)
		h.ServeHTTP(w, r)
	})
}

// --- logowanie ---

func (p *Panel) zalogowany(r *http.Request) bool {
	c, err := r.Cookie(ciasteczko)
	if err != nil {
		return false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return time.Now().Before(p.sesje[sha256.Sum256([]byte(c.Value))])
}

func (p *Panel) chronione(f http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !p.zalogowany(r) {
			http.Redirect(w, r, "/logowanie", http.StatusSeeOther)
			return
		}
		f(w, r)
	}
}

func (p *Panel) stronaLogowania(w http.ResponseWriter, r *http.Request) {
	if p.zalogowany(r) {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	p.pokaz(w, http.StatusOK, "logowanie", nil)
}

func (p *Panel) zaloguj(w http.ResponseWriter, r *http.Request) {
	if !p.wolnoProbowac(p.adresKlienta(r)) {
		w.Header().Set("Retry-After", "60")
		p.pokaz(w, http.StatusTooManyRequests, "logowanie", "Za dużo prób. Poczekaj minutę.")
		return
	}
	if bcrypt.CompareHashAndPassword(p.Skrot, []byte(r.PostFormValue("haslo"))) != nil {
		p.pokaz(w, http.StatusUnauthorized, "logowanie", "Złe hasło.")
		return
	}
	b := make([]byte, 32)
	rand.Read(b)
	wartosc := base64.RawURLEncoding.EncodeToString(b)
	teraz := time.Now()
	p.mu.Lock()
	for k, koniec := range p.sesje {
		if teraz.After(koniec) {
			delete(p.sesje, k)
		}
	}
	p.sesje[sha256.Sum256([]byte(wartosc))] = teraz.Add(czasSesji)
	p.mu.Unlock()
	p.ustawCiasteczko(w, wartosc, int(czasSesji.Seconds()))
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (p *Panel) wyloguj(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(ciasteczko); err == nil {
		p.mu.Lock()
		delete(p.sesje, sha256.Sum256([]byte(c.Value)))
		p.mu.Unlock()
	}
	p.ustawCiasteczko(w, "", -1)
	http.Redirect(w, r, "/logowanie", http.StatusSeeOther)
}

func (p *Panel) ustawCiasteczko(w http.ResponseWriter, wartosc string, wiek int) {
	http.SetCookie(w, &http.Cookie{
		Name: ciasteczko, Value: wartosc, Path: "/", MaxAge: wiek,
		HttpOnly: true, Secure: p.Adres != "", SameSite: http.SameSiteStrictMode,
	})
}

// wolnoProbowac: 5 prób od razu, potem jedna na 12 sekund, osobno dla każdego adresu.
// Adres z nagłówka można sfałszować, dlatego jest też wspólny limit.
func (p *Panel) wolnoProbowac(adres string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.proby) > 10000 {
		clear(p.proby)
	}
	if p.proby[adres] == nil {
		p.proby[adres] = rate.NewLimiter(rate.Every(12*time.Second), 5)
	}
	return p.proby[adres].Allow() && p.wszyscy.Allow()
}

func (p *Panel) adresKlienta(r *http.Request) string {
	if ip := r.Header.Get("X-Real-IP"); p.Adres != "" && ip != "" { // ustawia go serwer brzegowy hostingu
		return ip
	}
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	return host
}

// --- blokada ---

type widokUrzadzenia struct {
	blokada.Status
	NazwaTypu, NazwaProfilu, Od, Kontakt string
	NazwyFiltrow                         string
	Zablokowane, Polaczone               bool
	KoniecO, Zostalo                     string // puste, gdy blokada nie ma końca
	Sekundy                              int
}

type widokGlowny struct {
	Urzadzenia  []widokUrzadzenia
	Profile     []wierszProfilu
	Zablokowane string // np. "iPhone, iPad i Mac"; puste, gdy nic nie jest zablokowane
	Wolne       bool   // jest jeszcze co zablokować
	MaKarte     bool
	Wyjscie     bool // trwa wyjście awaryjne
	DoZdjecia   bool // coś da się odblokować kartą
	SekundyOd   int
	TrwaOd      string
	Dzis, Seria string
	Procent     int
	Zacheta     string
	Godzina     string // podpowiedź w polu „Do godziny”
	OpisPlanow  string
	Problem     string
}

func (p *Panel) glowna(w http.ResponseWriter, r *http.Request) {
	p.pokazGlowna(w, http.StatusOK, "")
}

func (p *Panel) pokazGlowna(w http.ResponseWriter, status int, problem string) {
	v := widokGlowny{Profile: p.wierszeProfili(), MaKarte: len(p.Magazyn.Karty()) > 0, Wyjscie: p.Magazyn.Wyjscie().Trwa, Problem: problem}
	teraz := time.Now()
	var od time.Time // najdłużej trwająca blokada
	var zablokowane []string
	for _, s := range p.Magazyn.Statusy() {
		u := p.widok(s)
		if u.Zablokowane {
			zablokowane = append(zablokowane, s.Nazwa)
			v.DoZdjecia = v.DoZdjecia || !s.Blokada.BezOdwrotu
			if od.IsZero() || s.Blokada.Od.Before(od) {
				od = s.Blokada.Od
			}
		} else {
			v.Wolne = true
		}
		v.Urzadzenia = append(v.Urzadzenia, u)
	}
	v.Zablokowane = wylicz(zablokowane)
	st := p.Magazyn.Statystyki()
	v.Dzis, v.Seria = dlugosc(st.Dzis), dni(st.Seria)
	v.Procent = procentCelu(st)
	if !od.IsZero() {
		trwa := max(0, teraz.Sub(od))
		v.SekundyOd, v.TrwaOd = int(trwa.Seconds()), dlugosc(trwa)
		switch {
		case st.Sesji == 0:
		case trwa > st.Najdluzsza:
			v.Zacheta = "Nowy rekord! Jeszcze nigdy nie było tak długo bez przerwy."
		default:
			v.Zacheta = "Do rekordu bez przerwy brakuje " + dlugosc(st.Najdluzsza-trwa+time.Minute) + "."
		}
	}
	v.Godzina = teraz.In(blokada.Strefa).Add(2 * time.Hour).Truncate(30 * time.Minute).Format("15:04")
	v.OpisPlanow = "Włączaj blokadę automatycznie"
	wlaczone := 0
	for _, x := range p.Magazyn.Plany() {
		if x.Wlaczony {
			wlaczone++
		}
	}
	if wlaczone > 0 {
		v.OpisPlanow = fmt.Sprintf("Włączone plany: %d", wlaczone)
	}
	p.pokaz(w, status, "glowna", v)
}

func (p *Panel) widok(s blokada.Status) widokUrzadzenia {
	u := widokUrzadzenia{Status: s, Kontakt: "Brak połączenia", NazwyFiltrow: nazwyFiltrow(s)}
	for _, t := range blokada.Typy {
		if t.ID == s.Typ {
			u.NazwaTypu = t.Nazwa
		}
	}
	if temu := time.Since(s.Kontakt); !s.Kontakt.IsZero() {
		u.Kontakt = "Ostatnie połączenie " + opisCzasu(temu)
		if temu < 15*time.Minute {
			u.Polaczone, u.Kontakt = true, "Połączono"
		}
	}
	if s.Blokada != nil {
		u.Zablokowane, u.Od = true, opisCzasu(time.Since(s.Blokada.Od))
		x, _ := p.znajdzProfil(s.Blokada.Profil)
		u.NazwaProfilu = x.Nazwa
		if do := s.Blokada.Do; !do.IsZero() {
			zostalo := max(0, time.Until(do))
			u.KoniecO, u.Zostalo, u.Sekundy = kiedy(do, time.Now()), dlugosc(zostalo+time.Minute-1), int(zostalo.Seconds())+2
		}
	}
	return u
}

// wylicz łączy nazwy: "A", "A i B", "A, B i C".
func wylicz(n []string) string {
	if len(n) < 2 {
		return strings.Join(n, "")
	}
	return strings.Join(n[:len(n)-1], ", ") + " i " + n[len(n)-1]
}

func opisCzasu(d time.Duration) string {
	switch {
	case d < time.Minute:
		return "przed chwilą"
	case d < time.Hour:
		return fmt.Sprintf("%d min temu", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%d godz. temu", int(d.Hours()))
	default:
		return fmt.Sprintf("%d dni temu", int(d.Hours()/24))
	}
}

func (p *Panel) wlacz(w http.ResponseWriter, r *http.Request) {
	r.ParseForm()
	if len(r.PostForm["urzadzenie"]) == 0 {
		p.pokazGlowna(w, http.StatusBadRequest, "Wybierz co najmniej jedno urządzenie.")
		return
	}
	var wybory []blokada.Wybor
	for _, id := range r.PostForm["urzadzenie"] {
		wybory = append(wybory, blokada.Wybor{Urzadzenie: id, Profil: r.PostForm.Get("profil-" + id)})
	}
	do, err := czasZFormularza(r.PostForm.Get("czas"), r.PostForm.Get("godzina"), time.Now())
	if err != nil {
		p.pokazGlowna(w, http.StatusBadRequest, err.Error())
		return
	}
	err = p.Magazyn.WlaczNa(do, r.PostForm.Get("bez_odwrotu") == "1", wybory...)
	p.poZmianie(w, r, err, "/", func(tresc string) { p.pokazGlowna(w, http.StatusBadRequest, tresc) })
}

// --- profile ---

type widokProfilu struct {
	Profil          blokada.Profil
	Kategorie       []kategoria
	Domeny, Wyjatki string
	Uzywany         bool
	Zamkniete       []string // usługi, których nie można teraz wyłączyć
	Problem         string
}

type kategoria struct {
	Nazwa  string
	Uslugi []blokada.Usluga
}

func (p *Panel) kategorie() []kategoria {
	var k []kategoria
	for _, u := range p.Uslugi.Lista() {
		i := slices.IndexFunc(k, func(x kategoria) bool { return x.Nazwa == u.Kategoria })
		if i < 0 {
			k, i = append(k, kategoria{Nazwa: u.Kategoria}), len(k)
		}
		k[i].Uslugi = append(k[i].Uslugi, u)
	}
	return k
}

const ikonWWierszu = 7

type wierszProfilu struct {
	blokada.Profil
	Ikony   []blokada.Usluga
	Wiecej  int // ile usług nie zmieściło się w ikonach
	Uzywany bool
	Opis    string
}

func (p *Panel) wierszeProfili() []wierszProfilu {
	var v []wierszProfilu
	for _, x := range p.Magazyn.Profile() {
		var czesci []string
		var wybrane []blokada.Usluga
		for _, u := range p.Uslugi.Lista() {
			if slices.Contains(x.Uslugi, u.ID) {
				wybrane = append(wybrane, u)
			}
		}
		if len(wybrane) > 0 {
			czesci = append(czesci, fmt.Sprintf("serwisy: %d", len(wybrane)))
		}
		if len(x.Domeny) > 0 {
			czesci = append(czesci, fmt.Sprintf("własne domeny: %d", len(x.Domeny)))
		}
		if len(x.Wyjatki) > 0 {
			czesci = append(czesci, fmt.Sprintf("wyjątki: %d", len(x.Wyjatki)))
		}
		opis := strings.Join(czesci, ", ")
		if opis == "" {
			opis = "Nic nie blokuje"
		}
		ikony := wybrane[:min(len(wybrane), ikonWWierszu)]
		opis = strings.ToUpper(opis[:1]) + opis[1:]
		v = append(v, wierszProfilu{x, ikony, len(wybrane) - len(ikony), p.Magazyn.Uzywany(x.ID), opis})
	}
	return v
}

func (p *Panel) profile(w http.ResponseWriter, r *http.Request) {
	p.pokaz(w, http.StatusOK, "profile", p.wierszeProfili())
}

func (p *Panel) nowyProfil(w http.ResponseWriter, r *http.Request) {
	p.pokaz(w, http.StatusOK, "profil", widokProfilu{Kategorie: p.kategorie()})
}

func (p *Panel) znajdzProfil(id string) (blokada.Profil, bool) {
	for _, x := range p.Magazyn.Profile() {
		if x.ID == id {
			return x, true
		}
	}
	return blokada.Profil{}, false
}

func (p *Panel) profil(w http.ResponseWriter, r *http.Request) {
	x, jest := p.znajdzProfil(r.PathValue("id"))
	if !jest {
		p.pokaz(w, http.StatusNotFound, "blad", "Nie ma takiego profilu.")
		return
	}
	p.pokazProfil(w, http.StatusOK, x, strings.Join(x.Domeny, "\n"), strings.Join(x.Wyjatki, "\n"), "")
}

func (p *Panel) pokazProfil(w http.ResponseWriter, status int, x blokada.Profil, domeny, wyjatki, problem string) {
	v := widokProfilu{Profil: x, Kategorie: p.kategorie(), Domeny: domeny, Wyjatki: wyjatki, Problem: problem}
	if v.Uzywany = p.Magazyn.Uzywany(x.ID); v.Uzywany {
		zapisany, _ := p.znajdzProfil(x.ID)
		v.Zamkniete = zapisany.Uslugi
	}
	p.pokaz(w, status, "profil", v)
}

func (p *Panel) zapiszProfil(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		p.pokaz(w, http.StatusBadRequest, "blad", "Formularz jest za duży lub uszkodzony.")
		return
	}
	f := r.PostForm
	x := blokada.Profil{
		ID: f.Get("id"), Nazwa: f.Get("nazwa"), Uslugi: f["usluga"],
		Domeny: podziel(f.Get("domeny")), Wyjatki: podziel(f.Get("wyjatki")),
	}
	_, err := p.Magazyn.ZapiszProfil(x)
	p.poZmianie(w, r, err, "/profile", func(tresc string) {
		p.pokazProfil(w, http.StatusBadRequest, x, f.Get("domeny"), f.Get("wyjatki"), tresc)
	})
}

func (p *Panel) usunProfil(w http.ResponseWriter, r *http.Request) {
	err := p.Magazyn.UsunProfil(r.PathValue("id"))
	p.poZmianie(w, r, err, "/profile", func(tresc string) { p.pokaz(w, http.StatusBadRequest, "blad", tresc) })
}

// podziel przyjmuje domeny rozdzielone nową linią, spacją, przecinkiem lub średnikiem.
func podziel(tekst string) []string {
	return strings.FieldsFunc(tekst, func(r rune) bool { return strings.ContainsRune(" \t\r\n,;", r) })
}

// --- wspólne ---

func (p *Panel) poZmianie(w http.ResponseWriter, r *http.Request, err error, dokad string, odrzuc func(string)) {
	var formularz blokada.BladFormularza
	switch {
	case err == nil:
		http.Redirect(w, r, dokad, http.StatusSeeOther)
	case errors.As(err, &formularz):
		odrzuc(formularz.Tresc)
	case errors.Is(err, blokada.ErrJuzZablokowane):
		odrzuc("Blokada tego urządzenia już trwa.")
	case errors.Is(err, blokada.ErrNieznanyProfil), errors.Is(err, blokada.ErrNieznaneUrzadzenie):
		odrzuc("Nie ma takiego profilu lub urządzenia.")
	default:
		slog.Error("nie udało się zapisać stanu", "blad", err)
		p.pokaz(w, http.StatusInternalServerError, "blad", "Nie udało się zapisać zmiany. Nic się nie zmieniło.")
	}
}

func (p *Panel) pokaz(w http.ResponseWriter, status int, nazwa string, dane any) {
	var b bytes.Buffer
	if err := p.szablony[nazwa].ExecuteTemplate(&b, "uklad", dane); err != nil {
		slog.Error("szablon", "nazwa", nazwa, "blad", err)
		http.Error(w, "błąd strony", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	b.WriteTo(w)
}
