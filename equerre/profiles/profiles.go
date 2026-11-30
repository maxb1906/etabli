// Package profiles charge les profils de cahier des charges d'Équerre :
// YAML versionné, héritage (`herite`), surcharge et désactivation de
// contrôles, empreinte SHA-256 de chaque fichier de la chaîne et
// vérification de signature (fichier <profil>.sha256 à côté du profil).
package profiles

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

//go:embed examples/*.yaml
var examples embed.FS

// Gravités d'un contrôle.
const (
	Bloquant      = "bloquant"
	Avertissement = "avertissement"
	Info          = "info"
)

// Control est un contrôle du profil. Params contient tous les champs autres
// que id, nom, gravite, desactive.
type Control struct {
	ID        string         `yaml:"id" json:"id"`
	Nom       string         `yaml:"nom,omitempty" json:"nom,omitempty"`
	Gravite   string         `yaml:"gravite,omitempty" json:"gravite"`
	Desactive bool           `yaml:"desactive,omitempty" json:"desactive,omitempty"`
	Params    map[string]any `yaml:"-" json:"params"`
}

// Key identifie un contrôle pour l'héritage (id + nom).
func (c Control) Key() string { return c.ID + "|" + strings.ToLower(c.Nom) }

// Label est le libellé affiché (nom ou id).
func (c Control) Label() string {
	if c.Nom != "" {
		return c.Nom
	}
	return c.ID
}

// UnmarshalYAML sépare les champs fixes des paramètres.
func (c *Control) UnmarshalYAML(n *yaml.Node) error {
	var raw map[string]any
	if err := n.Decode(&raw); err != nil {
		return err
	}
	c.Params = map[string]any{}
	for k, v := range raw {
		switch k {
		case "id":
			c.ID, _ = v.(string)
		case "nom":
			c.Nom = fmt.Sprint(v)
		case "gravite":
			c.Gravite, _ = v.(string)
		case "desactive":
			c.Desactive, _ = v.(bool)
		default:
			c.Params[k] = v
		}
	}
	return nil
}

// MarshalYAML remet les paramètres à plat.
func (c Control) MarshalYAML() (any, error) {
	n := &yaml.Node{Kind: yaml.MappingNode}
	add := func(k string, v any) {
		var kn, vn yaml.Node
		kn.SetString(k)
		vn.Encode(v)
		n.Content = append(n.Content, &kn, &vn)
	}
	add("id", c.ID)
	if c.Nom != "" {
		add("nom", c.Nom)
	}
	keys := make([]string, 0, len(c.Params))
	for k := range c.Params {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		add(k, c.Params[k])
	}
	if c.Gravite != "" {
		add("gravite", c.Gravite)
	}
	if c.Desactive {
		add("desactive", true)
	}
	return n, nil
}

// File est un profil tel qu'écrit dans un fichier.
type File struct {
	Profil    string    `yaml:"profil" json:"profil"`
	Version   int       `yaml:"version" json:"version"`
	Client    string    `yaml:"client,omitempty" json:"client,omitempty"`
	Herite    string    `yaml:"herite,omitempty" json:"herite,omitempty"`
	Controles []Control `yaml:"controles" json:"controles"`
}

// Source est un fichier de la chaîne d'héritage.
type Source struct {
	Path      string `json:"chemin"`
	Profil    string `json:"profil"`
	Version   int    `json:"version"`
	SHA256    string `json:"sha256"`
	Signature string `json:"signature"` // absente | verifiee | invalide
}

// Profile est un profil résolu (héritage appliqué).
type Profile struct {
	Name      string    `json:"profil"`
	Version   int       `json:"version"`
	Client    string    `json:"client,omitempty"`
	Chain     []Source  `json:"chaine"` // du profil demandé à la base
	Controls  []Control `json:"controles"`
	Signature string    `json:"signature"` // verifiee si toute la chaîne est vérifiée
}

// ErrBadSignature signale un profil modifié depuis sa signature.
var ErrBadSignature = errors.New("signature du profil invalide")

// Parse lit un profil depuis des octets (sans héritage).
func Parse(data []byte) (*File, error) {
	var f File
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&f); err != nil {
		return nil, err
	}
	if f.Profil == "" {
		return nil, fmt.Errorf("champ « profil » manquant")
	}
	for i, c := range f.Controles {
		if c.ID == "" {
			return nil, fmt.Errorf("contrôle %d : id manquant", i+1)
		}
		switch c.Gravite {
		case "", Bloquant, Avertissement, Info:
		default:
			return nil, fmt.Errorf("contrôle %s : gravité %q inconnue (bloquant, avertissement, info)", c.ID, c.Gravite)
		}
	}
	return &f, nil
}

// Marshal écrit un profil en YAML.
func Marshal(f *File) ([]byte, error) {
	var b bytes.Buffer
	enc := yaml.NewEncoder(&b)
	enc.SetIndent(2)
	if err := enc.Encode(f); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// reader lit un profil soit depuis le disque, soit depuis les exemples
// embarqués (« base-entreprise » ou « base-entreprise.yaml »).
type reader struct{}

func (reader) read(ref, baseDir string) (string, []byte, error) {
	candidates := []string{ref}
	if !filepath.IsAbs(ref) && baseDir != "" {
		candidates = append([]string{filepath.Join(baseDir, ref)}, candidates...)
	}
	for _, c := range candidates {
		if b, err := os.ReadFile(c); err == nil {
			abs, _ := filepath.Abs(c)
			return abs, b, nil
		}
	}
	name := strings.TrimSuffix(filepath.Base(ref), ".yaml") + ".yaml"
	if b, err := fs.ReadFile(examples, "examples/"+name); err == nil {
		return "embarqué:" + name, b, nil
	}
	return "", nil, fmt.Errorf("profil introuvable : %s", ref)
}

// Load charge un profil et sa chaîne d'héritage.
func Load(ref string) (*Profile, error) {
	var chain []Source
	var files []*File
	seen := map[string]bool{}
	baseDir := ""
	cur := ref
	for depth := 0; cur != ""; depth++ {
		if depth > 10 {
			return nil, fmt.Errorf("héritage trop profond (boucle ?)")
		}
		path, data, err := reader{}.read(cur, baseDir)
		if err != nil {
			return nil, err
		}
		if seen[path] {
			return nil, fmt.Errorf("héritage circulaire : %s", path)
		}
		seen[path] = true
		f, err := Parse(data)
		if err != nil {
			return nil, fmt.Errorf("%s : %w", path, err)
		}
		sum := sha256.Sum256(data)
		src := Source{Path: path, Profil: f.Profil, Version: f.Version, SHA256: hex.EncodeToString(sum[:]), Signature: "absente"}
		if !strings.HasPrefix(path, "embarqué:") {
			src.Signature = verify(path, src.SHA256)
			if src.Signature == "invalide" {
				return nil, fmt.Errorf("%w : %s", ErrBadSignature, path)
			}
			baseDir = filepath.Dir(path)
		}
		chain = append(chain, src)
		files = append(files, f)
		cur = f.Herite
	}
	p := &Profile{Name: files[0].Profil, Version: files[0].Version, Client: files[0].Client, Chain: chain, Signature: "verifiee"}
	for _, s := range chain {
		if s.Signature != "verifiee" {
			p.Signature = "absente"
		}
	}
	// Fusion de la base vers le profil demandé : un contrôle de même clé
	// remplace celui du parent ; « desactive: true » le retire.
	var order []string
	merged := map[string]Control{}
	for i := len(files) - 1; i >= 0; i-- {
		for _, c := range files[i].Controles {
			k := c.Key()
			if _, ok := merged[k]; !ok {
				order = append(order, k)
			}
			if prev, ok := merged[k]; ok {
				c = overlay(prev, c)
			}
			merged[k] = c
		}
		if p.Client == "" {
			p.Client = files[i].Client
		}
	}
	for _, k := range order {
		c := merged[k]
		if c.Desactive {
			continue
		}
		if c.Gravite == "" {
			c.Gravite = Avertissement
		}
		p.Controls = append(p.Controls, c)
	}
	return p, nil
}

// overlay applique un contrôle enfant sur son parent (paramètres fusionnés).
func overlay(parent, child Control) Control {
	out := parent
	out.Params = map[string]any{}
	for k, v := range parent.Params {
		out.Params[k] = v
	}
	for k, v := range child.Params {
		out.Params[k] = v
	}
	if child.Gravite != "" {
		out.Gravite = child.Gravite
	}
	out.Desactive = child.Desactive
	return out
}

// verify compare l'empreinte au fichier <profil>.sha256 s'il existe
// (format « empreinte  nom » de sha256sum ou empreinte seule).
func verify(path, sum string) string {
	b, err := os.ReadFile(path + ".sha256")
	if err != nil {
		return "absente"
	}
	fields := strings.Fields(string(b))
	if len(fields) > 0 && strings.EqualFold(fields[0], sum) {
		return "verifiee"
	}
	return "invalide"
}

// Entry est un profil disponible.
type Entry struct {
	Ref     string `json:"ref"`
	Profil  string `json:"profil"`
	Version int    `json:"version"`
	Builtin bool   `json:"embarque"`
}

// List recense les profils des dossiers donnés puis les exemples embarqués.
func List(dirs ...string) []Entry {
	var out []Entry
	for _, d := range dirs {
		matches, _ := filepath.Glob(filepath.Join(d, "*.yaml"))
		for _, m := range matches {
			b, err := os.ReadFile(m)
			if err != nil {
				continue
			}
			if f, err := Parse(b); err == nil {
				out = append(out, Entry{Ref: m, Profil: f.Profil, Version: f.Version})
			}
		}
	}
	entries, _ := fs.ReadDir(examples, "examples")
	for _, e := range entries {
		b, _ := fs.ReadFile(examples, "examples/"+e.Name())
		if f, err := Parse(b); err == nil {
			out = append(out, Entry{Ref: strings.TrimSuffix(e.Name(), ".yaml"), Profil: f.Profil, Version: f.Version, Builtin: true})
		}
	}
	return out
}

// Example renvoie le contenu d'un exemple embarqué.
func Example(name string) ([]byte, error) {
	return fs.ReadFile(examples, "examples/"+strings.TrimSuffix(name, ".yaml")+".yaml")
}
