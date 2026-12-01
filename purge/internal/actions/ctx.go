// Package actions contient le catalogue d'actions de Purge (profils,
// résidus, caches), leur détection et simulation (plan), leur exécution
// journalisée avec filet (export .reg, corbeille, renommage réversible) et
// leur annulation.
package actions

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/maxb1906/etabli/purge/internal/sys"
	safety "github.com/maxb1906/socle/v2/safety/filet"
	"github.com/maxb1906/socle/v2/suite"
	"github.com/maxb1906/socle/v2/winutil"
)

// Profils de sélection.
const (
	ProfilePrudent  = "prudent"
	ProfileStandard = "standard"
	ProfileRecycle  = "poste-recycle"
)

// Options de détection et d'exécution.
type Options struct {
	Profile      string
	InactiveDays int      // seuil d'inactivité des profils (90)
	TempDays     int      // âge des fichiers temporaires supprimés (7)
	WERDays      int      // âge des rapports WER supprimés (30)
	Exclude      []string // comptes ou dossiers de profil exclus
	NoTrash      bool     // suppression directe des profils (Win32_UserProfile.Delete)
	Cadastre     string   // sélection exportée par Cadastre (socle/cleanup) à importer
}

// Defaults complète les options.
func (o *Options) Defaults() {
	if o.Profile == "" {
		o.Profile = ProfileStandard
	}
	if o.InactiveDays <= 0 {
		o.InactiveDays = 90
	}
	if o.TempDays <= 0 {
		o.TempDays = 7
	}
	if o.WERDays <= 0 {
		o.WERDays = 30
	}
}

// Ctx est le contexte de détection, d'exécution ou d'annulation.
type Ctx struct {
	context.Context
	Reg     winutil.Registry
	Sys     sys.System
	Paths   sys.Paths
	Opts    Options
	Now     time.Time
	Admin   bool
	Trash   *safety.Trash
	Journal *safety.Journal
	RegDir  string // artefacts/reg du dossier de sortie
	Vendors []Vendor
	Logf    func(format string, a ...any)

	gaps []suite.Gap
}

// Gap enregistre une lacune de détection.
func (c *Ctx) Gap(reason string, impact suite.Text) {
	c.gaps = append(c.gaps, suite.Gap{Reason: reason, Impact: impact})
}

// Gaps renvoie les lacunes enregistrées.
func (c *Ctx) Gaps() []suite.Gap { return c.gaps }

func (c *Ctx) logf(format string, a ...any) {
	if c.Logf != nil {
		c.Logf(format, a...)
	}
}

// Applied est le résultat de l'exécution d'une action.
type Applied struct {
	Freed    int64
	Reboot   bool
	Detail   string
	Warnings []string
}

// Family est une famille d'actions.
type Family interface {
	ID() string
	Plan(c *Ctx) []safety.Action
	Apply(c *Ctx, a safety.Action) (Applied, error)
	Undo(c *Ctx, e safety.Entry) error
}

// Families renvoie toutes les familles, dans l'ordre d'exécution.
func Families() []Family {
	return []Family{residuesFamily{}, profilesFamily{}, genericFamily{}, cachesFamily{}, cadastreFamily{}}
}

func familyOf(kind string) Family {
	id, _, _ := strings.Cut(kind, ".")
	for _, f := range Families() {
		if f.ID() == id {
			return f
		}
	}
	return nil
}

var t = suite.T

var t3 = suite.T3

// record écrit une entrée de journal.
func (c *Ctx) record(a safety.Action, target, status, detail string, undo *safety.UndoInfo, err error) {
	if c.Journal == nil {
		return
	}
	e := safety.Entry{Action: a.Kind, Target: target, Status: status, Detail: detail, Reversible: undo != nil, Undo: undo}
	if err != nil {
		e.Error = err.Error()
		e.Status = safety.EntryFailed
		e.Reversible, e.Undo = false, nil
	}
	if _, werr := c.Journal.Record(e); werr != nil {
		c.logf("journal : %v", werr)
	}
}

var unsafeName = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

// exportKeys exporte des clés dans artefacts/reg et renvoie le fichier.
func (c *Ctx) exportKeys(label string, keys ...safety.KeyRef) (string, error) {
	var present []safety.KeyRef
	for _, k := range keys {
		if c.Reg.Exists(k.Root, k.Path) {
			present = append(present, k)
		}
	}
	if len(present) == 0 {
		return "", winutil.ErrNotFound
	}
	data, err := safety.ExportRegKeys(c.Reg, present...)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(c.RegDir, 0o700); err != nil {
		return "", err
	}
	name := fmt.Sprintf("%s_%s.reg", time.Now().Format("150405.000"), strings.Trim(unsafeName.ReplaceAllString(label, "_"), "_"))
	if len(name) > 120 {
		name = name[:120] + ".reg"
	}
	p := filepath.Join(c.RegDir, name)
	return p, os.WriteFile(p, data, 0o600)
}

// deleteKeys exporte puis supprime des clés (réversible par réimport).
func (c *Ctx) deleteKeys(a safety.Action, label string, keys ...safety.KeyRef) error {
	file, err := c.exportKeys(label, keys...)
	if err != nil {
		if err == winutil.ErrNotFound {
			return nil
		}
		c.record(a, keys[0].String(), safety.EntryFailed, "export .reg", nil, err)
		return err
	}
	for _, k := range keys {
		if !c.Reg.Exists(k.Root, k.Path) {
			continue
		}
		if err := c.Reg.DeleteTree(k.Root, k.Path); err != nil {
			c.record(a, k.String(), safety.EntryFailed, "", nil, err)
			return err
		}
		c.record(a, k.String(), safety.EntryDone, "clé supprimée (export : "+filepath.Base(file)+")",
			&safety.UndoInfo{Kind: "reg", Data: map[string]string{"file": file}}, nil)
	}
	return nil
}

// trashPath déplace un dossier ou fichier dans la corbeille (réversible).
func (c *Ctx) trashPath(a safety.Action, path, label, regFile string) (int64, error) {
	it, err := c.Trash.Put(path, label)
	if err != nil {
		c.record(a, path, safety.EntryFailed, "", nil, err)
		return 0, err
	}
	data := map[string]string{"item": it.ID}
	if regFile != "" {
		data["reg"] = regFile
	}
	c.record(a, path, safety.EntryDone, "déplacé dans la corbeille ("+it.ID+")", &safety.UndoInfo{Kind: "trash", Data: data}, nil)
	return it.Size, nil
}

// renamePath renomme de façon réversible (cache Windows Update).
func (c *Ctx) renamePath(a safety.Action, from, to string) error {
	if err := os.Rename(from, to); err != nil {
		c.record(a, from, safety.EntryFailed, "", nil, err)
		return err
	}
	c.record(a, from, safety.EntryDone, "renommé en "+filepath.Base(to), &safety.UndoInfo{Kind: "rename", Data: map[string]string{"from": from, "to": to}}, nil)
	return nil
}

// removeOlder supprime les fichiers plus anciens que days (dossiers vidés
// ensuite). Les fichiers verrouillés sont ignorés. Renvoie octets et
// nombre de fichiers.
func removeOlder(dir string, days int, now time.Time) (int64, int) {
	limit := now.AddDate(0, 0, -days)
	var freed int64
	var n int
	var dirs []string
	filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || p == dir {
			return nil
		}
		if d.IsDir() {
			dirs = append(dirs, p)
			return nil
		}
		if d.Type()&(fs.ModeSymlink|fs.ModeIrregular) != 0 {
			return nil
		}
		info, err := d.Info()
		if err != nil || info.ModTime().After(limit) {
			return nil
		}
		if os.Remove(p) == nil {
			freed += info.Size()
			n++
		}
		return nil
	})
	for i := len(dirs) - 1; i >= 0; i-- {
		os.Remove(dirs[i]) // échoue si non vide : voulu
	}
	return freed, n
}

// olderSize mesure ce que removeOlder supprimerait.
func olderSize(dir string, days int, now time.Time) (int64, int) {
	limit := now.AddDate(0, 0, -days)
	var size int64
	var n int
	filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || d.Type()&(fs.ModeSymlink|fs.ModeIrregular) != 0 {
			return nil
		}
		if info, err := d.Info(); err == nil && !info.ModTime().After(limit) {
			size += info.Size()
			n++
		}
		return nil
	})
	return size, n
}

func exists(p string) bool { _, err := os.Lstat(p); return err == nil }

// expandPath développe %VAR% et les chemins de la sonde.
func (c *Ctx) expandPath(p string) string {
	repl := map[string]string{
		"%programfiles%":      first(c.Paths.ProgramFiles, 0),
		"%programfiles(x86)%": first(c.Paths.ProgramFiles, 1),
		"%programdata%":       c.Paths.ProgramData,
		"%windir%":            c.Paths.Windows,
		"%systemroot%":        c.Paths.Windows,
		"%localappdata%":      c.Paths.UserLocalApp,
		"%appdata%":           c.Paths.UserRoamApp,
		"%userprofile%":       c.Paths.UserProfile,
		"%systemdrive%":       c.Paths.SystemDrive,
	}
	lower := strings.ToLower(p)
	for k, v := range repl {
		if i := strings.Index(lower, k); i >= 0 && v != "" {
			p = p[:i] + v + p[i+len(k):]
			lower = strings.ToLower(p)
		}
	}
	return filepath.FromSlash(strings.ReplaceAll(p, `\`, string(filepath.Separator)))
}

func first(s []string, i int) string {
	if i < len(s) {
		return s[i]
	}
	if len(s) > 0 {
		return s[0]
	}
	return ""
}

// glob compare un nom à un motif (* ?), insensible à la casse.
func glob(pattern, s string) bool {
	var b strings.Builder
	b.WriteString("(?i)^")
	for _, r := range pattern {
		switch r {
		case '*':
			b.WriteString(".*")
		case '?':
			b.WriteString(".")
		default:
			b.WriteString(regexp.QuoteMeta(string(r)))
		}
	}
	b.WriteString("$")
	re, err := regexp.Compile(b.String())
	return err == nil && re.MatchString(s)
}

func globAny(patterns []string, s string) bool {
	for _, p := range patterns {
		if glob(p, s) {
			return true
		}
	}
	return false
}

// selectedIn indique si une action est cochée par défaut pour le profil.
func selectedIn(profile string, profiles ...string) bool {
	for _, p := range profiles {
		if p == profile {
			return true
		}
	}
	return false
}
