package actions

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sort"
	"time"

	"github.com/maxb1906/socle/v2/cleanup"
	safety "github.com/maxb1906/socle/v2/safety/filet"
)

// cadastreFamily exécute une sélection exportée par Cadastre (suite
// d'audit, lecture seule) : une action par règle, plus les actions
// officielles. Chaque élément est revérifié juste avant sa suppression
// (taille, date, type, numéro de fichier) ; en mode corbeille il passe par la corbeille de
// Purge (annulable), en mode définitif il est supprimé (irréversible).
type cadastreFamily struct{}

func (cadastreFamily) ID() string { return "cadastre" }

// ErrSelectionChanged signale un élément modifié depuis l'analyse.
var ErrSelectionChanged = errors.New("modifié depuis l'analyse de Cadastre")

func riskOf(r string) safety.Risk {
	switch r {
	case cleanup.RiskGreen:
		return safety.RiskLow
	case cleanup.RiskOrange:
		return safety.RiskMedium
	}
	return safety.RiskHigh
}

func (f cadastreFamily) Plan(c *Ctx) []safety.Action {
	if c.Opts.Cadastre == "" {
		return nil
	}
	sel, err := cleanup.Load(c.Opts.Cadastre)
	if err != nil {
		c.Gap("cadastre", t("Sélection Cadastre refusée : "+err.Error(), "Cadastre selection refused: "+err.Error()))
		return nil
	}
	byRule := map[string][]cleanup.Item{}
	for _, it := range sel.Items {
		byRule[it.Rule] = append(byRule[it.Rule], it)
	}
	rules := make([]string, 0, len(byRule))
	for r := range byRule {
		rules = append(rules, r)
	}
	sort.Strings(rules)
	var out []safety.Action
	for _, r := range rules {
		items := byRule[r]
		out = append(out, f.itemsAction(sel, r, items))
	}
	for _, o := range sel.Official {
		out = append(out, f.officialAction(sel, o))
	}
	return out
}

func (cadastreFamily) itemsAction(sel *cleanup.Selection, rule string, items []cleanup.Item) safety.Action {
	label := rule
	if label == "" {
		label = "manuel"
	}
	a := safety.Action{ID: "cadastre." + label + "." + sel.Volume, Kind: "cadastre.items", Category: "cadastre",
		Title: t3("Sélection Cadastre « "+label+" » ("+sel.Volume+", "+fmt.Sprint(len(items))+" élément(s))",
			"Cadastre-selectie \""+label+"\" ("+sel.Volume+", "+fmt.Sprint(len(items))+" element(en))",
			"Cadastre selection \""+label+"\" ("+sel.Volume+", "+fmt.Sprint(len(items))+" item(s))"),
		Risk: safety.RiskLow, Reversible: true, Selected: true}
	risk := cleanup.RiskGreen
	for _, it := range items {
		if it.Risk == cleanup.RiskOrange {
			risk = cleanup.RiskOrange
		}
		if !it.Dir {
			a.Size += int64(it.Alloc)
		}
		if it.System {
			a.Admin = true
		}
		kind := "move"
		if sel.Mode == "permanent" || it.Permanent {
			kind, a.Reversible = "delete", false
		}
		if len(a.Steps) < 200 {
			a.Steps = append(a.Steps, safety.Step{Kind: kind, Target: it.Path})
		}
	}
	a.Risk = riskOf(risk)
	b, _ := json.Marshal(items)
	a.Params = map[string]string{"rule": rule, "mode": sel.Mode, "items": string(b), "source": sel.Host}
	return a
}

func (cadastreFamily) officialAction(sel *cleanup.Selection, o cleanup.Official) safety.Action {
	a := safety.Action{ID: "cadastre.official." + o.Rule + "." + sel.Volume, Kind: "cadastre.official", Category: "cadastre",
		Title: o.Title, Risk: riskOf(o.Risk), Reversible: false, Admin: true, Size: int64(o.Alloc), Selected: true}
	for _, c := range o.Commands {
		if c == nil {
			a.Steps = append(a.Steps, safety.Step{Kind: "delete", Target: fmt.Sprintf("%d élément(s)", len(o.Items))})
			continue
		}
		a.Steps = append(a.Steps, safety.Step{Kind: "run", Target: joinCmd(c)})
	}
	cmds, _ := json.Marshal(o.Commands)
	items, _ := json.Marshal(o.Items)
	a.Params = map[string]string{"rule": o.Rule, "commands": string(cmds), "items": string(items), "mode": "permanent"}
	if o.RestorePoint {
		a.Params["restore_point"] = "true"
	}
	return a
}

func joinCmd(c []string) string {
	s := ""
	for i, x := range c {
		if i > 0 {
			s += " "
		}
		s += x
	}
	return s
}

// revalidate vérifie qu'un élément est toujours celui que Cadastre a vu.
func revalidate(it cleanup.Item) error {
	st, err := os.Lstat(it.Path)
	if err != nil {
		return err
	}
	switch {
	case it.Reparse != (st.Mode()&os.ModeSymlink != 0) && !it.Dir:
		return ErrSelectionChanged
	case it.Dir && !st.IsDir() && !it.Reparse:
		return ErrSelectionChanged
	case !it.Dir && !it.Reparse && (st.IsDir() || uint64(st.Size()) != it.Size || st.ModTime().Unix() != it.MTime):
		return ErrSelectionChanged
	}
	// Numéro de fichier : un fichier remplacé par un autre de même taille et
	// de même date (copie, restauration) n'est pas celui que Cadastre a vu.
	if it.FileID != 0 {
		id, err := fileID(it.Path)
		if err != nil {
			return err
		}
		if id != it.FileID {
			return ErrSelectionChanged
		}
	}
	return nil
}

// removeItems revérifie puis supprime (corbeille ou définitif) les éléments :
// fichiers et liens d'abord, dossiers vides ensuite.
func (cadastreFamily) removeItems(c *Ctx, a safety.Action, items []cleanup.Item, permanent bool) (int64, int, int) {
	var freed int64
	done, failed := 0, 0
	for _, it := range items {
		if cleanup.Forbidden(it.Path) {
			c.record(a, it.Path, safety.EntryFailed, "chemin interdit", nil, errors.New("refusé"))
			failed++
			continue
		}
		if it.Dir && !it.Reparse {
			continue
		}
		if err := revalidate(it); err != nil {
			c.record(a, it.Path, safety.EntryFailed, "revérification", nil, err)
			failed++
			continue
		}
		if permanent || it.Permanent {
			if err := os.Remove(it.Path); err != nil {
				c.record(a, it.Path, safety.EntryFailed, "", nil, err)
				failed++
				continue
			}
			c.record(a, it.Path, safety.EntryDone, "supprimé (définitif)", nil, nil)
		} else if _, err := c.trashPath(a, it.Path, "cadastre "+it.Rule, ""); err != nil {
			failed++
			continue
		}
		freed += int64(it.Alloc)
		done++
	}
	// Dossiers vides, du plus profond au moins profond (ordre de Cadastre).
	for _, it := range items {
		if !it.Dir || it.Reparse || cleanup.Forbidden(it.Path) {
			continue
		}
		if err := os.Remove(it.Path); err == nil {
			c.record(a, it.Path, safety.EntryDone, "dossier vide retiré", nil, nil)
		}
	}
	return freed, done, failed
}

func (f cadastreFamily) Apply(c *Ctx, a safety.Action) (Applied, error) {
	var items []cleanup.Item
	if err := json.Unmarshal([]byte(a.Params["items"]), &items); err != nil {
		return Applied{}, fmt.Errorf("sélection Cadastre illisible : %w", err)
	}
	switch a.Kind {
	case "cadastre.items":
		freed, done, failed := f.removeItems(c, a, items, a.Params["mode"] == "permanent")
		detail := fmt.Sprintf("%d élément(s) traités, %d écartés (modifiés ou verrouillés)", done, failed)
		if done == 0 && failed > 0 {
			return Applied{Detail: detail}, ErrSelectionChanged
		}
		return Applied{Freed: freed, Detail: detail}, nil
	case "cadastre.official":
		var cmds [][]string
		if err := json.Unmarshal([]byte(a.Params["commands"]), &cmds); err != nil {
			return Applied{}, err
		}
		var freed int64
		for _, cmd := range cmds {
			if cmd == nil {
				fr, _, _ := f.removeItems(c, a, items, true)
				freed += fr
				continue
			}
			out, err := c.Sys.Run(c, 2*time.Hour, cmd[0], cmd[1:]...)
			c.record(a, joinCmd(cmd), safety.EntryDone, fmt.Sprintf("code %d", out.Code), nil, err)
			if err != nil {
				return Applied{Freed: freed}, err
			}
		}
		return Applied{Freed: freed, Detail: "action officielle exécutée"}, nil
	}
	return Applied{}, fmt.Errorf("action inconnue : %s", a.Kind)
}

func (cadastreFamily) Undo(c *Ctx, e safety.Entry) error { return safety.UndoCommon(e, c.Reg, c.Trash) }
