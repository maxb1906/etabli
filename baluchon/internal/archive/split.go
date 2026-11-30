package archive

import (
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
)

// splitWriter écrit un fichier unique ou des morceaux de taille fixe.
type splitWriter struct {
	base  string
	limit int64
	cur   *os.File
	n     int64
	paths []string
}

func newSplitWriter(base string, limit int64) (*splitWriter, error) {
	w := &splitWriter{base: base, limit: limit}
	return w, w.next()
}

func (w *splitWriter) next() error {
	if w.cur != nil {
		if err := w.cur.Close(); err != nil {
			return err
		}
	}
	p := w.base
	if w.limit > 0 {
		p = fmt.Sprintf("%s.%03d", w.base, len(w.paths)+1)
	}
	f, err := os.OpenFile(p, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	w.cur, w.n = f, 0
	w.paths = append(w.paths, p)
	return nil
}

func (w *splitWriter) Write(b []byte) (int, error) {
	total := 0
	for len(b) > 0 {
		chunk := b
		if w.limit > 0 {
			room := w.limit - w.n
			if room == 0 {
				if err := w.next(); err != nil {
					return total, err
				}
				room = w.limit
			}
			if int64(len(chunk)) > room {
				chunk = chunk[:room]
			}
		}
		n, err := w.cur.Write(chunk)
		total += n
		w.n += int64(n)
		if err != nil {
			return total, err
		}
		b = b[n:]
	}
	return total, nil
}

func (w *splitWriter) Close() error {
	if w.cur == nil {
		return nil
	}
	err := w.cur.Close()
	w.cur = nil
	return err
}

// partsReader présente les morceaux comme un seul fichier (ReaderAt).
type partsReader struct {
	files []*os.File
	sizes []int64
	size  int64
}

// Parts renvoie les fichiers d'une archive (le fichier lui-même, ou ses
// morceaux .001, .002… s'il n'existe pas ou si p désigne un morceau).
func Parts(p string) ([]string, error) {
	base := p
	if i := strings.LastIndex(p, "."); i > 0 && len(p)-i == 4 && isDigits(p[i+1:]) {
		base = p[:i]
	}
	if st, err := os.Stat(base); err == nil && !st.IsDir() {
		return []string{base}, nil
	}
	var parts []string
	for i := 1; ; i++ {
		q := fmt.Sprintf("%s.%03d", base, i)
		if _, err := os.Stat(q); err != nil {
			break
		}
		parts = append(parts, q)
	}
	if len(parts) == 0 {
		return nil, fmt.Errorf("archive introuvable : %s", p)
	}
	sort.Strings(parts)
	return parts, nil
}

func isDigits(s string) bool {
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return s != ""
}

func openParts(p string) (*partsReader, error) {
	paths, err := Parts(p)
	if err != nil {
		return nil, err
	}
	r := &partsReader{}
	for _, q := range paths {
		f, err := os.Open(q)
		if err != nil {
			r.Close()
			return nil, err
		}
		st, err := f.Stat()
		if err != nil {
			f.Close()
			r.Close()
			return nil, err
		}
		r.files = append(r.files, f)
		r.sizes = append(r.sizes, st.Size())
		r.size += st.Size()
	}
	return r, nil
}

func (r *partsReader) ReadAt(b []byte, off int64) (int, error) {
	total := 0
	for len(b) > 0 {
		if off >= r.size {
			return total, io.EOF
		}
		i, start := 0, int64(0)
		for ; i < len(r.sizes) && off >= start+r.sizes[i]; i++ {
			start += r.sizes[i]
		}
		local := off - start
		chunk := b
		if rem := r.sizes[i] - local; int64(len(chunk)) > rem {
			chunk = chunk[:rem]
		}
		n, err := r.files[i].ReadAt(chunk, local)
		total += n
		off += int64(n)
		b = b[n:]
		if err != nil && err != io.EOF {
			return total, err
		}
		if n == 0 {
			return total, io.ErrUnexpectedEOF
		}
	}
	return total, nil
}

func (r *partsReader) Close() error {
	for _, f := range r.files {
		f.Close()
	}
	return nil
}
