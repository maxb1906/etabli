package actions

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/maxb1906/socle/v2/cleanup"
)

func TestCadastreSelection(t *testing.T) {
	c, _, _ := setup(t)
	dir := t.TempDir()
	keep := filepath.Join(dir, "change.tmp")
	gone := filepath.Join(dir, "a.tmp")
	perm := filepath.Join(dir, "b.log")
	for _, p := range []string{keep, gone, perm} {
		if err := os.WriteFile(p, []byte("12345"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	item := func(p, rule string) cleanup.Item {
		st, _ := os.Lstat(p)
		return cleanup.Item{Path: p, Rule: rule, Risk: cleanup.RiskGreen, Size: uint64(st.Size()), Alloc: 4096, MTime: st.ModTime().Unix()}
	}
	sel := &cleanup.Selection{Format: cleanup.Format, Tool: "cadastre", Host: "PC", Created: time.Now(), Volume: "T:", Mode: "recycle",
		Items: []cleanup.Item{item(keep, "temp"), item(gone, "temp"), item(perm, "logs")}}
	sel.Items[2].Permanent = true
	f := filepath.Join(dir, "sel.json")
	if err := sel.Save(f); err != nil {
		t.Fatal(err)
	}
	// Modifié après l'analyse : jamais supprimé.
	if err := os.WriteFile(keep, []byte("123456789"), 0o644); err != nil {
		t.Fatal(err)
	}
	c.Opts.Cadastre = f
	p := BuildPlan(c)
	Select(p, []string{"cadastre.*"})
	sel2 := p.SelectedActions()
	if len(sel2) != 2 {
		t.Fatalf("actions : %+v", sel2)
	}
	rep, err := Execute(c, p, true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(keep); err != nil {
		t.Error("fichier modifié supprimé !")
	}
	if _, err := os.Stat(gone); !os.IsNotExist(err) {
		t.Error("a.tmp non déplacé dans la corbeille")
	}
	if _, err := os.Stat(perm); !os.IsNotExist(err) {
		t.Error("b.log (définitif) non supprimé")
	}
	if items, _ := c.Trash.List(); len(items) != 1 {
		t.Errorf("corbeille : %d élément(s)", len(items))
	}
	var freed int64
	for _, r := range rep.Results {
		freed += r.Freed
	}
	if freed != 8192 {
		t.Errorf("libéré %d", freed)
	}
}

func TestCadastreSelectionRefused(t *testing.T) {
	c, _, _ := setup(t)
	f := filepath.Join(t.TempDir(), "sel.json")
	bad := &cleanup.Selection{Format: cleanup.Format, Items: []cleanup.Item{{Path: `C:\Windows\System32\x.dll`, Risk: cleanup.RiskGreen}}}
	if err := bad.Save(f); err != nil {
		t.Fatal(err)
	}
	c.Opts.Cadastre = f
	p := BuildPlan(c)
	for _, a := range p.Actions {
		if a.Category == "cadastre" {
			t.Fatal("sélection dangereuse importée")
		}
	}
	if len(c.Gaps()) == 0 {
		t.Error("refus non signalé")
	}
}

// Un fichier remplacé (même taille, même date) n'est pas celui vu par Cadastre.
func TestRevalidateFileID(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "x.tmp")
	if err := os.WriteFile(p, []byte("abc"), 0o644); err != nil {
		t.Fatal(err)
	}
	st, _ := os.Lstat(p)
	id, err := fileID(p)
	if err != nil || id == 0 {
		t.Fatalf("fileID : %d %v", id, err)
	}
	it := cleanup.Item{Path: p, Risk: cleanup.RiskGreen, Size: uint64(st.Size()), MTime: st.ModTime().Unix(), FileID: id}
	if err := revalidate(it); err != nil {
		t.Fatalf("élément intact refusé : %v", err)
	}
	// Remplacement : autre fichier, renommé à la place, même taille et date.
	tmp := filepath.Join(dir, "y.tmp")
	if err := os.WriteFile(tmp, []byte("xyz"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(tmp, st.ModTime(), st.ModTime()); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(tmp, p); err != nil {
		t.Fatal(err)
	}
	if err := revalidate(it); err != ErrSelectionChanged { //nolint:errorlint // sentinelle renvoyée telle quelle
		t.Fatalf("fichier remplacé accepté : %v", err)
	}
}
