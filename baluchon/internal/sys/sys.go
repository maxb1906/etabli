// Package sys donne à Baluchon accès aux API Windows : utilisateurs et
// ruches, Wi-Fi (wlanapi), lecteurs réseau (WNetAddConnection2), imprimantes
// (winspool), processus, ACL, fond d'écran, clichés VSS.
package sys

import (
	"io/fs"

	"github.com/maxb1906/etabli/baluchon/internal/model"
)

// System regroupe les opérations système.
type System interface {
	// Current renvoie l'utilisateur courant.
	Current() (model.User, error)
	// Users liste les profils du poste (administrateur pour les autres).
	Users() ([]model.User, error)
	// Open prépare un utilisateur hors session (chargement de sa ruche) ;
	// release décharge la ruche.
	Open(sid string) (u model.User, release func(), err error)
	WifiProfiles() ([]model.Wifi, error)
	WifiNames() ([]string, error)
	SetWifi(xml string) error
	MapDrive(letter, remote, user string) error
	AddPrinter(name string) error
	SetDefaultPrinter(name string) error
	Printers() (network, local []string, err error)
	Running(images []string) []string
	CloseApps(images []string) error
	Reachable(host string) bool
	RestrictACL(path, sid string) error
	SetWallpaper(path string) error
	// Shadow crée un cliché du volume ; mapper convertit un chemin.
	Shadow(volume string) (mapper func(string) string, release func(), err error)
	Placeholder(info fs.FileInfo) bool
}
