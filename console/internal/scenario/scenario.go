// Package scenario décrit les scénarios en un clic de la console Établi,
// l'état d'une intervention (intervention.json dans le dossier, pour la
// reprendre sur un autre poste ou après redémarrage) et l'exécution de
// chaque étape.
package scenario

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/maxb1906/etabli/pkg/contract"
)

// Kinds d'étape.
const (
	StepTool   = "outil"
	StepManual = "manuel"
)

// Def décrit une étape type.
type Def struct {
	ID      string        `json:"id"`
	Kind    string        `json:"type"`
	Tool    string        `json:"outil,omitempty"`
	Action  string        `json:"action,omitempty"` // capture, restore, check, diagnose, compare, plan, apply, proposals
	Machine string        `json:"poste"`            // ancien | nouveau | poste
	Title   contract.Text `json:"titre"`
	// Inputs nécessaires : passphrase, profile, confirm, archive.
	Inputs []string `json:"saisies,omitempty"`
}

// Scenario est un enchaînement d'étapes.
type Scenario struct {
	ID           string        `json:"id"`
	Title        contract.Text `json:"titre"`
	Desc         contract.Text `json:"description"`
	Steps        []Def         `json:"etapes"`
	Deliverables []string      `json:"livrables"` // ticket, pv
}

var t = contract.T

// All renvoie les cinq scénarios du cadrage.
func All() []Scenario {
	return []Scenario{
		{ID: "remplacement", Title: t("Remplacement de poste", "Computer replacement"),
			Desc: t("Ancien PC : capture Baluchon → nouveau PC : Équerre → restauration Baluchon → Équerre final → PV de remise", "Old PC: Baluchon capture → new PC: Équerre → Baluchon restore → final Équerre → handover report"),
			Steps: []Def{
				{ID: "capture", Kind: StepTool, Tool: "baluchon", Action: "capture", Machine: "ancien", Title: t("Capturer le profil (ancien poste)", "Capture the profile (old computer)"), Inputs: []string{"passphrase"}},
				{ID: "controle", Kind: StepTool, Tool: "equerre", Action: "check", Machine: "nouveau", Title: t("Vérifier le nouveau poste", "Check the new computer"), Inputs: []string{"profile"}},
				{ID: "restauration", Kind: StepTool, Tool: "baluchon", Action: "restore", Machine: "nouveau", Title: t("Restaurer le profil (nouveau poste)", "Restore the profile (new computer)"), Inputs: []string{"passphrase", "confirm"}},
				{ID: "controle_final", Kind: StepTool, Tool: "equerre", Action: "check", Machine: "nouveau", Title: t("Vérification finale", "Final check"), Inputs: []string{"profile"}},
			}, Deliverables: []string{"pv", "ticket"}},
		{ID: "poste_lent", Title: t("Poste lent / instable", "Slow / unstable computer"),
			Desc: t("Loupe → actions Purge proposées → redémarrage → Loupe de contrôle et comparaison", "Loupe → suggested Purge actions → restart → control Loupe and comparison"),
			Steps: []Def{
				{ID: "diagnostic", Kind: StepTool, Tool: "loupe", Action: "diagnose", Machine: "poste", Title: t("Diagnostic Loupe", "Loupe diagnosis")},
				{ID: "propositions", Kind: StepTool, Tool: "purge", Action: "proposals", Machine: "poste", Title: t("Simulation des actions Purge proposées par Loupe", "Simulation of Purge actions suggested by Loupe")},
				{ID: "nettoyage", Kind: StepTool, Tool: "purge", Action: "apply", Machine: "poste", Title: t("Exécuter les actions Purge confirmées", "Execute the confirmed Purge actions"), Inputs: []string{"confirm"}},
				{ID: "redemarrage", Kind: StepManual, Machine: "poste", Title: t("Redémarrer le poste, puis rouvrir l'intervention", "Restart the computer, then reopen the intervention")},
				{ID: "diagnostic_controle", Kind: StepTool, Tool: "loupe", Action: "diagnose", Machine: "poste", Title: t("Loupe de contrôle", "Control Loupe")},
				{ID: "comparaison", Kind: StepTool, Tool: "loupe", Action: "compare", Machine: "poste", Title: t("Comparaison avant / après", "Before / after comparison")},
			}, Deliverables: []string{"ticket"}},
		{ID: "reinstallation", Title: t("Réinstallation", "Reinstallation"),
			Desc: t("Capture Baluchon → réinstallation (hors outil) → Équerre → restauration Baluchon", "Baluchon capture → reinstallation (outside the suite) → Équerre → Baluchon restore"),
			Steps: []Def{
				{ID: "capture", Kind: StepTool, Tool: "baluchon", Action: "capture", Machine: "poste", Title: t("Capturer le profil", "Capture the profile"), Inputs: []string{"passphrase"}},
				{ID: "reinstallation", Kind: StepManual, Machine: "poste", Title: t("Réinstaller Windows (hors outil), puis rouvrir l'intervention depuis la clé", "Reinstall Windows (outside the suite), then reopen the intervention from the key")},
				{ID: "controle", Kind: StepTool, Tool: "equerre", Action: "check", Machine: "poste", Title: t("Vérifier le poste réinstallé", "Check the reinstalled computer"), Inputs: []string{"profile"}},
				{ID: "restauration", Kind: StepTool, Tool: "baluchon", Action: "restore", Machine: "poste", Title: t("Restaurer le profil", "Restore the profile"), Inputs: []string{"passphrase", "confirm"}},
			}, Deliverables: []string{"pv", "ticket"}},
		{ID: "recyclage", Title: t("Remise d'un poste recyclé", "Handing over a recycled computer"),
			Desc: t("Purge (profils et résidus de l'ancien utilisateur) → Équerre → PV", "Purge (previous user's profiles and leftovers) → Équerre → handover report"),
			Steps: []Def{
				{ID: "plan", Kind: StepTool, Tool: "purge", Action: "plan", Machine: "poste", Title: t("Simulation Purge « poste recyclé »", "Purge \"recycled computer\" simulation")},
				{ID: "nettoyage", Kind: StepTool, Tool: "purge", Action: "apply", Machine: "poste", Title: t("Exécuter le nettoyage confirmé", "Execute the confirmed clean-up"), Inputs: []string{"confirm"}},
				{ID: "controle", Kind: StepTool, Tool: "equerre", Action: "check", Machine: "poste", Title: t("Vérifier le poste", "Check the computer"), Inputs: []string{"profile"}},
			}, Deliverables: []string{"pv", "ticket"}},
		{ID: "ticket_recurrent", Title: t("Ticket récurrent", "Recurring ticket"),
			Desc: t("Loupe + Purge en simulation → fiche ticket jointe au helpdesk", "Loupe + Purge simulation → ticket sheet for the helpdesk"),
			Steps: []Def{
				{ID: "diagnostic", Kind: StepTool, Tool: "loupe", Action: "diagnose", Machine: "poste", Title: t("Diagnostic Loupe", "Loupe diagnosis")},
				{ID: "propositions", Kind: StepTool, Tool: "purge", Action: "proposals", Machine: "poste", Title: t("Simulation Purge (actions proposées)", "Purge simulation (suggested actions)")},
			}, Deliverables: []string{"ticket"}},
	}
}

// Find renvoie un scénario.
func Find(id string) (Scenario, bool) {
	for _, s := range All() {
		if s.ID == id {
			return s, true
		}
	}
	return Scenario{}, false
}

// Statuts d'étape.
const (
	Todo    = "a_faire"
	Done    = "fait"
	Failed  = "echec"
	Skipped = "ignore"
)

// Step est l'état d'une étape.
type Step struct {
	Def
	Status   string          `json:"statut"`
	Out      string          `json:"sortie,omitempty"` // relatif au dossier
	Host     string          `json:"poste_execution,omitempty"`
	ExitCode int             `json:"code"`
	Started  time.Time       `json:"debut,omitzero"`
	Ended    time.Time       `json:"fin,omitzero"`
	Summary  []contract.Text `json:"resume,omitempty"`
	Error    string          `json:"erreur,omitempty"`
}

// Intervention est l'état sauvegardé dans le dossier d'intervention.
type Intervention struct {
	Format     string        `json:"format"`
	ID         string        `json:"id"`
	Scenario   string        `json:"scenario"`
	Title      contract.Text `json:"titre"`
	Created    time.Time     `json:"cree"`
	Technician string        `json:"technicien"`
	User       string        `json:"utilisateur"`
	Ticket     string        `json:"ticket"`
	Symptom    string        `json:"symptome"`
	Profile    string        `json:"profil_equerre"`
	Steps      []Step        `json:"etapes"`
	Notes      []string      `json:"notes,omitempty"`
	Dir        string        `json:"dossier"`
}

// StateFile est le nom du fichier d'état.
const StateFile = "intervention.json"

// New crée une intervention dans dir.
func New(dir, scenarioID string, now time.Time) (*Intervention, error) {
	s, ok := Find(scenarioID)
	if !ok {
		return nil, fmt.Errorf("scénario inconnu : %s", scenarioID)
	}
	if _, err := os.Stat(filepath.Join(dir, StateFile)); err == nil {
		return nil, fmt.Errorf("une intervention existe déjà dans %s", dir)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	iv := &Intervention{Format: "etabli-intervention/1", ID: now.Format("20060102-150405"), Scenario: s.ID, Title: s.Title, Created: now, Dir: dir, Profile: "base-entreprise"}
	for _, d := range s.Steps {
		iv.Steps = append(iv.Steps, Step{Def: d, Status: Todo})
	}
	return iv, iv.Save()
}

// Load relit une intervention.
func Load(dir string) (*Intervention, error) {
	b, err := os.ReadFile(filepath.Join(dir, StateFile))
	if err != nil {
		return nil, err
	}
	var iv Intervention
	if err := json.Unmarshal(b, &iv); err != nil {
		return nil, err
	}
	iv.Dir = dir
	return &iv, nil
}

// Save écrit l'état (écriture atomique).
func (iv *Intervention) Save() error {
	b, err := json.MarshalIndent(iv, "", "  ")
	if err != nil {
		return err
	}
	tmp := filepath.Join(iv.Dir, StateFile+".tmp")
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(iv.Dir, StateFile))
}

// Step renvoie une étape par identifiant.
func (iv *Intervention) Step(id string) *Step {
	for i := range iv.Steps {
		if iv.Steps[i].ID == id {
			return &iv.Steps[i]
		}
	}
	return nil
}

// Next renvoie la première étape non faite.
func (iv *Intervention) Next() *Step {
	for i := range iv.Steps {
		if iv.Steps[i].Status == Todo || iv.Steps[i].Status == Failed {
			return &iv.Steps[i]
		}
	}
	return nil
}

// Path renvoie un chemin absolu dans le dossier.
func (iv *Intervention) Path(rel ...string) string {
	return filepath.Join(append([]string{iv.Dir}, rel...)...)
}

// LastDone renvoie la dernière étape faite d'un outil et d'une action.
func (iv *Intervention) LastDone(tool, action string) *Step {
	var found *Step
	for i := range iv.Steps {
		s := &iv.Steps[i]
		if s.Tool == tool && (action == "" || s.Action == action) && s.Status == Done && s.Out != "" {
			found = s
		}
	}
	return found
}

// FirstDone renvoie la première étape faite d'un outil et d'une action.
func (iv *Intervention) FirstDone(tool, action string) *Step {
	for i := range iv.Steps {
		s := &iv.Steps[i]
		if s.Tool == tool && (action == "" || s.Action == action) && s.Status == Done && s.Out != "" {
			return s
		}
	}
	return nil
}
