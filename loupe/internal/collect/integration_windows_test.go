//go:build windows && integration

package collect

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/maxb1906/etabli/loupe/internal/rules"
	"github.com/maxb1906/etabli/pkg/winutil"
)

func TestIntegrationDiagnose(t *testing.T) {
	env := &Env{Ctx: context.Background(), Events: winutil.SystemEvents(), Reg: winutil.SystemRegistry(), Run: winutil.ExecRunner{}, Sys: NewSystem(),
		Now: time.Now(), Admin: winutil.IsAdmin(), Days: 30, SampleMinutes: 0, TempDir: os.TempDir(), ArtefactDir: t.TempDir()}
	d, err := Diagnose(env, rules.Builtin())
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Conso.Instantane) == 0 {
		t.Fatal("aucun processus")
	}
	if d.Boot.DernierDemarrage.IsZero() {
		t.Fatal("dernier démarrage inconnu")
	}
	if _, err := NewSystem().LogonTasks(); err != nil {
		t.Fatal(err)
	}
	t.Logf("conclusions : %d, lacunes : %v", len(d.Conclusions), d.Lacunes)
}
