package main

import (
	"net/http/httptest"
	"strings"
	"testing"
)

const kod = "bardzo-dlugi-kod-testowy"

func TestTrybTestowy(t *testing.T) {
	zapytaj := func(k konfiguracja, metoda, sciezka, naglowek string) (int, string) {
		h, err := nowySerwer(k)
		if err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest(metoda, sciezka, nil)
		r.Header.Set("Authorization", naglowek)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code, w.Body.String()
	}
	bez := konfiguracja{katalog: t.TempDir()}
	z := konfiguracja{katalog: t.TempDir(), kodTestowy: kod, host: "a.example.app"}
	for _, p := range []struct {
		k                         konfiguracja
		metoda, sciezka, naglowek string
		status                    int
	}{
		{bez, "GET", "/zdrowie", "", 200},
		{bez, "GET", "/", "", 404},
		{bez, "GET", "/test/stan", "Bearer ", 404},
		{bez, "POST", "/test/wylacz/mac", "Bearer ", 404},
		{z, "GET", "/test/stan", "", 404},
		{z, "GET", "/test/stan", "Bearer zly", 404},
		{z, "POST", "/test/wylacz/mac", "Bearer zly", 404},
		{z, "GET", "/test/stan", "Bearer " + kod, 200},
		{z, "POST", "/test/wlacz/mac/nauka", "Bearer " + kod, 200},
		{z, "POST", "/test/wlacz/mac/noc", "Bearer " + kod, 409},
		{z, "POST", "/test/wylacz/mac", "Bearer " + kod, 200},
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
		{map[string]string{"ZEWNETRZNY_DNS": "http://1.1.1.1/dns-query"}, false},
	} {
		if _, err := wczytajKonfiguracje(func(n string) string { return p.env[n] }); (err == nil) != p.ok {
			t.Errorf("%v: %v", p.env, err)
		}
	}
}
