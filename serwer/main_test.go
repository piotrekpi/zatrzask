package main

import (
	"net/http/httptest"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"
)

const kod = "bardzo-dlugi-kod-testowy"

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

func TestTrybTestowy(t *testing.T) {
	zapytaj := func(k konfiguracja, metoda, sciezka, naglowek string) (int, string) {
		p, err := zbuduj(k)
		if err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest(metoda, sciezka, nil)
		r.Header.Set("Authorization", naglowek)
		w := httptest.NewRecorder()
		p.http.ServeHTTP(w, r)
		return w.Code, w.Body.String()
	}
	bez := konfiguracja{katalog: t.TempDir(), skrotHasla: skrot(t)}
	z := konfiguracja{katalog: t.TempDir(), skrotHasla: skrot(t), kodTestowy: kod, host: "a.example.app"}
	for _, p := range []struct {
		k                         konfiguracja
		metoda, sciezka, naglowek string
		status                    int
	}{
		{bez, "GET", "/zdrowie", "", 200},
		{bez, "GET", "/", "", 303},
		{bez, "GET", "/test/stan", "Bearer ", 404},
		{bez, "POST", "/test/wylacz/mac", "Bearer ", 404},
		{z, "GET", "/test/stan", "", 404},
		{z, "GET", "/test/stan", "Bearer zly", 404},
		{z, "POST", "/test/wylacz/mac", "Bearer zly", 404},
		{z, "GET", "/test/stan", "Bearer " + kod, 200},
		{z, "POST", "/test/wlacz/mac/nauka", "Bearer " + kod, 200},
		{z, "POST", "/test/wlacz/mac/noc", "Bearer " + kod, 409},
		{z, "POST", "/test/wylacz/mac", "Bearer " + kod, 200},
		{z, "GET", "/stan/zgaduje", "", 404},
		{z, "POST", "/test/wylacz/inne", "Bearer " + kod, 400},
	} {
		if status, _ := zapytaj(p.k, p.metoda, p.sciezka, p.naglowek); status != p.status {
			t.Errorf("%s %s %q: %d, oczekiwano %d", p.metoda, p.sciezka, p.naglowek, status, p.status)
		}
	}
	if _, tresc := zapytaj(z, "GET", "/test/stan", "Bearer "+kod); !strings.Contains(tresc, "telefon wylaczona https://a.example.app/dns/") {
		t.Errorf("stan: %q", tresc)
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
		{map[string]string{"TRYB_TESTOWY": "krotki"}, false},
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
