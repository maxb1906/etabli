package contract

import (
	"os"
	"path/filepath"
	"testing"
)

func TestExitCodePriority(t *testing.T) {
	cases := []struct {
		s      Status
		reboot bool
		want   int
	}{
		{StatusOK, false, ExitOK}, {StatusWarn, false, ExitWarn}, {StatusFail, false, ExitFail},
		{StatusError, true, ExitError}, {StatusCancelled, true, ExitCancelled}, {StatusFail, true, ExitFail},
		{StatusWarn, true, ExitReboot}, {StatusOK, true, ExitReboot},
	}
	for _, c := range cases {
		if got := ExitCode(c.s, c.reboot); got != c.want {
			t.Errorf("ExitCode(%s,%v)=%d, attendu %d", c.s, c.reboot, got, c.want)
		}
	}
}

func TestWorstAndSeverity(t *testing.T) {
	if Worst(StatusOK, StatusFail) != StatusFail || Worst(StatusError, StatusWarn) != StatusError || Worst("", StatusWarn) != StatusWarn {
		t.Fatal("Worst")
	}
	if s, ok := ParseSeverity("haute"); !ok || s != SevHigh {
		t.Fatal("haute")
	}
	if _, ok := ParseSeverity("x"); ok {
		t.Fatal("x")
	}
	var c Counts
	for _, s := range []Severity{SevCritical, SevHigh, SevHigh, SevInfo} {
		c.Add(s)
	}
	if c.Critical != 1 || c.High != 2 || c.Info != 1 {
		t.Fatalf("%+v", c)
	}
	if T("a", "b").In("en") != "b" || T("a", "").In("en") != "a" {
		t.Fatal("Text.In")
	}
}

func TestOutDirManifest(t *testing.T) {
	o, err := CreateOutDir(filepath.Join(t.TempDir(), "out"))
	if err != nil {
		t.Fatal(err)
	}
	if err := o.WriteFile("a.txt", []byte("bonjour")); err != nil {
		t.Fatal(err)
	}
	p, _ := o.Artefact("reg", "x.reg")
	os.WriteFile(p, []byte("x"), 0o600)
	files, err := o.Hashes()
	if err != nil || len(files) != 2 || files[0].Path != "a.txt" || files[1].Path != "artefacts/reg/x.reg" {
		t.Fatalf("%v %+v", err, files)
	}
	o.WriteJSON(ManifestFile, Manifest{Files: files})
	bad, err := VerifyManifest(o.Root)
	if err != nil || len(bad) != 0 {
		t.Fatal(bad, err)
	}
	o.WriteFile("a.txt", []byte("modifié"))
	bad, _ = VerifyManifest(o.Root)
	if len(bad) != 1 || bad[0] != "a.txt" {
		t.Fatal(bad)
	}
}
