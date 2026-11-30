package checks

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/maxb1906/etabli/equerre/internal/engine"
	"github.com/maxb1906/etabli/pkg/winutil"
)

func custom() []engine.Def {
	script := def("perso.script", "personnalise", t("Script PowerShell renvoyant 0", "PowerShell script returning 0"),
		[]engine.ParamDef{
			param("commande", "string", t("commande PowerShell (doit rester en lecture seule)", "PowerShell command (must stay read-only)"), true),
			param("code_attendu", "int", t("code de sortie attendu (défaut 0)", "expected exit code (default 0)"), false),
			param("delai_s", "int", t("délai en secondes (défaut 60)", "timeout in seconds (default 60)"), false),
		},
		func(c *C, p P) R {
			cmd := p.String("commande")
			if cmd == "" {
				return missing("commande")
			}
			want := p.Int("code_attendu", 0)
			code, out, err := c.Probe.RunScript(c, cmd, time.Duration(p.Int("delai_s", 60))*time.Second)
			if err != nil {
				return fail(err, "powershell")
			}
			if len(out) > 400 {
				out = out[:400] + "…"
			}
			ev := t(out, out)
			if code != want {
				return with(ko(strconv.Itoa(want), strconv.Itoa(code), t("Voir la sortie du script", "See the script output")), ev)
			}
			return with(ok(strconv.Itoa(want), strconv.Itoa(code)), ev)
		})
	script.Timeout = 10 * time.Minute
	return []engine.Def{
		def("perso.registre", "personnalise", t("Valeur de registre", "Registry value"),
			[]engine.ParamDef{
				param("cle", "string", t("clé (HKLM\\…)", "key (HKLM\\…)"), true),
				param("valeur", "string", t("nom de la valeur (vide = défaut)", "value name (empty = default)"), false),
				param("attendu", "string", t("valeur attendue", "expected value"), false),
				param("operateur", "choice", t("egal, different, existe, absent, min", "egal, different, existe, absent, min"), false, "egal", "different", "existe", "absent", "min"),
			},
			func(c *C, p P) R {
				key := p.String("cle")
				if key == "" {
					return missing("cle")
				}
				root, path, err := winutil.SplitKey(key)
				if err != nil {
					return fail(err, "clé")
				}
				op := p.String("operateur")
				if op == "" {
					op = "egal"
				}
				want := p.String("attendu")
				v, err := c.Probe.Registry().Get(root, path, p.String("valeur"))
				exists := err == nil
				if err != nil && err != winutil.ErrNotFound {
					return fail(err, "registre")
				}
				act := "absente"
				if exists {
					act = v.String()
				}
				exp := op + " " + want
				rem := t("Appliquer la valeur attendue (GPO, Intune ou script de master)", "Apply the expected value (GPO, Intune or image script)")
				var good bool
				switch op {
				case "existe":
					good = exists
				case "absent":
					good = !exists
				case "different":
					good = !exists || !strings.EqualFold(act, want)
				case "min":
					good = exists && CompareVersions(act, want) >= 0
				default:
					good = exists && strings.EqualFold(act, want)
				}
				if good {
					return ok(exp, act)
				}
				return ko(exp, act, rem)
			}),
		def("perso.fichier", "personnalise", t("Fichier présent", "File present"),
			[]engine.ParamDef{
				param("chemin", "string", t("chemin (variables %VAR% admises)", "path (%VAR% allowed)"), true),
				param("existe", "bool", t("doit exister (défaut : oui)", "must exist (default: yes)"), false),
				param("version_min", "string", t("version minimale du fichier", "minimum file version"), false),
			},
			func(c *C, p P) R {
				path := p.String("chemin")
				if path == "" {
					return missing("chemin")
				}
				want := p.Bool("existe", true)
				has := c.Probe.FileExists(path)
				if has != want {
					return ko(fmt.Sprintf("existe=%s", yes(want)), fmt.Sprintf("existe=%s", yes(has)), t("Déployer ou supprimer le fichier selon le cahier des charges", "Deploy or remove the file as specified"))
				}
				if min := p.String("version_min"); min != "" && has {
					v, okV := c.Probe.FileVersion(path)
					if !okV {
						return undet(t("version du fichier illisible", "file version unreadable"))
					}
					if CompareVersions(v, min) < 0 {
						return ko("≥ "+min, v, t("Mettre à jour le logiciel", "Update the software"))
					}
					return ok("≥ "+min, v)
				}
				return ok(fmt.Sprintf("existe=%s", yes(want)), fmt.Sprintf("existe=%s", yes(has)))
			}),
		def("perso.service", "personnalise", t("Service dans l'état attendu", "Service in expected state"),
			[]engine.ParamDef{
				param("service", "string", t("nom du service", "service name"), true),
				param("etat", "choice", t("running ou stopped", "running or stopped"), false, "running", "stopped"),
				param("demarrage", "choice", t("auto, manual ou disabled", "auto, manual or disabled"), false, "auto", "manual", "disabled"),
			},
			func(c *C, p P) R {
				name := p.String("service")
				if name == "" {
					return missing("service")
				}
				svcs, err := c.Probe.Services()
				if err != nil {
					return fail(err, "services")
				}
				s, found := findService(svcs, name)
				exp := strings.TrimSpace(p.String("etat") + " " + p.String("demarrage"))
				if !found {
					return ko(exp, "absent", t("Installer le logiciel qui fournit ce service", "Install the software providing this service"))
				}
				act := s.State + " " + s.StartType
				if (p.String("etat") != "" && s.State != p.String("etat")) || (p.String("demarrage") != "" && s.StartType != p.String("demarrage")) {
					return ko(exp, act, t("Set-Service -Name '"+s.Name+"' -StartupType <type> ; Start-Service / Stop-Service", "Set-Service -Name '"+s.Name+"' -StartupType <type>; Start-Service / Stop-Service"))
				}
				return ok(exp, act)
			}),
		script,
	}
}
