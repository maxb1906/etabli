package console

import (
	"bytes"
	"io/fs"
	"testing"

	"github.com/maxb1906/socle/v2/console/edition"
	"gopkg.in/yaml.v3"
)

// Profils du § 5 (édition Intervention, dont Incident), outils connus,
// distant désactivé, interventions guidées et Feuillet hors bilan.
func TestEdition(t *testing.T) {
	ed := Edition("test")
	want := map[string]bool{"remplacement": true, "reinstallation": true, "remise-recycle": true, "nettoyage": true, "incident": true,
		"collecte-parc": true, "preparation-reinstallation": true, "poste-standard": true, "durcissement": true, "chasse-ioc": true, "effacement": true, "migration-fichiers": true}
	files, _ := fs.Glob(ed.Profiles, "*.yaml")
	if len(files) != len(want) {
		t.Fatalf("profils : %v", files)
	}
	for _, f := range files {
		b, _ := fs.ReadFile(ed.Profiles, f)
		var p struct {
			ID    string
			Label struct{ FR, NL, EN string }
			Steps []struct{ Tool string }
		}
		if err := yaml.NewDecoder(bytes.NewReader(b)).Decode(&p); err != nil {
			t.Fatal(f, err)
		}
		if !want[p.ID] || p.Label.NL == "" {
			t.Errorf("%s : %q", f, p.ID)
		}
		for _, s := range p.Steps {
			if edition.Lookup(s.Tool) == nil {
				t.Errorf("%s : outil inconnu %s", f, s.Tool)
			}
		}
	}
	if ed.Remote || !ed.Own("scelle") || len(ed.Launchers) != 2 || len(ed.Commands) != 1 {
		t.Errorf("%+v", ed)
	}
}
