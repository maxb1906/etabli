package minidump

import (
	"bytes"
	"encoding/binary"
	"testing"
	"time"
	"unicode/utf16"
)

func u16(s string) []byte {
	var b []byte
	for _, c := range utf16.Encode([]rune(s)) {
		b = binary.LittleEndian.AppendUint16(b, c)
	}
	return b
}

// buildKernelTriage fabrique un petit vidage PAGEDU64 de type triage avec
// les pilotes fournis (entrées de 0xA8 octets).
func buildKernelTriage(code uint32, params [4]uint64, mods []Module) []byte {
	const stride = 0xA8
	buf := make([]byte, 0x3000+len(mods)*stride+len(mods)*64)
	copy(buf, "PAGEDU64")
	le.PutUint32(buf[hdrMinorVersion:], 26100)
	le.PutUint32(buf[hdrNumProcs:], 8)
	le.PutUint32(buf[hdrBugCheck:], code)
	for i, p := range params {
		le.PutUint64(buf[hdrParams+8*i:], p)
	}
	le.PutUint32(buf[hdrDumpType:], dumpTypeTriage)
	ts := time.Date(2026, 11, 20, 10, 0, 0, 0, time.UTC)
	le.PutUint64(buf[hdrSystemTime:], uint64(ts.UnixNano()/100)+116444736000000000)
	listOff := 0x3000
	poolOff := listOff + len(mods)*stride
	tr := buf[hdrSize:]
	le.PutUint32(tr[trDriverListOffset:], uint32(listOff))
	le.PutUint32(tr[trDriverCount:], uint32(len(mods)))
	le.PutUint32(tr[trStringPoolOffset:], uint32(poolOff))
	pos := poolOff
	for i, m := range mods {
		e := buf[listOff+i*stride:]
		le.PutUint32(e[0:], uint32(pos))
		le.PutUint64(e[drvDllBase:], m.Base)
		le.PutUint32(e[drvImageSize:], m.Size)
		name := u16(m.Name)
		le.PutUint32(buf[pos:], uint32(len(name)/2))
		copy(buf[pos+4:], name)
		pos += 4 + len(name) + 2
	}
	le.PutUint32(tr[trStringPoolSize:], uint32(pos-poolOff))
	return buf
}

func TestKernelTriage(t *testing.T) {
	mods := []Module{
		{Name: "ntoskrnl.exe", Base: 0xfffff80000000000, Size: 0x1000000},
		{Name: "netwtw10.sys", Base: 0xfffff80100000000, Size: 0x200000},
	}
	data := buildKernelTriage(0xD1, [4]uint64{0x10, 2, 0, 0xfffff80100001234}, mods)
	d, err := Parse(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	if d.Code != 0xD1 || d.Build != 26100 || d.Processes != 8 || d.Time.Day() != 20 || len(d.Modules) != 2 {
		t.Fatalf("%+v", d)
	}
	m, conf := d.Suspect()
	if m.Name != "netwtw10.sys" || conf != "moyenne" {
		t.Fatal(m, conf)
	}
	// adresse dans le noyau : confiance faible
	d.Params[3] = 0xfffff80000000100
	if m, conf := d.Suspect(); m.Name != "ntoskrnl.exe" || conf != "faible" {
		t.Fatal(m, conf)
	}
	// code sans paramètre d'adresse : aucun suspect
	d.Code = 0x9F
	if m, _ := d.Suspect(); m.Name != "" {
		t.Fatal(m)
	}
}

func TestMDMP(t *testing.T) {
	buf := make([]byte, 0x400)
	copy(buf, "MDMP")
	le.PutUint32(buf[8:], 3)
	le.PutUint32(buf[12:], 0x20)
	le.PutUint32(buf[20:], uint32(time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC).Unix()))
	dir := buf[0x20:]
	// ModuleList @0x100, Exception @0x200, SystemInfo @0x300
	le.PutUint32(dir[0:], streamModuleList)
	le.PutUint32(dir[4:], 4+108)
	le.PutUint32(dir[8:], 0x100)
	le.PutUint32(dir[12:], streamException)
	le.PutUint32(dir[16:], 168)
	le.PutUint32(dir[20:], 0x200)
	le.PutUint32(dir[24:], streamSystemInfo)
	le.PutUint32(dir[28:], 56)
	le.PutUint32(dir[32:], 0x300)
	ml := buf[0x100:]
	le.PutUint32(ml[0:], 1)
	le.PutUint64(ml[4:], 0x7ff600000000)
	le.PutUint32(ml[12:], 0x10000)
	le.PutUint32(ml[24:], 0x380)
	name := u16(`C:\Windows\System32\drivers\acme.sys`)
	le.PutUint32(buf[0x380:], uint32(len(name)))
	copy(buf[0x384:], name)
	ex := buf[0x200:]
	le.PutUint32(ex[8:], 0xC0000005)
	le.PutUint64(ex[24:], 0x7ff600000500)
	si := buf[0x300:]
	si[6] = 4
	le.PutUint32(si[16:], 19045)
	d, err := Parse(bytes.NewReader(buf), int64(len(buf)))
	if err != nil {
		t.Fatal(err)
	}
	if d.Format != "MDMP" || d.Code != 0xC0000005 || d.Build != 19045 || d.Processes != 4 || len(d.Modules) != 1 || d.Modules[0].Name != "acme.sys" {
		t.Fatalf("%+v", d)
	}
	if m, conf := d.Suspect(); m.Name != "acme.sys" || conf != "moyenne" {
		t.Fatal(m, conf)
	}
}

func TestInvalid(t *testing.T) {
	for _, b := range [][]byte{[]byte("nope"), []byte("PAGEDUMP\x00\x00"), []byte("PAGEDU64")} {
		if _, err := Parse(bytes.NewReader(b), int64(len(b))); err == nil {
			t.Errorf("%q accepté", b)
		}
	}
	// liste de pilotes corrompue : en-tête lu, modules vides
	data := buildKernelTriage(0x3B, [4]uint64{}, []Module{{Name: "a.sys", Base: 1, Size: 1}})
	le.PutUint32(data[hdrSize+trDriverListOffset:], 0x7fffffff)
	d, err := Parse(bytes.NewReader(data), int64(len(data)))
	if err != nil || d.Code != 0x3B || len(d.Modules) != 0 {
		t.Fatal(d, err)
	}
}

func TestBugCheckDictionary(t *testing.T) {
	b, ok := Lookup(0x1000007E)
	if !ok || b.Name != "SYSTEM_THREAD_EXCEPTION_NOT_HANDLED" {
		t.Fatal(b)
	}
	if p := AddressParams(0x1000008E); len(p) != 1 || p[0] != 1 {
		t.Fatal(p)
	}
	if _, ok := Lookup(0xDEAD); ok {
		t.Fatal("inconnu trouvé")
	}
	for _, c := range []uint32{0x0A, 0x1E, 0x3B, 0x50, 0x7E, 0x9F, 0xD1, 0x124, 0x133, 0x139} {
		if b, ok := Lookup(c); !ok || b.Meaning.FR == "" || b.Hints.EN == "" {
			t.Errorf("code 0x%X absent du dictionnaire", c)
		}
	}
	code, params, ok := ParseBugCheckString("0x0000009f (0x0000000000000003, 0xffffb60c1b2e5a20, 0xfffff8015f87f750, 0xffffb60c2c97c8a0)")
	if !ok || code != 0x9f || params[0] != 3 || params[3] != 0xffffb60c2c97c8a0 {
		t.Fatal(code, params)
	}
	if FormatCode(0x9f) != "0x0000009F" {
		t.Fatal(FormatCode(0x9f))
	}
}
