// Package i18n gère les catalogues de traduction FR/EN de la suite.
//
// Un catalogue est un fichier JSON plat <langue>.json (clé → message). Les
// variables s'écrivent {nom} et sont remplacées par Tf. Le français est la
// langue par défaut ; une clé absente en anglais retombe sur le français.
package i18n

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"sort"
	"strings"

	"github.com/maxb1906/etabli/pkg/contract"
)

// Langues prises en charge.
const (
	FR = "fr"
	EN = "en"
)

// Langs liste les langues prises en charge.
var Langs = []string{FR, EN}

//go:embed locales/*.json
var commonFS embed.FS

// Bundle regroupe les catalogues fusionnés (commun + outil).
type Bundle struct {
	msgs map[string]map[string]string
}

// Normalize ramène une langue à fr ou en (fr par défaut).
func Normalize(lang string) string {
	l := strings.ToLower(strings.TrimSpace(lang))
	if strings.HasPrefix(l, "en") {
		return EN
	}
	return FR
}

// New charge le catalogue commun puis les catalogues des systèmes de
// fichiers fournis (chaque fs contient fr.json et en.json à sa racine ou dans
// le dossier dir). Une clé d'outil remplace une clé commune.
func New(sources ...fs.FS) (*Bundle, error) {
	b := &Bundle{msgs: map[string]map[string]string{FR: {}, EN: {}}}
	common, err := fs.Sub(commonFS, "locales")
	if err != nil {
		return nil, err
	}
	for _, src := range append([]fs.FS{common}, sources...) {
		for _, lang := range Langs {
			data, err := fs.ReadFile(src, lang+".json")
			if err != nil {
				return nil, fmt.Errorf("catalogue %s : %w", lang, err)
			}
			m := map[string]string{}
			if err := json.Unmarshal(data, &m); err != nil {
				return nil, fmt.Errorf("catalogue %s : %w", lang, err)
			}
			for k, v := range m {
				b.msgs[lang][k] = v
			}
		}
	}
	return b, nil
}

// MustNew est New qui panique en cas d'erreur (catalogues embarqués).
func MustNew(sources ...fs.FS) *Bundle {
	b, err := New(sources...)
	if err != nil {
		panic(err)
	}
	return b
}

// Sub renvoie un fs.FS pointant sur un sous-dossier (aide pour les embed).
func Sub(fsys fs.FS, dir string) fs.FS {
	s, err := fs.Sub(fsys, path.Clean(dir))
	if err != nil {
		panic(err)
	}
	return s
}

// T traduit une clé sans variable.
func (b *Bundle) T(lang, key string) string { return b.Tf(lang, key) }

// Tf traduit une clé et remplace les variables, passées par paires
// nom, valeur : Tf("fr", "boot.slow", "nom", "Spooler", "s", 12).
func (b *Bundle) Tf(lang, key string, kv ...any) string {
	lang = Normalize(lang)
	msg, ok := b.msgs[lang][key]
	if !ok {
		msg, ok = b.msgs[FR][key]
	}
	if !ok {
		msg = key
	}
	return Format(msg, Pairs(kv...))
}

// Text rend une clé dans les deux langues.
func (b *Bundle) Text(key string, kv ...any) contract.Text {
	return contract.T(b.Tf(FR, key, kv...), b.Tf(EN, key, kv...))
}

// Messages renvoie le catalogue complet d'une langue (pour le front).
func (b *Bundle) Messages(lang string) map[string]string {
	lang = Normalize(lang)
	out := make(map[string]string, len(b.msgs[FR]))
	for k, v := range b.msgs[FR] {
		out[k] = v
	}
	for k, v := range b.msgs[lang] {
		out[k] = v
	}
	return out
}

// Has indique si la clé existe en français.
func (b *Bundle) Has(key string) bool {
	_, ok := b.msgs[FR][key]
	return ok
}

// Pairs convertit une liste nom, valeur, nom, valeur… en table.
func Pairs(kv ...any) map[string]string {
	m := make(map[string]string, len(kv)/2)
	for i := 0; i+1 < len(kv); i += 2 {
		m[fmt.Sprint(kv[i])] = fmt.Sprint(kv[i+1])
	}
	return m
}

var varRe = regexp.MustCompile(`\{([A-Za-z0-9_.]+)\}`)

// Format remplace les {variables} d'un gabarit. Une variable inconnue est
// laissée telle quelle.
func Format(tpl string, vars map[string]string) string {
	if len(vars) == 0 || !strings.Contains(tpl, "{") {
		return tpl
	}
	return varRe.ReplaceAllStringFunc(tpl, func(m string) string {
		if v, ok := vars[m[1:len(m)-1]]; ok {
			return v
		}
		return m
	})
}

// Vars renvoie les variables présentes dans un gabarit, triées.
func Vars(tpl string) []string {
	set := map[string]bool{}
	for _, m := range varRe.FindAllStringSubmatch(tpl, -1) {
		set[m[1]] = true
	}
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// CheckComplete vérifie que chaque clé existe dans les deux langues avec les
// mêmes variables. Elle renvoie la liste des problèmes (vide si complet).
func (b *Bundle) CheckComplete() []string {
	var problems []string
	for _, pair := range [][2]string{{FR, EN}, {EN, FR}} {
		for k, v := range b.msgs[pair[0]] {
			w, ok := b.msgs[pair[1]][k]
			if !ok {
				problems = append(problems, fmt.Sprintf("%s : clé %q absente", pair[1], k))
				continue
			}
			if pair[0] == FR && strings.Join(Vars(v), ",") != strings.Join(Vars(w), ",") {
				problems = append(problems, fmt.Sprintf("clé %q : variables différentes (%v / %v)", k, Vars(v), Vars(w)))
			}
		}
	}
	sort.Strings(problems)
	return problems
}
