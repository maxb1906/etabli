// Package archive implémente le format .baluchon :
//
//		"BALUCHON" 0x01 | flux age( zstd( tar ) ) | résumé JSON en clair | longueur (uint64 LE) | "BLCHFIN1"
//
//	  - Le flux tar contient les éléments capturés (items/<id>/…) puis, en
//	    dernier, index.json : la liste complète des fichiers avec leur SHA-256
//	    et une copie exacte du résumé en clair.
//	  - Le chiffrement age (phrase de passe obligatoire, scrypt) authentifie le
//	    contenu ; le résumé en clair (ce que contient l'archive, sans données
//	    sensibles) est « scellé » : sa copie chiffrée doit lui être identique.
//	  - Une clé publique d'équipe (age X25519) peut recevoir un séquestre de la
//	    phrase de passe (age ne permet pas de mêler phrase de passe et clés).
//	  - L'archive peut être scindée en morceaux (.001, .002…) pour les clés FAT32.
package archive

import (
	"archive/tar"
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"strings"
	"time"

	"filippo.io/age"
	"filippo.io/age/armor"
	"github.com/klauspost/compress/zstd"
)

const (
	magic        = "BALUCHON\x01"
	trailerMagic = "BLCHFIN1"
	indexName    = "index.json"
	// Format est la version du format.
	Format = "baluchon/1"
	// MinPassphrase est la longueur minimale de la phrase de passe.
	MinPassphrase = 8
)

// Category résume une catégorie dans le résumé en clair.
type Category struct {
	ID     string `json:"id"`
	Count  int    `json:"elements"`
	Size   int64  `json:"taille"`
	Method string `json:"restauration"`
}

// Summary est le résumé en clair, lisible sans phrase de passe.
type Summary struct {
	Format     string     `json:"format"`
	Tool       string     `json:"outil"`
	Host       string     `json:"poste"`
	User       string     `json:"utilisateur"`
	SID        string     `json:"sid"`
	Profile    string     `json:"profil"`
	OS         string     `json:"systeme"`
	Created    time.Time  `json:"cree"`
	Categories []Category `json:"categories"`
	TotalSize  int64      `json:"taille_totale"`
	Files      int        `json:"fichiers"`
	// Escrow est la phrase de passe chiffrée pour la clé d'équipe (armure
	// age), vide si aucune clé d'équipe.
	Escrow    string `json:"sequestre,omitempty"`
	EscrowKey string `json:"cle_equipe,omitempty"`
}

// FileEntry décrit un fichier de l'archive (index chiffré).
type FileEntry struct {
	Name   string `json:"nom"`
	Size   int64  `json:"taille"`
	SHA256 string `json:"sha256"`
}

// Index est le dernier élément du flux chiffré.
type Index struct {
	Summary Summary     `json:"resume"`
	Files   []FileEntry `json:"fichiers"`
}

// ErrPassphrase signale une phrase de passe trop courte ou incorrecte.
var ErrPassphrase = errors.New("phrase de passe incorrecte ou trop courte")

// ErrCorrupt signale une archive altérée.
var ErrCorrupt = errors.New("archive altérée ou incomplète")

// Writer écrit une archive.
type Writer struct {
	out     *splitWriter
	enc     io.WriteCloser
	zw      *zstd.Encoder
	tw      *tar.Writer
	summary Summary
	files   []FileEntry
	cats    map[string]*Category
	order   []string
	closed  bool
}

// Options de création.
type Options struct {
	Passphrase string
	TeamKey    string // clé publique age1… facultative (séquestre)
	SplitSize  int64  // taille des morceaux en octets (0 = pas de scission)
}

// Create crée une archive. path est le fichier .baluchon (les morceaux sont
// nommés path.001, path.002… si SplitSize > 0).
func Create(p string, s Summary, o Options) (*Writer, error) {
	if len(o.Passphrase) < MinPassphrase {
		return nil, ErrPassphrase
	}
	rcpt, err := age.NewScryptRecipient(o.Passphrase)
	if err != nil {
		return nil, err
	}
	s.Format = Format
	if o.TeamKey != "" {
		team, err := age.ParseX25519Recipient(strings.TrimSpace(o.TeamKey))
		if err != nil {
			return nil, fmt.Errorf("clé d'équipe : %w", err)
		}
		var buf bytes.Buffer
		aw := armor.NewWriter(&buf)
		ew, err := age.Encrypt(aw, team)
		if err != nil {
			return nil, err
		}
		io.WriteString(ew, o.Passphrase)
		if err := ew.Close(); err != nil {
			return nil, err
		}
		if err := aw.Close(); err != nil {
			return nil, err
		}
		s.Escrow, s.EscrowKey = buf.String(), team.String()
	}
	out, err := newSplitWriter(p, o.SplitSize)
	if err != nil {
		return nil, err
	}
	if _, err := out.Write([]byte(magic)); err != nil {
		out.Close()
		return nil, err
	}
	enc, err := age.Encrypt(out, rcpt)
	if err != nil {
		out.Close()
		return nil, err
	}
	zw, err := zstd.NewWriter(enc, zstd.WithEncoderLevel(zstd.SpeedDefault))
	if err != nil {
		out.Close()
		return nil, err
	}
	return &Writer{out: out, enc: enc, zw: zw, tw: tar.NewWriter(zw), summary: s, cats: map[string]*Category{}}, nil
}

// SetMethod renseigne la méthode de restauration d'une catégorie.
func (w *Writer) SetMethod(cat, method string) { w.cat(cat).Method = method }

func (w *Writer) cat(id string) *Category {
	c := w.cats[id]
	if c == nil {
		c = &Category{ID: id}
		w.cats[id] = c
		w.order = append(w.order, id)
	}
	return c
}

// ValidName refuse les chemins absolus ou qui remontent (« .. »).
func ValidName(name string) bool {
	if name == "" || strings.HasPrefix(name, "/") || strings.Contains(name, "\\") || strings.Contains(name, ":") {
		return false
	}
	for _, part := range strings.Split(name, "/") {
		if part == ".." || part == "" {
			return false
		}
	}
	return path.Clean(name) == name
}

// Add ajoute un fichier (nom relatif « items/<cat>/… ») dans une catégorie.
func (w *Writer) Add(cat, name string, r io.Reader, size int64, mtime time.Time) error {
	if !ValidName(name) || name == indexName {
		return fmt.Errorf("nom invalide dans l'archive : %q", name)
	}
	if err := w.tw.WriteHeader(&tar.Header{Name: name, Mode: 0o600, Size: size, ModTime: mtime, Typeflag: tar.TypeReg, Format: tar.FormatPAX}); err != nil {
		return err
	}
	h := sha256.New()
	n, err := io.Copy(w.tw, io.TeeReader(io.LimitReader(r, size), h))
	if err != nil {
		return err
	}
	if n != size {
		return fmt.Errorf("%s : taille modifiée pendant la lecture (%d/%d octets)", name, n, size)
	}
	w.files = append(w.files, FileEntry{Name: name, Size: size, SHA256: hex.EncodeToString(h.Sum(nil))})
	c := w.cat(cat)
	c.Count++
	c.Size += size
	return nil
}

// AddBytes ajoute un contenu en mémoire.
func (w *Writer) AddBytes(cat, name string, data []byte) error {
	return w.Add(cat, name, bytes.NewReader(data), int64(len(data)), time.Now())
}

// Close termine l'archive (index chiffré, résumé en clair, fin).
func (w *Writer) Close() (Summary, error) {
	if w.closed {
		return w.summary, nil
	}
	w.closed = true
	for _, id := range w.order {
		w.summary.Categories = append(w.summary.Categories, *w.cats[id])
		w.summary.TotalSize += w.cats[id].Size
		w.summary.Files += w.cats[id].Count
	}
	idx, err := json.Marshal(Index{Summary: w.summary, Files: w.files})
	if err != nil {
		return w.summary, err
	}
	if err := w.tw.WriteHeader(&tar.Header{Name: indexName, Mode: 0o600, Size: int64(len(idx)), ModTime: time.Now(), Format: tar.FormatPAX}); err != nil {
		return w.summary, err
	}
	if _, err := w.tw.Write(idx); err != nil {
		return w.summary, err
	}
	for _, c := range []io.Closer{w.tw, w.zw, w.enc} {
		if err := c.Close(); err != nil {
			w.out.Close()
			return w.summary, err
		}
	}
	clear, err := json.Marshal(w.summary)
	if err != nil {
		return w.summary, err
	}
	var tail [8]byte
	binary.LittleEndian.PutUint64(tail[:], uint64(len(clear)))
	for _, b := range [][]byte{clear, tail[:], []byte(trailerMagic)} {
		if _, err := w.out.Write(b); err != nil {
			w.out.Close()
			return w.summary, err
		}
	}
	return w.summary, w.out.Close()
}

// Abort abandonne l'écriture et supprime les fichiers créés.
func (w *Writer) Abort() {
	w.closed = true
	w.out.Close()
	for _, p := range w.out.paths {
		os.Remove(p)
	}
}

// Parts renvoie les fichiers écrits.
func (w *Writer) Parts() []string { return w.out.paths }

// ReadSummary lit le résumé en clair sans phrase de passe.
func ReadSummary(p string) (Summary, error) {
	r, err := openParts(p)
	if err != nil {
		return Summary{}, err
	}
	defer r.Close()
	s, _, err := readTrailer(r)
	return s, err
}

func readTrailer(r *partsReader) (Summary, int64, error) {
	var s Summary
	size := r.size
	if size < int64(len(magic)+16) {
		return s, 0, ErrCorrupt
	}
	tail := make([]byte, 16)
	if _, err := r.ReadAt(tail, size-16); err != nil {
		return s, 0, err
	}
	if string(tail[8:]) != trailerMagic {
		return s, 0, fmt.Errorf("%w : fin d'archive absente (morceau manquant ?)", ErrCorrupt)
	}
	n := int64(binary.LittleEndian.Uint64(tail[:8]))
	if n <= 0 || n > size-16-int64(len(magic)) || n > 64<<20 {
		return s, 0, ErrCorrupt
	}
	buf := make([]byte, n)
	if _, err := r.ReadAt(buf, size-16-n); err != nil {
		return s, 0, err
	}
	head := make([]byte, len(magic))
	if _, err := r.ReadAt(head, 0); err != nil || string(head) != magic {
		return s, 0, fmt.Errorf("%w : ce n'est pas une archive Baluchon", ErrCorrupt)
	}
	if err := json.Unmarshal(buf, &s); err != nil {
		return s, 0, ErrCorrupt
	}
	return s, size - 16 - n, nil
}

// RecoverPassphrase déchiffre le séquestre avec l'identité de l'équipe
// (contenu d'un fichier de clé age).
func RecoverPassphrase(s Summary, identity string) (string, error) {
	if s.Escrow == "" {
		return "", errors.New("archive sans séquestre de clé d'équipe")
	}
	ids, err := age.ParseIdentities(strings.NewReader(identity))
	if err != nil {
		return "", err
	}
	r, err := age.Decrypt(armor.NewReader(strings.NewReader(s.Escrow)), ids...)
	if err != nil {
		return "", err
	}
	b, err := io.ReadAll(r)
	return string(b), err
}

// Entry est un fichier lu pendant le parcours de l'archive.
type Entry struct {
	Name string
	Size int64
	R    io.Reader
}

// Walk déchiffre l'archive et appelle fn pour chaque fichier, dans l'ordre.
// L'intégrité (SHA-256 de chaque fichier, index, résumé scellé) est vérifiée ;
// une erreur est renvoyée à la fin si quelque chose ne correspond pas. fn
// peut ne pas lire r (le contenu est alors sauté mais vérifié).
func Walk(p, passphrase string, fn func(e Entry) error) (*Index, error) {
	r, err := openParts(p)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	clear, end, err := readTrailer(r)
	if err != nil {
		return nil, err
	}
	id, err := age.NewScryptIdentity(passphrase)
	if err != nil {
		return nil, err
	}
	dec, err := age.Decrypt(io.NewSectionReader(r, int64(len(magic)), end-int64(len(magic))), id)
	if err != nil {
		return nil, fmt.Errorf("%w (%v)", ErrPassphrase, err)
	}
	zr, err := zstd.NewReader(dec)
	if err != nil {
		return nil, err
	}
	defer zr.Close()
	tr := tar.NewReader(zr)
	sums := map[string]string{}
	var idx *Index
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return idx, fmt.Errorf("%w : %v", ErrCorrupt, err)
		}
		if h.Name == indexName {
			var x Index
			if err := json.NewDecoder(tr).Decode(&x); err != nil {
				return nil, fmt.Errorf("%w : index illisible", ErrCorrupt)
			}
			idx = &x
			continue
		}
		if !ValidName(h.Name) {
			return nil, fmt.Errorf("%w : chemin interdit %q", ErrCorrupt, h.Name)
		}
		hs := sha256.New()
		tee := io.TeeReader(tr, hs)
		if err := fn(Entry{Name: h.Name, Size: h.Size, R: tee}); err != nil {
			return nil, err
		}
		if _, err := io.Copy(io.Discard, tee); err != nil {
			return nil, fmt.Errorf("%w : %v", ErrCorrupt, err)
		}
		sums[h.Name] = hex.EncodeToString(hs.Sum(nil))
	}
	if idx == nil {
		return nil, fmt.Errorf("%w : index absent", ErrCorrupt)
	}
	a, _ := json.Marshal(clear)
	b, _ := json.Marshal(idx.Summary)
	if !bytes.Equal(a, b) {
		return idx, fmt.Errorf("%w : le résumé en clair a été modifié", ErrCorrupt)
	}
	if len(sums) != len(idx.Files) {
		return idx, fmt.Errorf("%w : %d fichiers lus, %d attendus", ErrCorrupt, len(sums), len(idx.Files))
	}
	for _, f := range idx.Files {
		if sums[f.Name] != f.SHA256 {
			return idx, fmt.Errorf("%w : empreinte différente pour %s", ErrCorrupt, f.Name)
		}
	}
	return idx, nil
}
