package probe

import (
	"sort"
	"strings"

	"github.com/maxb1906/releve/inventory"
	"github.com/maxb1906/socle/v2/winutil"
)

// UninstallKeys sont les emplacements des programmes installés.
var UninstallKeys = []struct {
	Root  winutil.Root
	Path  string
	Label string
}{
	{winutil.HKLM, `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall`, "HKLM"},
	{winutil.HKLM, `SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall`, "Wow6432"},
	{winutil.HKCU, `Software\Microsoft\Windows\CurrentVersion\Uninstall`, "HKCU"},
}

const appxRepo = `Software\Classes\Local Settings\Software\Microsoft\Windows\CurrentVersion\AppModel\Repository\Packages`

// ReadApps lit les programmes installés (Uninstall HKLM/HKCU/Wow6432) et les
// paquets Appx de l'utilisateur.
func ReadApps(reg winutil.Registry) ([]App, error) {
	var out []App
	found := false
	for _, k := range UninstallKeys {
		subs, err := reg.Subkeys(k.Root, k.Path)
		if err != nil {
			continue
		}
		found = true
		for _, s := range subs {
			key := k.Path + `\` + s
			name, _ := winutil.GetString(reg, k.Root, key, "DisplayName")
			if name == "" {
				continue
			}
			ver, _ := winutil.GetString(reg, k.Root, key, "DisplayVersion")
			pub, _ := winutil.GetString(reg, k.Root, key, "Publisher")
			out = append(out, App{Name: name, Version: ver, Publisher: pub, Source: k.Label})
		}
	}
	if pkgs, err := reg.Subkeys(winutil.HKCU, appxRepo); err == nil {
		found = true
		for _, full := range pkgs {
			parts := strings.Split(full, "_")
			if len(parts) < 2 {
				continue
			}
			out = append(out, App{Name: parts[0], Version: parts[1], Source: "Appx"})
		}
	}
	if !found {
		return nil, winutil.ErrNotFound
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out, nil
}

// FromInventory convertit l'inventaire de Relevé (releve/inventory) en
// programmes installés, triés par nom ; les composants masqués sont ignorés
// (comme dans « Applications et fonctionnalités »).
func FromInventory(sw []inventory.Software) []App {
	var out []App
	for _, x := range sw {
		if x.Hidden || x.Name == "" {
			continue
		}
		src := "Relevé:" + x.Kind
		if x.Kind == "appx" {
			src = "Appx"
		}
		out = append(out, App{Name: x.Name, Version: x.Version, Publisher: x.Publisher, Source: src})
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out
}
