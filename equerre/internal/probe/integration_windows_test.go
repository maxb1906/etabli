//go:build windows && integration

package probe

import (
	"context"
	"testing"
)

func TestIntegrationProbe(t *testing.T) {
	p := New()
	if p.Hostname() == "" {
		t.Fatal("hostname")
	}
	if b, _ := p.Build(); b < 17763 {
		t.Fatal("build", b)
	}
	if _, err := p.DSReg(); err != nil {
		t.Fatal(err)
	}
	svcs, err := p.Services()
	if err != nil || len(svcs) < 20 {
		t.Fatal(len(svcs), err)
	}
	apps, err := p.Apps()
	if err != nil || len(apps) == 0 {
		t.Fatal(err)
	}
	if fw, err := p.Firewall(); err != nil || len(fw) != 3 {
		t.Fatal(fw, err)
	}
	if _, err := p.LocalAdmins(); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Printers(); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Resolve(context.Background(), "localhost"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := p.Disk("C:"); err != nil {
		t.Fatal(err)
	}
	if _, err := p.WindowsLicense(); err != nil {
		t.Log("licence :", err)
	}
	if _, err := p.LastUpdate(); err != nil {
		t.Log("historique WU :", err)
	}
	t.Logf("admins/pnp/tpm/bitlocker : %v", []any{p.RebootPending()})
}
