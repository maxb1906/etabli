// Package minidump lit, sans dépendance externe, l'en-tête et la liste des
// modules des fichiers de vidage Windows :
//
//   - vidages noyau 64 bits « PAGEDU64 » (DUMP_HEADER64, 0x2000 octets), dont
//     les petits vidages de C:\Windows\Minidump (DumpType 4, TRIAGE_DUMP64 avec
//     liste de pilotes et réserve de chaînes) ;
//   - vidages au format MDMP (flux ModuleList, Exception, SystemInfo).
//
// Il désigne le module qui contient l'adresse fautive quand le code d'arrêt
// en fournit une (pilote « suspect »).
package minidump

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"time"
	"unicode/utf16"
)

// Module est un module (pilote) chargé au moment du plantage.
type Module struct {
	Name string `json:"nom"`
	Base uint64 `json:"base"`
	Size uint32 `json:"taille"`
}

// Contains indique si l'adresse appartient au module.
func (m Module) Contains(addr uint64) bool {
	return addr >= m.Base && addr < m.Base+uint64(m.Size)
}

// Dump est le résumé d'un fichier de vidage.
type Dump struct {
	Format    string    `json:"format"` // PAGEDU64 | MDMP
	DumpType  uint32    `json:"type_vidage"`
	Code      uint32    `json:"code"`
	Params    [4]uint64 `json:"parametres"`
	Build     uint32    `json:"build"`
	Time      time.Time `json:"date"`
	Processes uint32    `json:"processeurs"`
	Modules   []Module  `json:"modules"`
	// ExceptionAddress est l'adresse de l'exception (MDMP), 0 sinon.
	ExceptionAddress uint64 `json:"adresse_exception,omitempty"`
}

// ErrFormat signale un fichier qui n'est pas un vidage reconnu.
var ErrFormat = errors.New("format de vidage non reconnu")

// ParseFile lit un fichier de vidage.
func ParseFile(path string) (*Dump, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	return Parse(f, st.Size())
}

// Parse lit un vidage depuis r (taille size).
func Parse(r io.ReaderAt, size int64) (*Dump, error) {
	sig := make([]byte, 8)
	if _, err := r.ReadAt(sig, 0); err != nil {
		return nil, ErrFormat
	}
	switch {
	case string(sig) == "PAGEDU64":
		return parseKernel64(r, size)
	case string(sig[:4]) == "MDMP":
		return parseMDMP(r, size)
	case string(sig) == "PAGEDUMP":
		return nil, fmt.Errorf("%w : vidage 32 bits non pris en charge", ErrFormat)
	}
	return nil, ErrFormat
}

var le = binary.LittleEndian

func readAt(r io.ReaderAt, off int64, n int, size int64) ([]byte, error) {
	if off < 0 || n < 0 || off+int64(n) > size {
		return nil, fmt.Errorf("%w : lecture hors limites (0x%x+%d)", ErrFormat, off, n)
	}
	b := make([]byte, n)
	if _, err := r.ReadAt(b, off); err != nil {
		return nil, err
	}
	return b, nil
}

// Décalages de DUMP_HEADER64.
const (
	hdrMinorVersion = 0x00c
	hdrNumProcs     = 0x034
	hdrBugCheck     = 0x038
	hdrParams       = 0x040
	hdrDumpType     = 0xf98
	hdrSystemTime   = 0xfa8
	hdrSize         = 0x2000

	// TRIAGE_DUMP64, juste après l'en-tête.
	trDriverListOffset = 0x30
	trDriverCount      = 0x34
	trStringPoolOffset = 0x38
	trStringPoolSize   = 0x3c

	// Dans DUMP_DRIVER_ENTRY64 : ULONG DriverNameOffset puis, aligné sur 8,
	// KLDR_DATA_TABLE_ENTRY (DllBase en +0x30, SizeOfImage en +0x40).
	drvLdr       = 8
	drvDllBase   = drvLdr + 0x30
	drvImageSize = drvLdr + 0x40

	dumpTypeTriage = 4
)

func filetime(v uint64) time.Time {
	if v == 0 {
		return time.Time{}
	}
	const epochDiff = 116444736000000000
	if v < epochDiff {
		return time.Time{}
	}
	return time.Unix(0, int64(v-epochDiff)*100).UTC()
}

func parseKernel64(r io.ReaderAt, size int64) (*Dump, error) {
	h, err := readAt(r, 0, hdrSize, size)
	if err != nil {
		return nil, err
	}
	d := &Dump{
		Format:    "PAGEDU64",
		Build:     le.Uint32(h[hdrMinorVersion:]),
		Processes: le.Uint32(h[hdrNumProcs:]),
		Code:      le.Uint32(h[hdrBugCheck:]),
		DumpType:  le.Uint32(h[hdrDumpType:]),
		Time:      filetime(le.Uint64(h[hdrSystemTime:])),
	}
	for i := 0; i < 4; i++ {
		d.Params[i] = le.Uint64(h[hdrParams+8*i:])
	}
	if d.DumpType == dumpTypeTriage {
		mods, err := triageModules(r, size)
		if err == nil {
			d.Modules = mods
		}
	}
	return d, nil
}

func triageModules(r io.ReaderAt, size int64) ([]Module, error) {
	tr, err := readAt(r, hdrSize, 0x40, size)
	if err != nil {
		return nil, err
	}
	listOff := int64(le.Uint32(tr[trDriverListOffset:]))
	count := int(le.Uint32(tr[trDriverCount:]))
	poolOff := int64(le.Uint32(tr[trStringPoolOffset:]))
	poolSize := int64(le.Uint32(tr[trStringPoolSize:]))
	if count <= 0 || count > 4096 || listOff == 0 {
		return nil, fmt.Errorf("%w : liste de pilotes absente", ErrFormat)
	}
	stride := guessStride(r, size, listOff, count, poolOff, poolSize)
	if stride == 0 {
		return nil, fmt.Errorf("%w : liste de pilotes illisible", ErrFormat)
	}
	var mods []Module
	for i := 0; i < count; i++ {
		e, err := readAt(r, listOff+int64(i*stride), drvImageSize+4, size)
		if err != nil {
			break
		}
		name, err := dumpString(r, size, int64(le.Uint32(e[0:])))
		if err != nil {
			continue
		}
		mods = append(mods, Module{Name: name, Base: le.Uint64(e[drvDllBase:]), Size: le.Uint32(e[drvImageSize:])})
	}
	return mods, nil
}

// guessStride déduit la taille d'une entrée DUMP_DRIVER_ENTRY64, qui dépend
// de la version de KLDR_DATA_TABLE_ENTRY : on retient la première taille pour
// laquelle chaque DriverNameOffset pointe dans la réserve de chaînes.
func guessStride(r io.ReaderAt, size, listOff int64, count int, poolOff, poolSize int64) int {
	for stride := 0x80; stride <= 0x140; stride += 8 {
		ok := true
		for i := 0; i < count && ok; i++ {
			b, err := readAt(r, listOff+int64(i*stride), 4, size)
			if err != nil {
				ok = false
				break
			}
			off := int64(le.Uint32(b))
			if poolSize > 0 {
				ok = off >= poolOff && off < poolOff+poolSize
			} else {
				ok = off > listOff && off < size
			}
		}
		if ok {
			return stride
		}
	}
	return 0
}

// dumpString lit un DUMP_STRING : ULONG longueur (en caractères) puis UTF-16.
func dumpString(r io.ReaderAt, size, off int64) (string, error) {
	b, err := readAt(r, off, 4, size)
	if err != nil {
		return "", err
	}
	n := int(le.Uint32(b))
	if n <= 0 || n > 1024 {
		return "", fmt.Errorf("%w : chaîne invalide", ErrFormat)
	}
	raw, err := readAt(r, off+4, n*2, size)
	if err != nil {
		return "", err
	}
	return decodeUTF16(raw), nil
}

func decodeUTF16(raw []byte) string {
	u := make([]uint16, len(raw)/2)
	for i := range u {
		u[i] = le.Uint16(raw[2*i:])
	}
	return strings.TrimRight(string(utf16.Decode(u)), "\x00")
}

// Flux MDMP.
const (
	streamModuleList = 4
	streamException  = 6
	streamSystemInfo = 7
)

func parseMDMP(r io.ReaderAt, size int64) (*Dump, error) {
	h, err := readAt(r, 0, 32, size)
	if err != nil {
		return nil, err
	}
	n := int(le.Uint32(h[8:]))
	dirRVA := int64(le.Uint32(h[12:]))
	d := &Dump{Format: "MDMP", Time: time.Unix(int64(le.Uint32(h[20:])), 0).UTC()}
	if n > 1024 {
		return nil, fmt.Errorf("%w : trop de flux", ErrFormat)
	}
	for i := 0; i < n; i++ {
		e, err := readAt(r, dirRVA+int64(i*12), 12, size)
		if err != nil {
			return nil, err
		}
		typ, dsize, rva := le.Uint32(e[0:]), le.Uint32(e[4:]), int64(le.Uint32(e[8:]))
		switch typ {
		case streamModuleList:
			d.Modules, err = mdmpModules(r, size, rva)
			if err != nil {
				return nil, err
			}
		case streamException:
			// MINIDUMP_EXCEPTION_STREAM : ThreadId, align, puis
			// MINIDUMP_EXCEPTION (Code, Flags, Record, Address, NbParams, align, Info[15]).
			b, err := readAt(r, rva, 8+152, size)
			if err == nil && dsize >= 160 {
				d.Code = le.Uint32(b[8:])
				d.ExceptionAddress = le.Uint64(b[8+16:])
				np := int(le.Uint32(b[8+24:]))
				for k := 0; k < np && k < 4; k++ {
					d.Params[k] = le.Uint64(b[8+32+8*k:])
				}
			}
		case streamSystemInfo:
			b, err := readAt(r, rva, 24, size)
			if err == nil {
				d.Processes = uint32(b[6])
				d.Build = le.Uint32(b[16:])
			}
		}
	}
	return d, nil
}

func mdmpModules(r io.ReaderAt, size, rva int64) ([]Module, error) {
	b, err := readAt(r, rva, 4, size)
	if err != nil {
		return nil, err
	}
	n := int(le.Uint32(b))
	if n > 4096 {
		return nil, fmt.Errorf("%w : trop de modules", ErrFormat)
	}
	const entry = 108 // sizeof(MINIDUMP_MODULE)
	var mods []Module
	for i := 0; i < n; i++ {
		m, err := readAt(r, rva+4+int64(i*entry), entry, size)
		if err != nil {
			return mods, err
		}
		nameRVA := int64(le.Uint32(m[20:]))
		lb, err := readAt(r, nameRVA, 4, size)
		if err != nil {
			continue
		}
		raw, err := readAt(r, nameRVA+4, int(le.Uint32(lb)), size)
		if err != nil {
			continue
		}
		name := decodeUTF16(raw)
		if i := strings.LastIndexAny(name, `\/`); i >= 0 {
			name = name[i+1:]
		}
		mods = append(mods, Module{Name: name, Base: le.Uint64(m[0:]), Size: le.Uint32(m[8:])})
	}
	return mods, nil
}

// FindModule renvoie le module contenant l'adresse.
func (d *Dump) FindModule(addr uint64) (Module, bool) {
	if addr == 0 {
		return Module{}, false
	}
	for _, m := range d.Modules {
		if m.Contains(addr) {
			return m, true
		}
	}
	return Module{}, false
}

// Suspect désigne le module fautif à partir des paramètres d'arrêt qui sont
// des adresses (selon le code) ou de l'adresse d'exception. Renvoie le module
// et le niveau de confiance (« moyenne » quand l'adresse tombe dans un
// module, vide sinon).
func (d *Dump) Suspect() (Module, string) {
	var addrs []uint64
	if d.ExceptionAddress != 0 {
		addrs = append(addrs, d.ExceptionAddress)
	}
	for _, idx := range AddressParams(d.Code) {
		addrs = append(addrs, d.Params[idx])
	}
	for _, a := range addrs {
		if m, ok := d.FindModule(a); ok && !isKernelCore(m.Name) {
			return m, "moyenne"
		}
	}
	for _, a := range addrs {
		if m, ok := d.FindModule(a); ok {
			return m, "faible"
		}
	}
	return Module{}, ""
}

// isKernelCore : le noyau lui-même est rarement la vraie cause.
func isKernelCore(name string) bool {
	switch strings.ToLower(name) {
	case "ntoskrnl.exe", "ntkrnlmp.exe", "hal.dll", "ntkrnlpa.exe":
		return true
	}
	return false
}

// SortedModules renvoie les modules triés par adresse (rapport).
func (d *Dump) SortedModules() []Module {
	m := append([]Module(nil), d.Modules...)
	sort.Slice(m, func(i, j int) bool { return m[i].Base < m[j].Base })
	return m
}
