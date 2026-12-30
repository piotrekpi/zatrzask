package main

import (
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"fmt"
	"net/http"

	"github.com/piotrekpi/zatrzask/serwer/blokada"
)

// Wyłącznik testowy na etapy 1-3. Działa tylko z ustawioną zmienną TRYB_TESTOWY.
// Do usunięcia po etapie 4, gdy blokadę wyłącza karta NFC.
func dodajTestowe(mux *http.ServeMux, m *blokada.Magazyn, kod, adres string) {
	oczekiwany := sha256.Sum256([]byte("Bearer " + kod))
	chronione := func(f http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			podany := sha256.Sum256([]byte(r.Header.Get("Authorization")))
			if subtle.ConstantTimeCompare(oczekiwany[:], podany[:]) != 1 {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			f(w, r)
		}
	}
	wynik := func(w http.ResponseWriter, err error) {
		switch {
		case err == nil:
			fmt.Fprintln(w, "OK")
		case errors.Is(err, blokada.ErrJuzZablokowane):
			http.Error(w, err.Error(), http.StatusConflict)
		case errors.Is(err, blokada.ErrNieznaneUrzadzenie), errors.Is(err, blokada.ErrNieznanyProfil):
			http.Error(w, err.Error(), http.StatusBadRequest)
		default:
			http.Error(w, "nie udało się zapisać stanu", http.StatusInternalServerError)
		}
	}
	// Każda linia: urządzenie, stan, tajny adres DoH.
	mux.HandleFunc("GET /test/stan", chronione(func(w http.ResponseWriter, _ *http.Request) {
		for _, u := range m.Statusy() {
			stan := "wylaczona"
			if u.Blokada != nil {
				stan = "wlaczona"
			}
			fmt.Fprintf(w, "%s %s %s/dns/%s\n", u.ID, stan, adres, u.Token)
		}
	}))
	mux.HandleFunc("POST /test/wlacz/{urzadzenie}/{profil}", chronione(func(w http.ResponseWriter, r *http.Request) {
		wynik(w, m.Wlacz(blokada.Wybor{Urzadzenie: r.PathValue("urzadzenie"), Profil: r.PathValue("profil")}))
	}))
	mux.HandleFunc("POST /test/wylacz/{urzadzenie}", chronione(func(w http.ResponseWriter, r *http.Request) {
		wynik(w, m.Wylacz(r.PathValue("urzadzenie")))
	}))
}
