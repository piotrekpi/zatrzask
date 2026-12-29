package resolver

import "testing"

func TestBlokuje(t *testing.T) {
	r := NoweReguly([]string{"x.com", "youtube.com", "zla.music.youtube.com", "remis.pl"}, []string{"music.youtube.com", "remis.pl"})
	for nazwa, chce := range map[string]bool{
		"x.com.": true, "X.CoM.": true, "api.x.com.": true, "a.b.c.x.com.": true,
		"netflix.com.": false, "x.com.pl.": false, "com.": false, ".": false, "": false,
		"youtube.com.": true, "music.youtube.com.": false, "a.music.youtube.com.": false,
		"zla.music.youtube.com.": true, "remis.pl.": false, "a.remis.pl.": false,
	} {
		if jest := r.Blokuje(nazwa); jest != chce {
			t.Errorf("Blokuje(%q) = %v, oczekiwano %v", nazwa, jest, chce)
		}
	}
	if (*Reguly)(nil).Blokuje("x.com.") {
		t.Error("brak reguł nie może niczego blokować")
	}
}

func TestNormalizujDomene(t *testing.T) {
	for wejscie, chce := range map[string]string{
		"reddit.com": "reddit.com", "  Reddit.COM. ": "reddit.com", "*.reddit.com": "reddit.com",
		"https://www.reddit.com/r/polska?x=1": "www.reddit.com", "reddit.com:443": "reddit.com",
		"żółw.pl": "xn--w-uga1v8h.pl", "allegro.com.pl": "allegro.com.pl",
	} {
		if jest, err := NormalizujDomene(wejscie); err != nil || jest != chce {
			t.Errorf("NormalizujDomene(%q) = %q, %v; oczekiwano %q", wejscie, jest, err, chce)
		}
	}
	for _, zle := range []string{"", "com", "com.pl", "localhost", "1.2.3.4", "[::1]:80", "::1", "a..pl", "a b.pl", "https://", "-a.pl"} {
		if jest, err := NormalizujDomene(zle); err == nil {
			t.Errorf("NormalizujDomene(%q) = %q, a powinien być błąd", zle, jest)
		}
	}
}
