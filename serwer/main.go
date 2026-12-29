// Zatrzask: resolver DNS-over-HTTPS, który blokuje wybrane domeny.
package main

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/piotrekpi/zatrzask/serwer/blokada"
	"github.com/piotrekpi/zatrzask/serwer/resolver"
)

//go:embed uslugi.json
var plikUslug []byte

type konfiguracja struct {
	port       string
	katalog    string
	host       string // np. zatrzask.up.railway.app; pusty przy pracy lokalnej
	zewnetrzne []string
	kodTestowy string
}

func wczytajKonfiguracje(env func(string) string) (konfiguracja, error) {
	pierwsza := func(wartosci ...string) string {
		for _, w := range wartosci {
			if w != "" {
				return w
			}
		}
		return ""
	}
	k := konfiguracja{
		port:       pierwsza(env("PORT"), "8080"),
		katalog:    pierwsza(env("KATALOG_DANYCH"), env("RAILWAY_VOLUME_MOUNT_PATH"), "dane"),
		host:       strings.ToLower(pierwsza(env("PUBLICZNY_HOST"), env("RAILWAY_PUBLIC_DOMAIN"))),
		zewnetrzne: strings.Fields(pierwsza(env("ZEWNETRZNY_DNS"), "https://cloudflare-dns.com/dns-query https://dns.google/dns-query")),
		kodTestowy: env("TRYB_TESTOWY"),
	}
	if env("RAILWAY_ENVIRONMENT_ID") != "" && env("RAILWAY_VOLUME_MOUNT_PATH") == "" {
		return k, errors.New("brak dysku (volume): każde wdrożenie kasowałoby stan blokady")
	}
	if k.kodTestowy != "" && len(k.kodTestowy) < 20 {
		return k, errors.New("TRYB_TESTOWY musi mieć co najmniej 20 znaków")
	}
	for _, z := range k.zewnetrzne {
		if !strings.HasPrefix(z, "https://") {
			return k, errors.New("ZEWNETRZNY_DNS: adresy muszą zaczynać się od https://")
		}
	}
	return k, nil
}

func nowySerwer(k konfiguracja) (http.Handler, error) {
	uslugi, err := blokada.WczytajUslugi(plikUslug)
	if err != nil {
		return nil, err
	}
	m, err := blokada.Otworz(k.katalog, uslugi, k.host)
	if err != nil {
		return nil, err
	}
	mux := http.NewServeMux()
	mux.Handle("/dns/{token}", &resolver.DoH{
		Znajdz: m.Znajdz, Obserwowane: m.Obserwowane, Zewnetrzny: resolver.NowyZewnetrzny(k.zewnetrzne),
	})
	mux.HandleFunc("GET /zdrowie", func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, "OK\n") })
	if k.kodTestowy != "" {
		slog.Warn("TRYB_TESTOWY jest włączony: blokadę można wyłączyć bez karty")
		adres := "http://localhost:" + k.port
		if k.host != "" {
			adres = "https://" + k.host
		}
		dodajTestowe(mux, m, k.kodTestowy, adres)
	}
	return mux, nil
}

func uruchom() error {
	k, err := wczytajKonfiguracje(os.Getenv)
	if err != nil {
		return err
	}
	h, err := nowySerwer(k)
	if err != nil {
		return err
	}
	serwer := &http.Server{
		Addr: ":" + k.port, Handler: h,
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second,
		WriteTimeout: 15 * time.Second, IdleTimeout: 2 * time.Minute, MaxHeaderBytes: 16 << 10,
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	blad := make(chan error, 1)
	go func() { blad <- serwer.ListenAndServe() }()
	slog.Info("serwer działa", "port", k.port)
	select {
	case err := <-blad:
		return err
	case <-ctx.Done():
	}
	ctx, anuluj := context.WithTimeout(context.Background(), 8*time.Second)
	defer anuluj()
	return serwer.Shutdown(ctx)
}

func main() {
	if err := uruchom(); err != nil {
		fmt.Fprintln(os.Stderr, "Błąd:", err)
		os.Exit(1)
	}
}
