package karta

import (
	"encoding/hex"
	"testing"
)

func h(s string) []byte { b, _ := hex.DecodeString(s); return b }

// Przykłady z RFC 4493, rozdział 4.
func TestCMAC(t *testing.T) {
	k := h("2b7e151628aed2a6abf7158809cf4f3c")
	m := h("6bc1bee22e409f96e93d7e117393172aae2d8a571e03ac9c9eb76fac45af8e5130c81c46a35ce411e5fbc1191a0a52eff69f2445df4f9b17ad2b417be66c3710")
	for n, chce := range map[int]string{0: "bb1d6929e95937287fa37d129b756746", 16: "070a16b46b4d4144f79bdd9dd04a287c",
		40: "dfa66747de9ae63030ca32611497c827", 64: "51f0bebf7e3b9d92fc49741779363cfe"} {
		if w := hex.EncodeToString(cmac(k, m[:n])); w != chce {
			t.Errorf("%d: %s", n, w)
		}
	}
}

// Przykład z dokumentu NXP AN12196, rozdział 3.4 (karta z kluczami fabrycznymi).
func TestPrzykladNXP(t *testing.T) {
	o, err := Sprawdz(KluczFabryczny, "EF963FF7828658A599F3041510671E88", "94EED9EE65337086")
	if err != nil || o.UID != "04DE5F1EACC040" || o.Licznik != 61 {
		t.Fatalf("%+v %v", o, err)
	}
	if p, c := Przyloz(KluczFabryczny, "04DE5F1EACC040", 61); len(p) != 32 || c != "94EED9EE65337086" {
		t.Errorf("%s %s", p, c)
	}
}

func TestZlePodpisy(t *testing.T) {
	k := NowyKlucz()
	p, c := Przyloz(k, "04112233445566", 70000)
	if o, err := Sprawdz(k, p, c); err != nil || o.Licznik != 70000 || o.UID != "04112233445566" {
		t.Fatalf("%+v %v", o, err)
	}
	p2, _ := Przyloz(k, "04112233445566", 70001)
	for _, x := range [][2]string{{p2, c}, {p, "0000000000000000"}, {p, ""}, {"", c}, {p[:30], c}, {p, c + "00"}, {"zz" + p[2:], c}} {
		if _, err := Sprawdz(k, x[0], x[1]); err == nil {
			t.Errorf("przyjęto %v", x)
		}
	}
	if _, err := Sprawdz(NowyKlucz(), p, c); err == nil {
		t.Error("przyjęto zły klucz")
	}
}
