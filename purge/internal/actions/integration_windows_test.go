//go:build windows && integration

package actions

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/maxb1906/etabli/purge/internal/sys"
	safety "github.com/maxb1906/socle/v2/safety/filet"
	"github.com/maxb1906/socle/v2/winutil"
)

// Crée une entrée de désinstallation orpheline dans HKCU, la fait détecter,
// supprimer puis restaurer par l'annulation.
func TestIntegrationOrphanUninstallRoundTrip(t *testing.T) {
	reg := winutil.SystemRegistry()
	key := `Software\Microsoft\Windows\CurrentVersion\Uninstall\EtabliPurgeTest`
	reg.Set(winutil.HKCU, key, winutil.SZ("DisplayName", "Etabli Purge Test"))
	reg.Set(winutil.HKCU, key, winutil.SZ("UninstallString", `C:\Inexistant\EtabliPurgeTest\unins000.exe`))
	defer reg.DeleteTree(winutil.HKCU, key)
	s := sys.New()
	out := t.TempDir()
	paths := s.Paths()
	paths.DataDir = filepath.Join(out, "data")
	j, _ := safety.NewJournal("purge", filepath.Join(out, "journal.jsonl"), filepath.Join(paths.DataDir, "history.jsonl"))
	c := &Ctx{Context: context.Background(), Reg: reg, Sys: s, Paths: paths, Now: time.Now(), Admin: winutil.IsAdmin(), Vendors: BuiltinVendors(),
		Trash: &safety.Trash{Root: filepath.Join(paths.DataDir, "Corbeille")}, Journal: j, RegDir: filepath.Join(out, "reg"), Opts: Options{Profile: ProfileStandard}}
	c.Opts.Defaults()
	p := BuildPlan(c)
	id := "generic.uninstall:HKEY_CURRENT_USER\\" + key
	Select(p, []string{id})
	if len(p.SelectedActions()) != 1 {
		t.Fatalf("entrée orpheline non détectée (%d actions)", len(p.Actions))
	}
	rep, err := Execute(c, p, true)
	if err != nil || rep.Results[0].Status != Done {
		t.Fatal(err, rep.Results)
	}
	if reg.Exists(winutil.HKCU, key) {
		t.Fatal("clé non supprimée")
	}
	for _, e := range j.Entries() {
		if e.Reversible {
			if err := Undo(c, e); err != nil {
				t.Fatal(err)
			}
		}
	}
	if !reg.Exists(winutil.HKCU, key) {
		t.Fatal("clé non restaurée par l'annulation")
	}
	if _, err := s.Tasks(); err != nil {
		t.Fatal(err)
	}
	if st, err := s.ServiceState("Spooler"); err != nil || st == "absent" {
		t.Fatal(st, err)
	}
}
