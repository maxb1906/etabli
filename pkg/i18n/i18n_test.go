package i18n

import (
	"testing"
	"testing/fstest"
)

func TestCommonComplete(t *testing.T) {
	b := MustNew()
	if p := b.CheckComplete(); len(p) > 0 {
		t.Fatal(p)
	}
}

func TestTfAndOverride(t *testing.T) {
	tool := fstest.MapFS{
		"fr.json": {Data: []byte(`{"x":"Bonjour {nom}","status.ok":"Parfait"}`)},
		"en.json": {Data: []byte(`{"x":"Hello {nom}"}`)},
	}
	b := MustNew(tool)
	if got := b.Tf("en", "x", "nom", "Jean"); got != "Hello Jean" {
		t.Fatal(got)
	}
	if got := b.T("fr", "status.ok"); got != "Parfait" {
		t.Fatal(got)
	}
	if got := b.T("en", "absente"); got != "absente" {
		t.Fatal(got)
	}
	if txt := b.Text("x", "nom", "A"); txt.FR != "Bonjour A" || txt.EN != "Hello A" {
		t.Fatal(txt)
	}
	if Normalize("EN-us") != EN || Normalize("") != FR {
		t.Fatal("Normalize")
	}
	if Format("{a} {b}", map[string]string{"a": "1"}) != "1 {b}" {
		t.Fatal("Format")
	}
}

func TestCheckCompleteDetects(t *testing.T) {
	b := MustNew(fstest.MapFS{
		"fr.json": {Data: []byte(`{"k1":"{a}","k2":"x"}`)},
		"en.json": {Data: []byte(`{"k1":"{b}"}`)},
	})
	if p := b.CheckComplete(); len(p) != 2 {
		t.Fatal(p)
	}
}
