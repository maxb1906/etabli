package profiles

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func write(t *testing.T, dir, name, body string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestInheritance(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "base.yaml", `profil: Base
version: 1
client: Socle
controles:
  - {id: a.un, seuil: 1, gravite: bloquant}
  - {id: a.deux}
  - {id: agents.service, nom: RMM, service: X}
  - {id: agents.service, nom: AV, service: Y}
`)
	p := write(t, dir, "client.yaml", `profil: Client
version: 3
herite: base.yaml
controles:
  - {id: a.un, seuil: 5}
  - {id: a.deux, desactive: true}
  - {id: agents.service, nom: AV, service: Z, gravite: info}
  - {id: b.trois, gravite: info}
`)
	prof, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if prof.Name != "Client" || prof.Version != 3 || prof.Client != "Socle" || len(prof.Chain) != 2 || prof.Signature != "absente" {
		t.Fatalf("%+v", prof)
	}
	got := map[string]Control{}
	for _, c := range prof.Controls {
		got[c.Key()] = c
	}
	if len(prof.Controls) != 4 {
		t.Fatalf("%d contrôles : %+v", len(prof.Controls), prof.Controls)
	}
	if c := got["a.un|"]; c.Params["seuil"] != 5 || c.Gravite != Bloquant {
		t.Fatalf("surcharge : %+v", c)
	}
	if c := got["agents.service|av"]; c.Params["service"] != "Z" || c.Gravite != Info {
		t.Fatalf("%+v", c)
	}
	if c := got["agents.service|rmm"]; c.Gravite != Avertissement {
		t.Fatal("gravité par défaut")
	}
	if _, ok := got["a.deux|"]; ok {
		t.Fatal("désactivé encore présent")
	}
}

func TestSignature(t *testing.T) {
	dir := t.TempDir()
	body := "profil: Signé\nversion: 1\ncontroles:\n  - {id: x}\n"
	p := write(t, dir, "s.yaml", body)
	sum := sha256.Sum256([]byte(body))
	write(t, dir, "s.yaml.sha256", hex.EncodeToString(sum[:])+"  s.yaml\n")
	prof, err := Load(p)
	if err != nil || prof.Signature != "verifiee" {
		t.Fatal(prof, err)
	}
	write(t, dir, "s.yaml", body+"  - {id: ajout}\n")
	if _, err := Load(p); !errors.Is(err, ErrBadSignature) {
		t.Fatal(err)
	}
}

func TestErrors(t *testing.T) {
	dir := t.TempDir()
	a := write(t, dir, "a.yaml", "profil: A\nherite: b.yaml\ncontroles: []\n")
	write(t, dir, "b.yaml", "profil: B\nherite: a.yaml\ncontroles: []\n")
	if _, err := Load(a); err == nil || !strings.Contains(err.Error(), "circulaire") {
		t.Fatal(err)
	}
	for _, bad := range []string{"version: 1\n", "profil: x\ncontroles:\n  - {gravite: bloquant}\n", "profil: x\ncontroles:\n  - {id: a, gravite: enorme}\n", "profil: x\ninconnu: 1\n"} {
		if _, err := Parse([]byte(bad)); err == nil {
			t.Errorf("accepté : %q", bad)
		}
	}
	if _, err := Load(filepath.Join(dir, "absent.yaml")); err == nil {
		t.Fatal("absent")
	}
}

func TestExamplesAndRoundTrip(t *testing.T) {
	for _, name := range []string{"base-entreprise", "poste-entra", "poste-hybride"} {
		p, err := Load(name)
		if err != nil {
			t.Fatal(name, err)
		}
		if len(p.Controls) < 10 {
			t.Errorf("%s : %d contrôles", name, len(p.Controls))
		}
	}
	if l := List(); len(l) != 3 || !l[0].Builtin {
		t.Fatal(l)
	}
	b, _ := Example("poste-hybride")
	f, err := Parse(b)
	if err != nil {
		t.Fatal(err)
	}
	out, err := Marshal(f)
	if err != nil {
		t.Fatal(err)
	}
	g, err := Parse(out)
	if err != nil || len(g.Controles) != len(f.Controles) || g.Controles[0].Params["regle"] == nil {
		t.Fatalf("%v\n%s", err, out)
	}
}
