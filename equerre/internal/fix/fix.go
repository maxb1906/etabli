// Package fix est le mode correction d'Équerre : pour les contrôles en écart
// qui ont une correction typée et réversible, les changements à appliquer
// sous garde-fou (socle/safety). L'état antérieur exact est relevé avant
// chaque changement pour « equerre undo ». Le contrôle (check) reste en
// lecture seule ; seule la commande fix écrit.
package fix

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/maxb1906/etabli/equerre/internal/checks"
	"github.com/maxb1906/etabli/equerre/internal/engine"
	"github.com/maxb1906/socle/v2/suite"
	"github.com/maxb1906/socle/v2/winutil"
)

// Svc est l'état d'un service.
type Svc struct {
	StartType string `json:"start_type"` // auto | manual | disabled
	Running   bool   `json:"running"`
}

// System est l'accès système (réel sous Windows, faux en test).
type System interface {
	Registry() winutil.Registry
	Service(name string) (Svc, error) // erreur si absent
	SetService(name string, s Svc) error
}

// Change est un changement élémentaire.
type Change struct {
	Kind    string        `json:"kind"` // reg-set | reg-delete | service
	Root    winutil.Root  `json:"root,omitempty"`
	Path    string        `json:"path,omitempty"`
	Value   winutil.Value `json:"value,omitzero"`
	Service string        `json:"service,omitempty"`
	Want    Svc           `json:"want,omitzero"`
	// KeepStart : ne pas toucher au type de démarrage.
	KeepStart bool `json:"keep_start,omitempty"`
	// KeepState : ne pas démarrer ni arrêter.
	KeepState bool `json:"keep_state,omitempty"`
}

// Describe rend le changement lisible.
func (c Change) Describe() string {
	switch c.Kind {
	case "reg-set":
		return fmt.Sprintf(`%s\%s : %s = %s`, c.Root, c.Path, c.Value.Name, c.Value.String())
	case "reg-delete":
		return fmt.Sprintf(`%s\%s : suppression de %s`, c.Root, c.Path, c.Value.Name)
	case "service":
		var p []string
		if !c.KeepStart {
			p = append(p, "démarrage "+c.Want.StartType)
		}
		if !c.KeepState {
			if c.Want.Running {
				p = append(p, "démarré")
			} else {
				p = append(p, "arrêté")
			}
		}
		return "service " + c.Service + " : " + strings.Join(p, ", ")
	}
	return c.Kind
}

// Fix est la correction d'un contrôle en écart.
type Fix struct {
	Check   string     `json:"check"` // clé du contrôle
	Title   suite.Text `json:"title"`
	Changes []Change   `json:"changes,omitempty"`
	Manual  string     `json:"manual,omitempty"`
	Warning suite.Text `json:"warning,omitzero"`
}

func t(fr, en string) suite.Text { return suite.T3(fr, en, en) }

// Failed indique un contrôle à corriger.
func Failed(r engine.CheckResult) bool {
	return (r.Statut == engine.Fail || r.Statut == engine.Warn) && r.Resultat == engine.KO
}

var fwKeys = map[string]string{"domaine": "DomainProfile", "prive": "StandardProfile", "public": "PublicProfile"}

const fwPolicy = `SYSTEM\CurrentControlSet\Services\SharedAccess\Parameters\FirewallPolicy\`
const fwGPO = `SOFTWARE\Policies\Microsoft\WindowsFirewall\`

// For construit la correction d'un contrôle (au vu de l'état actuel).
func For(s System, r engine.CheckResult) Fix {
	f := Fix{Check: r.Cle, Title: r.Titre}
	if f.Check == "" {
		f.Check = r.ID
	}
	p := engine.Params(r.Params)
	var err error
	switch r.Nom {
	case "perso.registre":
		f.Changes, err = registry(s, p)
	case "perso.service":
		f.Changes, err = service(s, p)
	case "agents.service":
		f.Changes, err = agent(s, p)
	case "securite.parefeu":
		f.Changes, err = firewall(s, p)
		f.Warning = t("Des applications qui reçoivent des connexions peuvent être bloquées.", "Applications receiving connections may be blocked.")
	default:
		err = errors.New("pas de correction automatique : voir la correction proposée dans le PV")
	}
	if err != nil {
		f.Manual, f.Changes = err.Error(), nil
	} else if len(f.Changes) == 0 {
		f.Manual = "déjà conforme au moment de la correction (relancer le contrôle)"
	}
	return f
}

func registry(s System, p engine.Params) ([]Change, error) {
	root, path, err := winutil.SplitKey(p.String("cle"))
	if err != nil {
		return nil, err
	}
	name, want := p.String("valeur"), p.String("attendu")
	cur, curErr := s.Registry().Get(root, path, name)
	switch op := p.String("operateur"); op {
	case "", "egal", "min":
		if want == "" {
			return nil, errors.New("valeur attendue absente du profil")
		}
		v := winutil.SZ(name, want)
		n, nErr := strconv.ParseUint(want, 0, 32)
		switch {
		case curErr == nil && (cur.Type == winutil.RegDWORD || cur.Type == winutil.RegQWORD):
			if nErr != nil {
				return nil, fmt.Errorf("valeur numérique attendue : %q", want)
			}
			v = winutil.Value{Name: name, Type: cur.Type, Int: n}
		case curErr == nil && cur.Type == winutil.RegExpandSZ:
			v.Type = winutil.RegExpandSZ
		case curErr == nil && cur.Type != winutil.RegSZ:
			return nil, fmt.Errorf("type de registre %v non pris en charge", cur.Type)
		case curErr != nil && nErr == nil:
			v = winutil.DWORD(name, uint32(n))
		case op == "min":
			return nil, errors.New("« min » exige une valeur numérique")
		}
		return []Change{{Kind: "reg-set", Root: root, Path: path, Value: v}}, nil
	case "absent":
		if curErr != nil {
			return nil, nil
		}
		return []Change{{Kind: "reg-delete", Root: root, Path: path, Value: winutil.Value{Name: name}}}, nil
	default:
		return nil, fmt.Errorf("opérateur %q : correction manuelle", op)
	}
}

func service(s System, p engine.Params) ([]Change, error) {
	name := p.String("service")
	cur, err := s.Service(name)
	if err != nil {
		return nil, fmt.Errorf("service %s absent : installer le logiciel qui le fournit", name)
	}
	ch := Change{Kind: "service", Service: name, Want: cur, KeepStart: true, KeepState: true}
	if st := p.String("demarrage"); st != "" && st != cur.StartType {
		ch.Want.StartType, ch.KeepStart = st, false
	}
	if e := p.String("etat"); e != "" && (e == "running") != cur.Running {
		ch.Want.Running, ch.KeepState = e == "running", false
	}
	if ch.KeepStart && ch.KeepState {
		return nil, nil
	}
	if ch.Want.Running && ch.Want.StartType == "disabled" {
		return nil, errors.New("profil incohérent : service désactivé mais attendu démarré")
	}
	return []Change{ch}, nil
}

func agent(s System, p engine.Params) ([]Change, error) {
	names := p.Strings("service")
	if a, ok := checks.Agents[p.String("agent")]; ok {
		names = append(names, a.Services...)
	}
	for _, n := range names {
		cur, err := s.Service(n)
		if err != nil {
			continue
		}
		if cur.Running {
			return nil, errors.New("agent démarré : écart de version ou de paquet, correction manuelle (réinstaller l'agent)")
		}
		ch := Change{Kind: "service", Service: n, Want: Svc{StartType: cur.StartType, Running: true}, KeepStart: true}
		if cur.StartType == "disabled" {
			ch.Want.StartType, ch.KeepStart = "auto", false
		}
		return []Change{ch}, nil
	}
	return nil, errors.New("agent absent : l'installer (Assise ou outil de déploiement)")
}

func firewall(s System, p engine.Params) ([]Change, error) {
	want := p.Strings("profils")
	if len(want) == 0 {
		want = []string{"domaine", "prive", "public"}
	}
	var out []Change
	for _, w := range want {
		k, ok := fwKeys[w]
		if !ok {
			return nil, fmt.Errorf("profil de pare-feu inconnu : %s", w)
		}
		if v, err := s.Registry().Get(winutil.HKLM, fwGPO+k, "EnableFirewall"); err == nil && v.Int == 0 {
			return nil, fmt.Errorf("pare-feu %s désactivé par une stratégie de groupe : corriger la GPO", w)
		}
		if v, err := s.Registry().Get(winutil.HKLM, fwPolicy+k, "EnableFirewall"); err == nil && v.Int == 1 {
			continue
		}
		out = append(out, Change{Kind: "reg-set", Root: winutil.HKLM, Path: fwPolicy + k, Value: winutil.DWORD("EnableFirewall", 1)})
	}
	return out, nil
}

// Prior est l'état antérieur d'un changement.
type Prior struct {
	Absent bool           `json:"absent,omitempty"`
	Value  *winutil.Value `json:"value,omitempty"`
	Svc    *Svc           `json:"service,omitempty"`
}

// Applied est un changement appliqué avec son état antérieur.
type Applied struct {
	Check  string `json:"check"`
	Change Change `json:"change"`
	Prior  Prior  `json:"prior"`
}

// Snapshot relève l'état antérieur.
func Snapshot(s System, c Change) (Prior, error) {
	if c.Kind == "service" {
		st, err := s.Service(c.Service)
		return Prior{Svc: &st}, err
	}
	v, err := s.Registry().Get(c.Root, c.Path, c.Value.Name)
	if err != nil {
		return Prior{Absent: true}, nil
	}
	return Prior{Value: &v}, nil
}

// Apply applique un changement.
func Apply(s System, c Change, p Prior) error {
	switch c.Kind {
	case "reg-set":
		if err := s.Registry().CreateKey(c.Root, c.Path); err != nil {
			return err
		}
		return s.Registry().Set(c.Root, c.Path, c.Value)
	case "reg-delete":
		if p.Absent {
			return nil
		}
		return s.Registry().DeleteValue(c.Root, c.Path, c.Value.Name)
	case "service":
		want := *p.Svc
		if !c.KeepStart {
			want.StartType = c.Want.StartType
		}
		if !c.KeepState {
			want.Running = c.Want.Running
		}
		return s.SetService(c.Service, want)
	}
	return fmt.Errorf("changement inconnu : %s", c.Kind)
}

// Revert remet l'état antérieur.
func Revert(s System, a Applied) error {
	c, p := a.Change, a.Prior
	switch c.Kind {
	case "reg-set", "reg-delete":
		if p.Absent {
			if c.Kind == "reg-delete" {
				return nil
			}
			return s.Registry().DeleteValue(c.Root, c.Path, c.Value.Name)
		}
		if p.Value == nil {
			return errors.New("état antérieur manquant")
		}
		if err := s.Registry().CreateKey(c.Root, c.Path); err != nil {
			return err
		}
		return s.Registry().Set(c.Root, c.Path, *p.Value)
	case "service":
		if p.Svc == nil {
			return errors.New("état antérieur manquant")
		}
		return s.SetService(c.Service, *p.Svc)
	}
	return fmt.Errorf("changement inconnu : %s", c.Kind)
}
