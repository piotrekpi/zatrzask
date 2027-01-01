package filtry

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestZLinii(t *testing.T) {
	for linia, chce := range map[string]string{
		"reklama.com": "reklama.com", "*.Reklama.com": "reklama.com", "0.0.0.0 ads.pl # opis": "ads.pl",
		"127.0.0.1\tads.pl": "ads.pl", "||ads.pl^": "ads.pl", "||ads.pl^$important": "ads.pl", "||ads.pl^|": "ads.pl",
		"@@||dobra.pl^": "!dobra.pl", "@@||dobra.pl^|": "!dobra.pl",
		"    <AdresDomeny>kasyno.com</AdresDomeny>": "kasyno.com",
		"# opis": "", "! opis": "", "[Adblock]": "", "/^ads[0-9]/": "", "||ads.pl^$client=x": "", "||ads*.pl^": "",
		"@@/wzor/": "", "0.0.0.0 0.0.0.0": "", "1.2.3.4": "", "com.pl": "", "com": "", "": "", ".a.pl^": "", "a..pl": "",
		"127.0.0.1 localhost": "", "<DataWpisu>2026-12-22</DataWpisu>": "", "żółw.pl": "",
	} {
		d, wyjatek := zLinii(linia)
		if wyjatek {
			d = "!" + d
		}
		if d != chce {
			t.Errorf("%q: %q, powinno być %q", linia, d, chce)
		}
	}
}

func TestBlokujeIWyjatki(t *testing.T) {
	r, err := czytaj([]byte("||ads.pl^\n@@||dobre.ads.pl^\n||zle.dobre.ads.pl^\n"), 1)
	if err != nil {
		t.Fatal(err)
	}
	for d, chce := range map[string]bool{"ads.pl": true, "X.Ads.pl.": true, "dobre.ads.pl": false, "a.dobre.ads.pl": false,
		"zle.dobre.ads.pl": true, "nieads.pl": false, "pl": false, "": false} {
		if r.blokuje(d) != chce {
			t.Errorf("%s: %v", d, !chce)
		}
	}
}

func TestPobieranieZachowujeOstatniaDobra(t *testing.T) {
	tresc, status := "a.pl\nb.pl\n", 200
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		fmt.Fprint(w, tresc)
	}))
	defer s.Close()
	katalog := t.TempDir()
	f := []Filtr{{ID: "f", Listy: []Lista{{"l", "L", s.URL, 2}, {"m", "M", s.URL + "/x", 1}}}}
	x, err := Nowy(katalog, f)
	if err != nil {
		t.Fatal(err)
	}
	if x.Blokuje("f", "a.pl") || x.Blokuje("nieznany", "a.pl") {
		t.Error("pusty filtr nie może blokować")
	}
	if !x.Odswiez(context.Background()) || !x.Blokuje("f", "www.a.pl.") || x.Stan("f").Domeny != 2 {
		t.Fatalf("po pobraniu: %+v", x.Stan("f"))
	}
	for opis, zla := range map[string]string{"za mało": "a.pl\n", "błąd strony": "<html>404</html>", "blokuje google": "a.pl\nb.pl\ngoogle.com\n"} {
		dawno := time.Now().Add(-48 * time.Hour)
		for _, l := range f[0].Listy {
			os.Chtimes(x.plik(l), dawno, dawno)
		}
		tresc = zla
		if opis == "za mało" {
			f[0].Listy[1].Min = 2
		}
		if x.Odswiez(context.Background()) {
			t.Error(opis, "przyjęto złą listę")
		}
		if !x.Blokuje("f", "b.pl") || x.Blokuje("f", "google.com") {
			t.Error(opis, "zniknęła ostatnia dobra wersja")
		}
	}
	status = 500
	if x.Odswiez(context.Background()) {
		t.Error("przyjęto błąd 500")
	}
	y, _ := Nowy(katalog, f) // jak po restarcie, bez internetu
	ctx, stop := context.WithCancel(context.Background())
	stop()
	y.Pracuj(ctx)
	if !y.Blokuje("f", "a.pl") || y.Stan("f").Pobrano.IsZero() {
		t.Error("listy nie przetrwały restartu")
	}
}

func TestWszystkieListyOpisane(t *testing.T) {
	id := map[string]bool{}
	for _, f := range Wszystkie {
		for _, l := range f.Listy {
			if id[l.ID] || l.Min < 1 || !strings.HasPrefix(l.Adres, "https://") {
				t.Errorf("zła lista %+v", l)
			}
			id[l.ID] = true
		}
	}
}
