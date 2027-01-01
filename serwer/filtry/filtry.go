// Package filtry blokuje całe kategorie stron na podstawie publicznych list: reklamy, 18+, oszustwa i hazard.
package filtry

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"hash/maphash"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/publicsuffix"
)

const (
	Reklamy  = "reklamy"
	Dorosli  = "dorosli"
	Oszustwa = "oszustwa"
	Hazard   = "hazard"

	odswiezanieCo = 12 * time.Hour
	ponowPo       = 15 * time.Minute
	maksPlik      = 64 << 20
)

type Lista struct {
	ID    string // nazwa pliku w pamięci podręcznej
	Nazwa string
	Adres string
	Min   int // mniej wpisów oznacza uszkodzony plik
}

type Filtr struct {
	ID, Nazwa, Opis string
	Listy           []Lista
}

// Wybór list jest opisany w docs/FILTRY.md. Listy nie są częścią tego repozytorium: serwer pobiera je sam.
const hagezi = "https://raw.githubusercontent.com/hagezi/dns-blocklists/main/wildcard/"

var Wszystkie = []Filtr{
	{Reklamy, "Reklamy i śledzenie", "Reklamy na stronach i w aplikacjach oraz skrypty, które Cię śledzą.", []Lista{
		{"hagezi-pro", "HaGeZi Multi Pro", hagezi + "pro-onlydomains.txt", 50000},
		{"oisd-big", "OISD Big", "https://big.oisd.nl/domainswild2", 50000},
		{"adguard", "AdGuard DNS", "https://adguardteam.github.io/AdGuardSDNSFilter/Filters/filter.txt", 20000},
		{"polskie", "Polskie filtry CertyficateIT", "https://raw.githubusercontent.com/MajkiIT/polish-ads-filter/master/polish-pihole-filters/hostfile.txt", 200},
	}},
	{Dorosli, "Strony 18+", "Pornografia. Włącza też bezpieczne wyszukiwanie w Google, Bing i DuckDuckGo.", []Lista{
		{"hagezi-nsfw", "HaGeZi NSFW", hagezi + "nsfw-onlydomains.txt", 20000},
		{"oisd-nsfw", "OISD NSFW", "https://nsfw.oisd.nl/domainswild2", 20000},
		{"hagezi-nosafe", "HaGeZi: wyszukiwarki bez SafeSearch", hagezi + "nosafesearch-onlydomains.txt", 20},
	}},
	{Oszustwa, "Oszustwa i wirusy", "Fałszywe sklepy i banki, wyłudzanie haseł, złośliwe strony.", []Lista{
		{"cert-polska", "CERT Polska", "https://hole.cert.pl/domains/v2/domains.txt", 5000},
		{"kadhosts", "KADhosts", "https://raw.githubusercontent.com/PolishFiltersTeam/KADhosts/master/KADhosts.txt", 5000},
		{"hagezi-tif", "HaGeZi Threat Intelligence", hagezi + "tif.medium-onlydomains.txt", 20000},
	}},
	{Hazard, "Hazard", "Bukmacherzy i kasyna, także legalne, oraz rejestr Ministerstwa Finansów.", []Lista{
		{"hagezi-hazard", "HaGeZi Gambling", hagezi + "gambling.medium-onlydomains.txt", 10000},
		{"rejestr-mf", "Rejestr domen MF", "https://hazard.mf.gov.pl/api/Register", 5000},
	}},
}

func Znany(id string) bool {
	return slices.ContainsFunc(Wszystkie, func(f Filtr) bool { return f.ID == id })
}

// niezbedne strony nie mogą trafić na żadną listę. Jeśli trafią, lista jest zepsuta i zostaje poprzednia.
var niezbedne = []string{
	"google.com", "www.google.com", "apple.com", "icloud.com", "microsoft.com", "github.com", "githubusercontent.com",
	"cloudflare.com", "wikipedia.org", "gov.pl", "login.gov.pl", "allegro.pl", "mbank.pl", "ipko.pl", "blik.com",
	"youtube.com", "instagram.com", "example.com",
}

var ziarno = maphash.MakeSeed()

// zbior trzyma posortowane skróty domen zamiast tekstu: milion domen to 8 MB, a nie ponad 100 MB.
// Szansa, że zwykła strona trafi na cudzy skrót, jest pomijalna (rzędu 1 do 10^13).
type zbior []uint64

func (z zbior) ma(domena string) bool {
	_, jest := slices.BinarySearch(z, maphash.String(ziarno, domena))
	return jest
}

type reguly struct{ blokowane, wyjatki zbior }

// blokuje: reguła obejmuje subdomeny, wygrywa dokładniejsza, a przy remisie wyjątek.
func (r *reguly) blokuje(nazwa string) bool {
	nazwa = strings.ToLower(strings.TrimSuffix(nazwa, "."))
	for strings.Contains(nazwa, ".") {
		if r.wyjatki.ma(nazwa) {
			return false
		}
		if r.blokowane.ma(nazwa) {
			return true
		}
		_, nazwa, _ = strings.Cut(nazwa, ".")
	}
	return false
}

// Stan opisuje filtr do pokazania w panelu.
type Stan struct {
	Domeny  int
	Pobrano time.Time // najstarsza z list; zero, gdy filtr jeszcze nie działa
	Braki   []string  // listy, których nie udało się pobrać ani razu
}

type Silnik struct {
	Klient  *http.Client
	filtry  []Filtr
	katalog string

	mu     sync.RWMutex
	reguly map[string]*reguly
	stany  map[string]Stan
}

func Nowy(katalog string, filtry []Filtr) (*Silnik, error) {
	s := &Silnik{
		Klient: &http.Client{Timeout: 2 * time.Minute}, filtry: filtry, katalog: katalog,
		reguly: map[string]*reguly{}, stany: map[string]Stan{},
	}
	return s, os.MkdirAll(katalog, 0o700)
}

func (s *Silnik) Blokuje(filtr, nazwa string) bool {
	s.mu.RLock()
	r := s.reguly[filtr]
	s.mu.RUnlock()
	return r != nil && r.blokuje(nazwa)
}

func (s *Silnik) Stan(filtr string) Stan {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.stany[filtr]
}

// Pracuj wczytuje zapisane listy, a potem pobiera nowe wersje aż do końca ctx.
func (s *Silnik) Pracuj(ctx context.Context) {
	for _, f := range s.filtry {
		s.zbuduj(f)
	}
	for {
		czekaj := odswiezanieCo
		if !s.Odswiez(ctx) {
			czekaj = ponowPo
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(czekaj):
		}
	}
}

// Odswiez pobiera nieaktualne listy. Przy błędzie zostaje ostatnia dobra wersja.
func (s *Silnik) Odswiez(ctx context.Context) bool {
	wszystko := true
	for _, f := range s.filtry {
		zmiana := false
		for _, l := range f.Listy {
			// Zapas, żeby lista nie czekała kolejnych 12 godzin przez kilka sekund różnicy.
			if i, err := os.Stat(s.plik(l)); err == nil && time.Since(i.ModTime()) < odswiezanieCo-time.Hour {
				continue
			}
			if err := s.pobierz(ctx, l); err != nil {
				if ctx.Err() != nil {
					return false
				}
				slog.Warn("nie udało się pobrać listy", "lista", l.ID, "blad", err)
				wszystko = false
				continue
			}
			zmiana = true
		}
		if zmiana {
			s.zbuduj(f)
		}
	}
	return wszystko
}

func (s *Silnik) plik(l Lista) string { return filepath.Join(s.katalog, l.ID+".txt") }

func (s *Silnik) pobierz(ctx context.Context, l Lista) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, l.Adres, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "filtr-dns/1")
	resp, err := s.Klient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("status %d", resp.StatusCode)
	}
	dane, err := io.ReadAll(io.LimitReader(resp.Body, maksPlik+1))
	if err != nil {
		return err
	}
	if len(dane) > maksPlik {
		return errors.New("plik jest za duży")
	}
	if _, err := czytaj(dane, l.Min); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(s.katalog, "lista-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(dane)
	if err = errors.Join(err, tmp.Close()); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), s.plik(l))
}

func (s *Silnik) zbuduj(f Filtr) {
	suma, stan := &reguly{}, Stan{}
	for _, l := range f.Listy {
		dane, err := os.ReadFile(s.plik(l))
		var r *reguly
		if err == nil {
			r, err = czytaj(dane, l.Min)
		}
		if err != nil {
			stan.Braki = append(stan.Braki, l.Nazwa)
			continue
		}
		suma.blokowane = append(suma.blokowane, r.blokowane...)
		suma.wyjatki = append(suma.wyjatki, r.wyjatki...)
		if i, err := os.Stat(s.plik(l)); err == nil && (stan.Pobrano.IsZero() || i.ModTime().Before(stan.Pobrano)) {
			stan.Pobrano = i.ModTime()
		}
	}
	suma.uporzadkuj()
	stan.Domeny = len(suma.blokowane)
	s.mu.Lock()
	s.reguly[f.ID], s.stany[f.ID] = suma, stan
	s.mu.Unlock()
}

func (r *reguly) uporzadkuj() {
	for _, z := range []*zbior{&r.blokowane, &r.wyjatki} {
		slices.SortFunc(*z, cmp.Compare[uint64])
		*z = slices.Clip(slices.Compact(*z))
	}
}

// czytaj rozumie listy samych domen, pliki hosts, proste reguły AdGuard (||domena^, @@||domena^)
// i rejestr Ministerstwa Finansów w XML. Reguł z wyrażeniami i dodatkowymi warunkami nie używa.
func czytaj(dane []byte, min int) (*reguly, error) {
	r := &reguly{}
	sk := bufio.NewScanner(bytes.NewReader(dane))
	sk.Buffer(nil, 1<<20)
	for sk.Scan() {
		domena, wyjatek := zLinii(sk.Text())
		if domena == "" {
			continue
		}
		skrot := maphash.String(ziarno, domena)
		if wyjatek {
			r.wyjatki = append(r.wyjatki, skrot)
		} else {
			r.blokowane = append(r.blokowane, skrot)
		}
	}
	if err := sk.Err(); err != nil {
		return nil, err
	}
	r.uporzadkuj()
	if len(r.blokowane) < min {
		return nil, fmt.Errorf("za mało wpisów: %d", len(r.blokowane))
	}
	for _, n := range niezbedne {
		if r.blokuje(n) {
			return nil, fmt.Errorf("lista blokuje %s", n)
		}
	}
	return r, nil
}

func zLinii(linia string) (domena string, wyjatek bool) {
	linia = strings.TrimSpace(linia)
	if linia == "" || strings.ContainsRune("#![/", rune(linia[0])) {
		return "", false
	}
	if strings.HasPrefix(linia, "<") {
		_, po, jest := strings.Cut(linia, "<AdresDomeny>")
		if !jest {
			return "", false
		}
		linia, _, _ = strings.Cut(po, "<")
		linia = strings.TrimSpace(linia)
	} else if po, jest := strings.CutPrefix(linia, "@@"); jest || strings.HasPrefix(linia, "||") {
		po, zDomena := strings.CutPrefix(po, "||")
		po, koniec := strings.CutSuffix(strings.TrimSuffix(strings.TrimSuffix(po, "$important"), "|"), "^")
		if !zDomena || !koniec {
			return "", false
		}
		linia, wyjatek = po, jest
	} else {
		linia, _, _ = strings.Cut(linia, "#")
		pola := strings.Fields(linia)
		if len(pola) == 2 && (pola[0] == "0.0.0.0" || pola[0] == "127.0.0.1") {
			pola = pola[1:]
		}
		if len(pola) != 1 {
			return "", false
		}
		linia = strings.TrimPrefix(pola[0], "*.")
	}
	linia = strings.ToLower(strings.TrimSuffix(linia, "."))
	if !poprawna(linia) {
		return "", false
	}
	return linia, wyjatek
}

// poprawna odrzuca też adresy IP i same końcówki, np. com.pl.
func poprawna(d string) bool {
	if len(d) > 253 || !strings.Contains(d, ".") || strings.HasPrefix(d, ".") || strings.Contains(d, "..") {
		return false
	}
	for i := range len(d) {
		c := d[i]
		if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-' || c == '_' || c == '.') {
			return false
		}
	}
	if k := d[strings.LastIndexByte(d, '.')+1:]; k == "" || k[0] >= '0' && k[0] <= '9' {
		return false
	}
	koncowka, icann := publicsuffix.PublicSuffix(d)
	return !(icann && koncowka == d)
}
