package deliver

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/maxb1906/etabli/interventions/internal/scenario"
)

func TestDeliverables(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "iv")
	iv, err := scenario.New(dir, "remplacement", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	iv.Technician, iv.User, iv.Ticket, iv.Symptom = "Maxime", "Jean Dupont", "T-42", "Remplacement du portable"
	fr := &fakeRunner{}
	for n := iv.Next(); n != nil; n = iv.Next() {
		if err := iv.Run(context.Background(), n.ID, fakeTools(), fr, scenario.Inputs{Passphrase: "une phrase longue", Confirm: true, Host: "PC-NEUF"}); err != nil {
			t.Fatal(err)
		}
	}
	files, err := Build(iv, "fr", "1.0.0")
	if err != nil {
		t.Fatal(err)
	}
	pv, _ := os.ReadFile(files.PV)
	for _, want := range []string{"PV de remise", "CONFORME", "BitLocker", "Reconnecter Chrome", "Jean Dupont", "Signature"} {
		if !strings.Contains(string(pv), want) {
			t.Errorf("PV sans %q", want)
		}
	}
	md, _ := os.ReadFile(files.Markdown)
	if !strings.Contains(string(md), "T-42") || !strings.Contains(string(md), "Remplacement du portable") {
		t.Fatal(string(md))
	}
	idx, _ := os.ReadFile(files.Index)
	if !strings.Contains(string(idx), "report.html") || !strings.Contains(string(idx), "pv.html") {
		t.Fatal("index")
	}
	if bad, err := Verify(dir); err != nil || len(bad) != 0 {
		t.Fatal(bad, err)
	}
	os.WriteFile(files.Ticket, []byte("modifié"), 0o600)
	if bad, _ := Verify(dir); len(bad) != 1 || bad[0] != "ticket.html" {
		t.Fatal(bad)
	}
	os.WriteFile(files.Manifest, []byte("{}"), 0o600)
	if bad, _ := Verify(dir); len(bad) != 1 || bad[0] != "manifest.json" {
		t.Fatal(bad)
	}
	en, _ := Ticket(iv, "en")
	if b, _ := en.HTML(); !strings.Contains(string(b), "Ticket sheet") {
		t.Fatal("anglais")
	}
}
