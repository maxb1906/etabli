//go:build windows && integration

package items

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/maxb1906/etabli/baluchon/internal/archive"
	"github.com/maxb1906/etabli/baluchon/internal/sys"
	"github.com/maxb1906/etabli/pkg/winutil"
)

func TestIntegrationCaptureRestoreExtraFolder(t *testing.T) {
	s := sys.New()
	u, err := s.Current()
	if err != nil || u.Profile == "" || len(u.Folders) < 6 {
		t.Fatalf("%+v %v", u, err)
	}
	extra := t.TempDir()
	os.WriteFile(filepath.Join(extra, "doc.txt"), []byte("integration"), 0o644)
	c := &Ctx{Context: context.Background(), Sys: s, User: u, Admin: winutil.IsAdmin(), Host: "CI", Opts: Options{ExtraFolders: []string{extra}}}
	ds := DetectAll(c)
	if len(ds) != len(Registry()) {
		t.Fatal("détection incomplète")
	}
	res, err := Capture(c, t.TempDir(), []string{"folders", "netdrives", "printers"}, archive.Options{Passphrase: "integration-ci"}, "Windows")
	if err != nil {
		t.Fatal(err)
	}
	r, err := Open(c, res.Archive, "integration-ci", []string{"folders"})
	if err != nil {
		t.Fatal(err)
	}
	ops := Plan(r)
	var mine *Op
	for _, op := range ops {
		if filepath.Base(op.Target) == "doc.txt" && filepath.Dir(op.Target) == extra {
			mine = op
		}
	}
	if mine == nil || !mine.Conflict {
		t.Fatalf("opération du dossier choisi absente ou sans conflit : %+v", mine)
	}
	if err := Apply(r, res.Archive, "integration-ci", []*Op{mine}); err != nil || mine.Status != OpDone {
		t.Fatal(err, mine)
	}
	if b, _ := os.ReadFile(filepath.Join(extra, "doc (Baluchon).txt")); string(b) != "integration" {
		t.Fatal("copie renommée absente")
	}
}
