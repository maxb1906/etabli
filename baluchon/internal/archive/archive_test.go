package archive

import (
	"bytes"
	"crypto/rand"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"filippo.io/age"
)

const pass = "correct horse battery"

var noise = func() []byte {
	b := make([]byte, 20000)
	rand.Read(b)
	return b
}()

func build(t *testing.T, p string, o Options) Summary {
	t.Helper()
	w, err := Create(p, Summary{Host: "PC-01", User: "jdupont", Created: time.Now()}, o)
	if err != nil {
		t.Fatal(err)
	}
	w.SetMethod("folders", "copie")
	big := append(bytes.Repeat([]byte("données "), 200000), noise...)
	if err := w.Add("folders", "items/folders/files/doc.txt", bytes.NewReader(big), int64(len(big)), time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := w.AddBytes("wifi", "items/wifi/data.json", []byte(`[{"nom":"Bureau","cle":"secret-wifi"}]`)); err != nil {
		t.Fatal(err)
	}
	s, err := w.Close()
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestRoundTrip(t *testing.T) {
	p := filepath.Join(t.TempDir(), "PC-01_jdupont.baluchon")
	s := build(t, p, Options{Passphrase: pass})
	if s.Files != 2 || len(s.Categories) != 2 || s.Categories[0].Method != "copie" {
		t.Fatalf("%+v", s)
	}
	raw, _ := os.ReadFile(p)
	if bytes.Contains(raw, []byte("secret-wifi")) || bytes.Contains(raw, []byte("données")) {
		t.Fatal("contenu en clair dans l'archive")
	}
	sum, err := ReadSummary(p)
	if err != nil || sum.Host != "PC-01" || sum.Files != 2 {
		t.Fatal(sum, err)
	}
	got := map[string]string{}
	idx, err := Walk(p, pass, func(e Entry) error {
		if strings.HasSuffix(e.Name, ".json") {
			b, _ := io.ReadAll(e.R)
			got[e.Name] = string(b)
		}
		return nil
	})
	if err != nil || len(idx.Files) != 2 || !strings.Contains(got["items/wifi/data.json"], "secret-wifi") {
		t.Fatal(err, got)
	}
	if _, err := Walk(p, "mauvaise phrase", func(Entry) error { return nil }); !errors.Is(err, ErrPassphrase) {
		t.Fatal(err)
	}
}

func TestTamper(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "a.baluchon")
	build(t, p, Options{Passphrase: pass})
	raw, _ := os.ReadFile(p)
	// Modification du résumé en clair (même longueur) : détectée.
	mod := bytes.Replace(raw, []byte(`"poste":"PC-01"`), []byte(`"poste":"PC-99"`), 1)
	os.WriteFile(p, mod, 0o600)
	if _, err := Walk(p, pass, func(Entry) error { return nil }); !errors.Is(err, ErrCorrupt) {
		t.Fatal("résumé modifié non détecté", err)
	}
	// Octet du flux chiffré modifié : rejeté par age.
	mod = append([]byte{}, raw...)
	mod[len(magic)+300] ^= 0xff
	os.WriteFile(p, mod, 0o600)
	if _, err := Walk(p, pass, func(Entry) error { return nil }); err == nil {
		t.Fatal("flux modifié non détecté")
	}
	// Archive tronquée.
	os.WriteFile(p, raw[:len(raw)-5], 0o600)
	if _, err := ReadSummary(p); !errors.Is(err, ErrCorrupt) {
		t.Fatal(err)
	}
}

func TestSplitAndEscrow(t *testing.T) {
	dir := t.TempDir()
	id, _ := age.GenerateX25519Identity()
	p := filepath.Join(dir, "s.baluchon")
	build(t, p, Options{Passphrase: pass, SplitSize: 4096, TeamKey: id.Recipient().String()})
	parts, err := Parts(p)
	if err != nil || len(parts) < 2 {
		t.Fatal(parts, err)
	}
	for _, q := range parts[:len(parts)-1] {
		if st, _ := os.Stat(q); st.Size() != 4096 {
			t.Fatal("taille de morceau")
		}
	}
	s, err := ReadSummary(parts[1])
	if err != nil {
		t.Fatal(err)
	}
	rec, err := RecoverPassphrase(s, id.String())
	if err != nil || rec != pass {
		t.Fatal(rec, err)
	}
	if _, err := Walk(p, rec, func(Entry) error { return nil }); err != nil {
		t.Fatal(err)
	}
	os.Remove(parts[len(parts)-1])
	if _, err := ReadSummary(p); err == nil {
		t.Fatal("morceau manquant non détecté")
	}
}

func TestValidation(t *testing.T) {
	if _, err := Create(filepath.Join(t.TempDir(), "x"), Summary{}, Options{Passphrase: "court"}); !errors.Is(err, ErrPassphrase) {
		t.Fatal("phrase courte acceptée")
	}
	for _, n := range []string{"../x", "/etc/passwd", `a\b`, "C:/x", "a/../../b", "a//b", ""} {
		if ValidName(n) {
			t.Errorf("%q accepté", n)
		}
	}
	if !ValidName("items/folders/files/{GUID}/Mes documents/a b.txt") {
		t.Fatal("nom valide refusé")
	}
	w, _ := Create(filepath.Join(t.TempDir(), "y"), Summary{}, Options{Passphrase: pass})
	if err := w.AddBytes("x", "../evasion", []byte("x")); err == nil {
		t.Fatal("traversée acceptée à l'écriture")
	}
	w.Abort()
	if _, err := Create(filepath.Join(t.TempDir(), "z"), Summary{}, Options{Passphrase: pass, TeamKey: "pas-une-cle"}); err == nil {
		t.Fatal("clé d'équipe invalide acceptée")
	}
}
