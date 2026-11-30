package pathmap

import "testing"

func TestRewrite(t *testing.T) {
	src := Location{Profile: `C:\Users\jdupont`, AppData: `C:\Users\jdupont\AppData\Roaming`,
		Folders: map[string]string{"{DOC}": `C:\Users\jdupont\Documents`, "{DESK}": `\\fs01\redir\jdupont\Bureau`}}
	dst := Location{Profile: `C:\Users\jean.dupont`, AppData: `C:\Users\jean.dupont\AppData\Roaming`,
		Folders: map[string]string{"{DOC}": `C:\Users\jean.dupont\OneDrive - ACME\Documents`, "{DESK}": `C:\Users\jean.dupont\Desktop`}}
	r := New(src, dst)
	cases := map[string]string{
		`C:\Users\jdupont\Documents\Factures\a.pdf`: `C:\Users\jean.dupont\OneDrive - ACME\Documents\Factures\a.pdf`,
		`c:\users\JDUPONT\AppData\Roaming\x.ini`:    `C:\Users\jean.dupont\AppData\Roaming\x.ini`,
		`\\fs01\redir\jdupont\Bureau\note.txt`:      `C:\Users\jean.dupont\Desktop\note.txt`,
		`C:\Users\jdupont\.ssh\config`:              `C:\Users\jean.dupont\.ssh\config`,
		`C:\Users\jdupont`:                          `C:\Users\jean.dupont`,
	}
	for in, want := range cases {
		if got, ok := r.Path(in); !ok || got != want {
			t.Errorf("%s → %s (attendu %s)", in, got, want)
		}
	}
	if _, ok := r.Path(`C:\Users\jdupontX\a`); ok {
		t.Error("préfixe partiel accepté")
	}
	if got := r.Text(`IdentityFile C:\Users\JDupont\.ssh\id_ed25519`); got != `IdentityFile C:\Users\jean.dupont\.ssh\id_ed25519` {
		t.Error(got)
	}
}
