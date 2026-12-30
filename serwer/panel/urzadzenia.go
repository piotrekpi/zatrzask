package panel

import (
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"html/template"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"rsc.io/qr"

	"github.com/piotrekpi/zatrzask/serwer/blokada"
	"github.com/piotrekpi/zatrzask/serwer/instalator"
)

const (
	plikApple    = "Zatrzask.mobileconfig"
	plikWindows  = "Zatrzask-instalator.exe"
	waznoscKodu  = 30 * time.Minute
	czasPobrania = 5 * time.Minute
	domyslnyTyp  = blokada.IOS
)

// kodInstalacji pozwala przez chwilę pobrać instalator jednego urządzenia bez logowania.
type kodInstalacji struct {
	urzadzenie string
	koniec     time.Time
}

func (p *Panel) urzadzenia(w http.ResponseWriter, r *http.Request) {
	var v []widokUrzadzenia
	for _, s := range p.Magazyn.Statusy() {
		v = append(v, p.widok(s))
	}
	p.pokaz(w, http.StatusOK, "urzadzenia", v)
}

type widokNowego struct {
	Typy                []blokada.Typ
	Nazwa, Typ, Problem string
}

func (p *Panel) noweUrzadzenie(w http.ResponseWriter, r *http.Request) {
	p.pokaz(w, http.StatusOK, "noweurzadzenie", widokNowego{Typy: blokada.Typy, Typ: domyslnyTyp})
}

func (p *Panel) dodajUrzadzenie(w http.ResponseWriter, r *http.Request) {
	nazwa, typ := r.PostFormValue("nazwa"), r.PostFormValue("typ")
	id, err := p.Magazyn.DodajUrzadzenie(nazwa, typ)
	p.poZmianie(w, r, err, "/urzadzenia/"+id, func(tresc string) {
		p.pokaz(w, http.StatusBadRequest, "noweurzadzenie", widokNowego{blokada.Typy, nazwa, typ, tresc})
	})
}

type widokSzczegolow struct {
	widokUrzadzenia
	Link       string // strona instalacji; pusty bez publicznego adresu
	QR         template.HTML
	Lokalny    string
	TenSerwer  bool // w trybie lokalnym: komputer, na którym działa serwer
	AdresDNS   string
	Formularz  struct{ Nazwa, AdresIP string }
	Problem    string
	MoznaUsunc bool
}

func (p *Panel) urzadzenie(w http.ResponseWriter, r *http.Request) {
	s, jest := p.Magazyn.Urzadzenie(r.PathValue("id"))
	if !jest {
		p.pokaz(w, http.StatusNotFound, "blad", "Nie ma takiego urządzenia.")
		return
	}
	p.pokazUrzadzenie(w, http.StatusOK, s, s.Nazwa, s.AdresIP, "")
}

func (p *Panel) pokazUrzadzenie(w http.ResponseWriter, status int, s blokada.Status, nazwa, ip, problem string) {
	v := widokSzczegolow{widokUrzadzenia: p.widok(s), Lokalny: p.Lokalny, Problem: problem}
	v.Formularz.Nazwa, v.Formularz.AdresIP = nazwa, ip
	v.TenSerwer = p.Lokalny != "" && s.ID == blokada.Mac
	v.MoznaUsunc = !v.Zablokowane && !v.TenSerwer
	switch {
	case p.Adres != "":
		v.Link = p.Adres + "/instaluj/" + p.nowyKod(s.ID)
		var err error
		if v.QR, err = kodQR(v.Link); err != nil {
			slog.Error("kod QR", "blad", err)
		}
	case p.Lokalny != "":
		v.AdresDNS = adresWSieci()
	}
	p.pokaz(w, status, "urzadzenie", v)
}

func (p *Panel) zmienUrzadzenie(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	s, jest := p.Magazyn.Urzadzenie(id)
	if !jest {
		p.pokaz(w, http.StatusNotFound, "blad", "Nie ma takiego urządzenia.")
		return
	}
	nazwa, ip := r.PostFormValue("nazwa"), s.AdresIP
	if p.Lokalny != "" {
		ip = r.PostFormValue("adres_ip")
	}
	err := p.Magazyn.ZmienUrzadzenie(id, nazwa, ip)
	p.poZmianie(w, r, err, "/urzadzenia/"+id, func(tresc string) {
		p.pokazUrzadzenie(w, http.StatusBadRequest, s, nazwa, ip, tresc)
	})
}

func (p *Panel) usunUrzadzenie(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if p.Lokalny != "" && id == blokada.Mac {
		p.pokaz(w, http.StatusBadRequest, "blad", "Na tym komputerze działa serwer, więc nie można go usunąć.")
		return
	}
	err := p.Magazyn.UsunUrzadzenie(id)
	p.poZmianie(w, r, err, "/urzadzenia", func(tresc string) { p.pokaz(w, http.StatusBadRequest, "blad", tresc) })
}

// --- instalacja ---

func (p *Panel) nowyKod(urzadzenie string) string {
	b := make([]byte, 24)
	rand.Read(b)
	kod := base64.RawURLEncoding.EncodeToString(b)
	teraz := time.Now()
	p.mu.Lock()
	defer p.mu.Unlock()
	for k, v := range p.kody {
		if teraz.After(v.koniec) {
			delete(p.kody, k)
		}
	}
	p.kody[kod] = kodInstalacji{urzadzenie, teraz.Add(waznoscKodu)}
	return kod
}

func (p *Panel) poKodzie(w http.ResponseWriter, r *http.Request) (blokada.Status, bool) {
	p.mu.Lock()
	k, jest := p.kody[r.PathValue("kod")]
	p.mu.Unlock()
	if jest && time.Now().Before(k.koniec) {
		if s, jest := p.Magazyn.Urzadzenie(k.urzadzenie); jest {
			return s, true
		}
	}
	p.pokaz(w, http.StatusNotFound, "blad", "Ten link wygasł. Otwórz urządzenie w panelu, żeby dostać nowy.")
	return blokada.Status{}, false
}

type widokInstalacji struct {
	Nazwa, Typ, Plik, AdresDNS string
	BrakPliku                  bool
}

func (p *Panel) instalacja(w http.ResponseWriter, r *http.Request) {
	s, ok := p.poKodzie(w, r)
	if !ok {
		return
	}
	v := widokInstalacji{Nazwa: s.Nazwa, Typ: s.Typ}
	katalog := "/instaluj/" + r.PathValue("kod") + "/"
	switch s.Typ {
	case blokada.IOS, blokada.MacOS:
		v.Plik = katalog + plikApple
	case blokada.Windows:
		v.Plik = katalog + plikWindows
		_, err := os.Stat(p.Windows)
		v.BrakPliku = err != nil
	case blokada.Android:
		v.AdresDNS = p.adresDNS(s)
	}
	p.pokaz(w, http.StatusOK, "instalacja", v)
}

func (p *Panel) plikInstalacji(w http.ResponseWriter, r *http.Request) {
	s, ok := p.poKodzie(w, r)
	if !ok {
		return
	}
	var dane []byte
	var err error
	switch plik := r.PathValue("plik"); {
	case plik == plikApple && (s.Typ == blokada.IOS || s.Typ == blokada.MacOS):
		dane, err = instalator.Mobileconfig(p.adresDNS(s))
		w.Header().Set("Content-Type", "application/x-apple-aspen-config")
	case plik == plikWindows && s.Typ == blokada.Windows:
		if dane, err = os.ReadFile(p.Windows); err == nil {
			dane, err = instalator.Dolacz(dane, p.adresDNS(s))
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Disposition", `attachment; filename="`+plikWindows+`"`)
	default:
		p.pokaz(w, http.StatusNotFound, "blad", "Nie ma takiego pliku.")
		return
	}
	if err != nil {
		slog.Error("nie można przygotować instalatora", "typ", s.Typ)
		w.Header().Del("Content-Disposition")
		p.pokaz(w, http.StatusInternalServerError, "blad", "Nie udało się przygotować instalatora.")
		return
	}
	// Wolne łącze nie zdąży pobrać kilku MB w domyślnym czasie na odpowiedź.
	http.NewResponseController(w).SetWriteDeadline(time.Now().Add(czasPobrania))
	w.Header().Set("Content-Length", fmt.Sprint(len(dane)))
	w.Write(dane)
}

func (p *Panel) adresDNS(s blokada.Status) string { return p.Adres + "/dns/" + s.Token }

func kodQR(tekst string) (template.HTML, error) {
	k, err := qr.Encode(tekst, qr.M)
	if err != nil {
		return "", err
	}
	const margines = 4
	var d strings.Builder
	for y := range k.Size {
		for x := range k.Size {
			if k.Black(x, y) {
				fmt.Fprintf(&d, "M%d %dh1v1h-1z", x+margines, y+margines)
			}
		}
	}
	bok := k.Size + 2*margines
	return template.HTML(fmt.Sprintf(`<svg class="qr" viewBox="0 0 %d %d" role="img" aria-label="Kod QR z linkiem do instalacji" shape-rendering="crispEdges"><path fill="#fff" d="M0 0h%dv%dH0z"/><path fill="#000" d="%s"/></svg>`, bok, bok, bok, bok, d.String())), nil
}

// adresWSieci zwraca adres tego komputera w sieci domowej. Połączenie UDP niczego nie wysyła.
func adresWSieci() string {
	c, err := net.Dial("udp4", "1.1.1.1:53")
	if err != nil {
		return ""
	}
	defer c.Close()
	return c.LocalAddr().(*net.UDPAddr).IP.String()
}
