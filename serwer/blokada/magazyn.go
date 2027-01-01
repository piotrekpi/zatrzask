// Package blokada trzyma stan blokad, profile i tajne adresy urządzeń.
package blokada

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"golang.org/x/time/rate"

	"github.com/piotrekpi/zatrzask/serwer/resolver"
)

var (
	ErrNieznaneUrzadzenie = errors.New("nie ma takiego urządzenia")
	ErrNieznanyProfil     = errors.New("nie ma takiego profilu")
	ErrJuzZablokowane     = errors.New("blokada już trwa")
)

// ID dwóch urządzeń, które istnieją od pierwszego uruchomienia. Kolejne dostają losowe ID.
const (
	Telefon = "telefon"
	Mac     = "mac"
)

type Blokada struct {
	Profil     string    `json:"profil"`
	Od         time.Time `json:"od"`
	Do         time.Time `json:"do,omitzero"` // zero: do odblokowania kartą
	BezOdwrotu bool      `json:"bez_odwrotu,omitempty"`
}

type Urzadzenie struct {
	ID      string   `json:"id"`
	Nazwa   string   `json:"nazwa"`
	Typ     string   `json:"typ"`
	Token   string   `json:"token"`
	Profil  string   `json:"profil"`             // ostatnio wybrany; w trakcie blokady liczy się Blokada.Profil
	AdresIP string   `json:"adres_ip,omitempty"` // tylko tryb lokalny
	Filtry  []string `json:"filtry,omitempty"`   // działają zawsze, także bez blokady
	Blokada *Blokada `json:"blokada"`
}

type Profil struct {
	ID      string   `json:"id"`
	Nazwa   string   `json:"nazwa"`
	Uslugi  []string `json:"uslugi"`
	Domeny  []string `json:"domeny"`
	Wyjatki []string `json:"wyjatki"`
}

type stan struct {
	Wersja         int          `json:"wersja"`
	Urzadzenia     []Urzadzenie `json:"urzadzenia"`
	Profile        []Profil     `json:"profile"`
	WyjatkiFiltrow []string     `json:"wyjatki_filtrow,omitempty"`
	Wyjscie        *wyjscie     `json:"wyjscie,omitempty"`
	UzyteWyjscia   []time.Time  `json:"uzyte_wyjscia,omitempty"`
	Sesje          []Sesja      `json:"sesje,omitempty"`
	Cel            int          `json:"cel,omitempty"` // godzin w tygodniu
	Plany          []Plan       `json:"plany,omitempty"`
	Karty          []Karta      `json:"karty,omitempty"`
	NowaProsta     string       `json:"nowa_prosta,omitempty"` // sekret z linku karty NTAG215, j.w.
	NowaKarta      string       `json:"nowa_karta,omitempty"`  // klucz karty czekającej na pierwsze przyłożenie
}

// Magazyn jest jedynym miejscem, które zna stan blokady. Każda zmiana najpierw trafia
// na dysk, a dopiero potem zaczyna obowiązywać.
type Magazyn struct {
	sciezka    string
	uslugi     *Uslugi
	wlasnyHost string
	// Filtr sprawdza domenę na listach; ustawiany przed startem serwera. nil: filtry nie działają.
	Filtr func(filtr, domena string) bool

	teraz func() time.Time // zegar wyjścia awaryjnego

	mu             sync.RWMutex
	stan           stan
	reguly         map[string]*resolver.Reguly // ID urządzenia -> reguły trwającej blokady
	obserwowane    *resolver.Reguly
	wyjatkiFiltrow *resolver.Reguly
	kontakt        map[string]time.Time
	limity         map[string]*rate.Limiter
}

// Otworz wczytuje stan albo tworzy nowy przy pierwszym uruchomieniu. Uszkodzony plik
// jest błędem: ciche zaczęcie od zera wyłączyłoby blokadę.
func Otworz(katalog string, uslugi *Uslugi, wlasnyHost string) (*Magazyn, error) {
	if err := os.MkdirAll(katalog, 0o700); err != nil {
		return nil, err
	}
	m := &Magazyn{
		sciezka: filepath.Join(katalog, "stan.json"), uslugi: uslugi, wlasnyHost: wlasnyHost, teraz: time.Now,
		kontakt: map[string]time.Time{}, limity: map[string]*rate.Limiter{},
	}
	dane, err := os.ReadFile(m.sciezka)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		m.stan = nowyStan(uslugi)
		if err := m.zapisz(m.stan); err != nil {
			return nil, err
		}
	case err != nil:
		return nil, err
	default:
		if err := json.Unmarshal(dane, &m.stan); err != nil {
			return nil, fmt.Errorf("plik stanu jest uszkodzony: %w", err)
		}
		m.stan.uzupelnij()
		if err := sprawdz(m.stan); err != nil {
			return nil, fmt.Errorf("plik stanu jest uszkodzony: %w", err)
		}
	}
	m.przelicz()
	return m, nil
}

func nowyStan(uslugi *Uslugi) stan {
	wszystkie := uslugi.Domyslne()
	return stan{
		Wersja: 1,
		Urzadzenia: []Urzadzenie{
			{ID: Telefon, Nazwa: "iPhone", Typ: IOS, Token: nowyToken(), Profil: "nauka"},
			{ID: Mac, Nazwa: "Mac", Typ: MacOS, Token: nowyToken(), Profil: "nauka"},
		},
		Profile: []Profil{
			{ID: "nauka", Nazwa: "Nauka", Uslugi: wszystkie, Domeny: []string{}, Wyjatki: []string{}},
			{ID: "noc", Nazwa: "Noc", Uslugi: slices.Clone(wszystkie), Domeny: []string{}, Wyjatki: []string{}},
		},
	}
}

func sprawdz(s stan) error {
	if s.Wersja != 1 {
		return fmt.Errorf("nieznana wersja %d", s.Wersja)
	}
	if len(s.Urzadzenia) == 0 || len(s.Profile) == 0 {
		return errors.New("brak urządzeń lub profili")
	}
	zajete := map[string]bool{}
	for _, u := range s.Urzadzenia {
		if u.ID == "" || zajete[u.ID] || !znanyTyp(u.Typ) {
			return fmt.Errorf("złe dane urządzenia %q", u.ID)
		}
		if len(u.Token) < 32 || zajete[u.Token] {
			return fmt.Errorf("zły tajny adres urządzenia %q", u.ID)
		}
		zajete[u.ID], zajete[u.Token] = true, true
		if u.Blokada != nil && !slices.ContainsFunc(s.Profile, func(p Profil) bool { return p.ID == u.Blokada.Profil }) {
			return fmt.Errorf("urządzenie %q używa nieistniejącego profilu", u.ID)
		}
	}
	return nil
}

func nowyToken() string {
	b := make([]byte, 24) // 192 bity: nie do zgadnięcia
	rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

// Znajdz rozpoznaje urządzenie po tajnym adresie i zapamiętuje porę kontaktu, bez treści zapytania.
func (m *Magazyn) Znajdz(token string) (resolver.Urzadzenie, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, u := range m.stan.Urzadzenia {
		if subtle.ConstantTimeCompare([]byte(u.Token), []byte(token)) == 1 {
			m.kontakt[u.ID] = time.Now()
			return m.dlaResolvera(u), true
		}
	}
	return resolver.Urzadzenie{}, false
}

// ZnajdzID działa jak Znajdz, ale dla lokalnego DNS, który rozpoznaje urządzenie po sieci.
func (m *Magazyn) ZnajdzID(id string) (resolver.Urzadzenie, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	u := m.stan.urzadzenie(id)
	if u == nil {
		return resolver.Urzadzenie{}, false
	}
	m.kontakt[id] = time.Now()
	return m.dlaResolvera(*u), true
}

func (m *Magazyn) Obserwowane() *resolver.Reguly {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.obserwowane
}

// Status to kopia danych urządzenia do pokazania na zewnątrz.
type Status struct {
	Urzadzenie
	Kontakt time.Time // zero, jeśli urządzenie nie pytało od startu serwera
}

func (m *Magazyn) Statusy() []Status {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var s []Status
	for _, u := range m.stan.Urzadzenia {
		if u.Blokada != nil {
			b := *u.Blokada
			u.Blokada = &b
		}
		s = append(s, Status{Urzadzenie: u, Kontakt: m.kontakt[u.ID]})
	}
	return s
}

// Wlacz zaczyna blokadę na podanych urządzeniach, na wszystkich albo na żadnym. Każde może mieć
// inny profil. Trwającej nie można zastąpić, bo inny profil mógłby być łagodniejszy.
func (m *Magazyn) Wlacz(wybory ...Wybor) error { return m.WlaczNa(time.Time{}, false, wybory...) }

// Wylacz kończy blokadę po przyłożeniu karty.
func (m *Magazyn) Wylacz(urzadzenia ...string) error {
	return m.zmien(func(s *stan) error {
		for _, id := range urzadzenia {
			u := s.urzadzenie(id)
			if u == nil {
				return ErrNieznaneUrzadzenie
			}
			if u.Blokada != nil && u.Blokada.BezOdwrotu {
				return ErrBezOdwrotu
			}
			s.zakoncz(u, m.teraz(), KoniecKarta)
		}
		return nil
	})
}

func (s *stan) urzadzenie(id string) *Urzadzenie {
	for i := range s.Urzadzenia {
		if s.Urzadzenia[i].ID == id {
			return &s.Urzadzenia[i]
		}
	}
	return nil
}

// zmien pracuje na kopii: jeśli f albo zapis się nie uda, stary stan zostaje bez zmian.
func (m *Magazyn) zmien(f func(*stan) error) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	nowy := m.kopia()
	nowy.uplyw(m.teraz()) // f ma widzieć stan na teraz
	if err := f(&nowy); err != nil {
		return err
	}
	return m.zatwierdz(nowy)
}

func (m *Magazyn) kopia() stan {
	nowy := m.stan
	nowy.Urzadzenia = slices.Clone(m.stan.Urzadzenia)
	nowy.Profile = slices.Clone(m.stan.Profile)
	return nowy
}

func (m *Magazyn) zatwierdz(nowy stan) error {
	nowy.uzupelnij()
	if err := m.zapisz(nowy); err != nil {
		return err
	}
	m.stan = nowy
	m.przelicz()
	return nil
}

func (m *Magazyn) przelicz() {
	profile := map[string]*resolver.Reguly{}
	var wszystkie []string
	for _, p := range m.stan.Profile {
		domeny := append(m.uslugi.Domeny(p.Uslugi), p.Domeny...)
		wszystkie = append(wszystkie, domeny...)
		// Własny adres musi zawsze działać, inaczej nie dałoby się odblokować.
		wyjatki := append(slices.Clone(p.Wyjatki), m.wlasnyHost)
		profile[p.ID] = resolver.NoweReguly(append(domeny, m.uslugi.Obejscia()...), wyjatki)
	}
	m.reguly = map[string]*resolver.Reguly{}
	limity := map[string]*rate.Limiter{}
	for _, u := range m.stan.Urzadzenia {
		if limity[u.ID] = m.limity[u.ID]; limity[u.ID] == nil {
			limity[u.ID] = rate.NewLimiter(100, 400)
		}
		if u.Blokada != nil {
			m.reguly[u.ID] = profile[u.Blokada.Profil]
		}
	}
	m.limity = limity
	// Własny adres nigdy nie może zniknąć przez cudzą listę.
	m.wyjatkiFiltrow = resolver.NoweReguly(append(slices.Clone(m.stan.WyjatkiFiltrow), m.wlasnyHost), nil)
	m.obserwowane = resolver.NoweReguly(append(wszystkie, m.uslugi.Obejscia()...), nil)
}

// zapisz podmienia plik jednym ruchem, więc przerwany zapis nie zniszczy poprzedniego stanu.
func (m *Magazyn) zapisz(s stan) error {
	dane, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	katalog := filepath.Dir(m.sciezka)
	tmp, err := os.CreateTemp(katalog, "stan-*.tmp") // CreateTemp nadaje uprawnienia 0600
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(dane)
	if err == nil {
		err = tmp.Sync()
	}
	if err = errors.Join(err, tmp.Close()); err != nil {
		return err
	}
	if err := os.Rename(tmp.Name(), m.sciezka); err != nil {
		return err
	}
	if d, err := os.Open(katalog); err == nil {
		d.Sync()
		d.Close()
	}
	return nil
}
