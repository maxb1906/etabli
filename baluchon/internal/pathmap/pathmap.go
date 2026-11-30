// Package pathmap réécrit les chemins d'un poste source vers le poste
// cible (C:\Users\jdupont → C:\Users\jean.dupont, dossiers connus redirigés,
// AppData…), par correspondance du plus long préfixe, sans tenir compte de
// la casse.
package pathmap

import (
	"sort"
	"strings"
)

// Location décrit l'emplacement des dossiers d'un utilisateur.
type Location struct {
	Profile      string
	AppData      string
	LocalAppData string
	Folders      map[string]string // GUID → chemin
}

// Rewriter applique les correspondances source → cible.
type Rewriter struct {
	pairs [][2]string
}

// New construit les correspondances : dossiers connus (par GUID), AppData,
// LocalAppData, puis le profil.
func New(src, dst Location) *Rewriter {
	r := &Rewriter{}
	add := func(a, b string) {
		if a != "" && b != "" {
			r.pairs = append(r.pairs, [2]string{strings.TrimRight(a, `\/`), strings.TrimRight(b, `\/`)})
		}
	}
	for guid, p := range src.Folders {
		add(p, dst.Folders[guid])
	}
	add(src.AppData, dst.AppData)
	add(src.LocalAppData, dst.LocalAppData)
	add(src.Profile, dst.Profile)
	sort.SliceStable(r.pairs, func(i, j int) bool { return len(r.pairs[i][0]) > len(r.pairs[j][0]) })
	return r
}

// Path réécrit un chemin ; ok vaut false si aucun préfixe ne correspond.
func (r *Rewriter) Path(p string) (string, bool) {
	lp := strings.ToLower(p)
	for _, pr := range r.pairs {
		lpref := strings.ToLower(pr[0])
		if lp == lpref {
			return pr[1], true
		}
		if strings.HasPrefix(lp, lpref) && (lp[len(lpref)] == '\\' || lp[len(lpref)] == '/') {
			return pr[1] + p[len(pr[0]):], true
		}
	}
	return p, false
}

// Text remplace dans un texte toutes les occurrences des préfixes source
// (fichiers de configuration qui contiennent des chemins).
func (r *Rewriter) Text(s string) string {
	for _, pr := range r.pairs {
		s = replaceFold(s, pr[0], pr[1])
	}
	return s
}

func replaceFold(s, old, repl string) string {
	if old == "" {
		return s
	}
	var b strings.Builder
	lower, lold := strings.ToLower(s), strings.ToLower(old)
	i := 0
	for {
		j := strings.Index(lower[i:], lold)
		if j < 0 {
			b.WriteString(s[i:])
			return b.String()
		}
		b.WriteString(s[i : i+j])
		b.WriteString(repl)
		i += j + len(old)
	}
}
