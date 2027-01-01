package main

import (
	"net/http/httptest"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"
)

func skrot(t *testing.T) string {
	t.Helper()
	s, err := bcrypt.GenerateFromPassword([]byte("haslo-testowe"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	return string(s)
}

func TestHaslo(t *testing.T) {
	k := konfiguracja{katalog: t.TempDir()}
	if _, err := zbuduj(k); err == nil {
		t.Error("serwer ruszył bez hasła")
	}
	if err := ustawHaslo(k, strings.NewReader("krotkie\n"), false); err == nil {
		t.Error("przyjęto za krótkie hasło")
	}
	if err := ustawHaslo(k, strings.NewReader("dłuższe hasło\n"), false); err != nil {
		t.Fatal(err)
	}
	if _, err := zbuduj(k); err != nil {
		t.Error(err)
	}
}

func TestAdresy(t *testing.T) {
	p, err := zbuduj(konfiguracja{katalog: t.TempDir(), skrotHasla: skrot(t)})
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range []struct {
		metoda, sciezka string
		status          int
	}{
		{"GET", "/zdrowie", 200},
		{"GET", "/", 303},
		{"GET", "/stan/zgaduje", 404},
		{"GET", "/stan/" + p.magazyn.Statusy()[0].Token, 200},
		{"GET", "/test/stan", 404}, // dawny wyłącznik testowy
		{"POST", "/test/wylacz/mac", 404},
	} {
		w := httptest.NewRecorder()
		p.http.ServeHTTP(w, httptest.NewRequest(x.metoda, x.sciezka, nil))
		if w.Code != x.status && !(x.status == 404 && w.Code == 405) {
			t.Errorf("%s %s: %d, oczekiwano %d", x.metoda, x.sciezka, w.Code, x.status)
		}
	}
}

func TestKonfiguracja(t *testing.T) {
	for _, p := range []struct {
		env map[string]string
		ok  bool
	}{
		{map[string]string{}, true},
		{map[string]string{"RAILWAY_ENVIRONMENT_ID": "x"}, false},
		{map[string]string{"RAILWAY_ENVIRONMENT_ID": "x", "RAILWAY_VOLUME_MOUNT_PATH": "/dane"}, true},
		{map[string]string{"TRYB_LOKALNY": "mac+siec"}, true},
		{map[string]string{"TRYB_LOKALNY": "tak"}, false},
		{map[string]string{"TRYB_LOKALNY": "mac", "PUBLICZNY_HOST": "a.pl"}, false},
		{map[string]string{"ZEWNETRZNY_DNS": "http://1.1.1.1/dns-query"}, false},
	} {
		if _, err := wczytajKonfiguracje(func(n string) string { return p.env[n] }); (err == nil) != p.ok {
			t.Errorf("%v: %v", p.env, err)
		}
	}
}
