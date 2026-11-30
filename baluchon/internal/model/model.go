// Package model contient les types partagés de Baluchon : utilisateur
// source ou cible (profil, dossiers connus, ruche), profils Wi-Fi.
package model

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/maxb1906/etabli/pkg/winutil"
)

// Dossiers connus, toujours désignés par GUID (jamais par nom : Windows
// dans une autre langue, dossiers redirigés).
const (
	FolderDesktop   = "{B4BFCC3A-DB2C-424C-B029-7FE99A87C641}"
	FolderDocuments = "{FDD39AD0-238F-46AF-ADB4-6C85480369C7}"
	FolderPictures  = "{33E28130-4E1E-4676-835A-98395C3BC3BB}"
	FolderDownloads = "{374DE290-123F-4565-9164-39C4925E467B}"
	FolderVideos    = "{18989B1D-99B5-455B-841C-AB7C74E4DDFC}"
	FolderMusic     = "{4BD8D571-6D19-48D3-BE97-422220080E43}"
)

// KnownFolders liste les dossiers capturés, dans l'ordre d'affichage, avec
// le nom de leur valeur dans « User Shell Folders ».
var KnownFolders = []struct {
	GUID, Value, Label string
}{
	{FolderDesktop, "Desktop", "Bureau"},
	{FolderDocuments, "Personal", "Documents"},
	{FolderPictures, "My Pictures", "Images"},
	{FolderDownloads, FolderDownloads, "Téléchargements"},
	{FolderVideos, "My Video", "Vidéos"},
	{FolderMusic, "My Music", "Musique"},
}

// UserReg désigne la ruche d'un utilisateur : HKCU pour l'utilisateur
// courant, HKU\<SID> (session ouverte) ou HKU\Baluchon_<SID> (ruche chargée).
type UserReg struct {
	Reg    winutil.Registry
	Root   winutil.Root
	Prefix string
}

func (u UserReg) path(p string) string {
	if u.Prefix == "" {
		return p
	}
	return u.Prefix + `\` + p
}

// Get lit une valeur.
func (u UserReg) Get(p, name string) (winutil.Value, error) {
	return u.Reg.Get(u.Root, u.path(p), name)
}

// String lit une valeur texte.
func (u UserReg) String(p, name string) string {
	s, _ := winutil.GetString(u.Reg, u.Root, u.path(p), name)
	return s
}

// Subkeys liste les sous-clés.
func (u UserReg) Subkeys(p string) ([]string, error) { return u.Reg.Subkeys(u.Root, u.path(p)) }

// Values liste les valeurs.
func (u UserReg) Values(p string) ([]winutil.Value, error) { return u.Reg.Values(u.Root, u.path(p)) }

// Set écrit une valeur.
func (u UserReg) Set(p string, v winutil.Value) error { return u.Reg.Set(u.Root, u.path(p), v) }

// Exists indique si la clé existe.
func (u UserReg) Exists(p string) bool { return u.Reg.Exists(u.Root, u.path(p)) }

// User est un utilisateur source ou cible.
type User struct {
	Name         string            `json:"nom"`
	SID          string            `json:"sid"`
	Profile      string            `json:"profil"`
	AppData      string            `json:"appdata"`
	LocalAppData string            `json:"localappdata"`
	Folders      map[string]string `json:"dossiers"` // GUID → chemin
	Current      bool              `json:"courant"`
	Reg          UserReg           `json:"-"`
}

// Short renvoie le nom sans domaine.
func (u User) Short() string {
	if i := strings.LastIndex(u.Name, `\`); i >= 0 {
		return u.Name[i+1:]
	}
	return u.Name
}

const shellFolders = `Software\Microsoft\Windows\CurrentVersion\Explorer\User Shell Folders`

// expandProfile développe %USERPROFILE%, %USERNAME%, %APPDATA%… pour un
// utilisateur qui n'est pas forcément l'utilisateur courant.
func expandProfile(v, profile, name string) string {
	repl := map[string]string{"%userprofile%": profile, "%username%": name, "%systemdrive%": os.Getenv("SystemDrive")}
	low := strings.ToLower(v)
	for k, r := range repl {
		if i := strings.Index(low, k); i >= 0 {
			v = v[:i] + r + v[i+len(k):]
			low = strings.ToLower(v)
		}
	}
	return v
}

// FillFromHive complète AppData, LocalAppData et les dossiers connus à
// partir de « User Shell Folders » de la ruche (utilisateur hors session).
func (u *User) FillFromHive() {
	get := func(name, def string) string {
		v := u.Reg.String(shellFolders, name)
		if v == "" {
			return def
		}
		return filepath.Clean(expandProfile(v, u.Profile, u.Short()))
	}
	u.AppData = get("AppData", filepath.Join(u.Profile, "AppData", "Roaming"))
	u.LocalAppData = get("Local AppData", filepath.Join(u.Profile, "AppData", "Local"))
	defaults := map[string]string{FolderDesktop: "Desktop", FolderDocuments: "Documents", FolderPictures: "Pictures", FolderDownloads: "Downloads", FolderVideos: "Videos", FolderMusic: "Music"}
	if u.Folders == nil {
		u.Folders = map[string]string{}
	}
	for _, kf := range KnownFolders {
		if u.Folders[kf.GUID] == "" {
			u.Folders[kf.GUID] = get(kf.Value, filepath.Join(u.Profile, defaults[kf.GUID]))
		}
	}
}

// Wifi est un profil Wi-Fi (le XML peut contenir la clé en clair : il ne
// quitte jamais l'archive chiffrée).
type Wifi struct {
	Name   string `json:"nom"`
	XML    string `json:"xml"`
	HasKey bool   `json:"cle"`
	EAP    bool   `json:"eap"`
}
