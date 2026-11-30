package deliver

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	tl "github.com/maxb1906/etabli/console/internal/tools"
	"github.com/maxb1906/etabli/pkg/contract"
)

type fakeRunner struct{}

func fakeTools() []tl.Tool {
	var out []tl.Tool
	for _, n := range tl.Names {
		out = append(out, tl.Tool{Name: n, Present: true, Compatible: true})
	}
	return out
}

func (fakeRunner) Run(_ context.Context, r tl.Request) (int, error) {
	os.MkdirAll(r.Out, 0o700)
	res := contract.Result{Tool: r.Tool.Name, Status: contract.StatusOK, Ended: time.Now(), Summary: []contract.Text{contract.T(r.Args[0]+" ok", r.Args[0]+" ok")}}
	switch r.Tool.Name + "." + r.Args[0] {
	case "baluchon.capture":
		os.MkdirAll(r.Args[2], 0o700)
		os.WriteFile(filepath.Join(r.Args[2], "a.baluchon"), []byte("x"), 0o600)
	case "equerre.check":
		res.Data, _ = json.Marshal(map[string]any{"profil": map[string]any{"nom": "Base", "version": 1}, "verdict_texte": contract.T("CONFORME", "COMPLIANT"),
			"controles": []map[string]any{{"nom": "BitLocker", "statut": "pass"}}})
	case "baluchon.restore":
		res.Data, _ = json.Marshal(map[string]any{"archive": map[string]any{"poste": "PC-ANCIEN"}, "statistiques": map[string]int{"fait": 3},
			"operations": []map[string]any{{"statut": "manuel", "detail": contract.T("Reconnecter Chrome", "Reconnect Chrome")}}})
	}
	b, _ := json.Marshal(res)
	os.WriteFile(filepath.Join(r.Out, contract.ResultFile), b, 0o600)
	os.WriteFile(filepath.Join(r.Out, contract.ReportFile), []byte("<html></html>"), 0o600)
	return 0, nil
}
