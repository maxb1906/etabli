//go:build !windows

package sys

import (
	"io/fs"
	"os"
	"path/filepath"

	"github.com/maxb1906/etabli/baluchon/internal/model"
	"github.com/maxb1906/etabli/pkg/winutil"
)

// New renvoie, hors Windows, un accès réduit : l'utilisateur courant pointe
// vers BALUCHON_PROFILE (ou le dossier personnel), le reste est indisponible.
func New() System { return noSys{} }

type noSys struct{}

var errNW = winutil.ErrNotWindows

func (noSys) Current() (model.User, error) {
	home := os.Getenv("BALUCHON_PROFILE")
	if home == "" {
		home, _ = os.UserHomeDir()
	}
	u := model.User{Name: "local\\" + filepath.Base(home), Profile: home, Current: true, Reg: model.UserReg{Reg: winutil.SystemRegistry(), Root: winutil.HKCU}}
	u.FillFromHive()
	return u, nil
}
func (noSys) Users() ([]model.User, error)            { return nil, errNW }
func (noSys) Open(string) (model.User, func(), error) { return model.User{}, nil, errNW }
func (noSys) WifiProfiles() ([]model.Wifi, error)     { return nil, errNW }
func (noSys) WifiNames() ([]string, error)            { return nil, errNW }
func (noSys) SetWifi(string) error                    { return errNW }
func (noSys) MapDrive(string, string, string) error   { return errNW }
func (noSys) AddPrinter(string) error                 { return errNW }
func (noSys) SetDefaultPrinter(string) error          { return errNW }
func (noSys) Printers() ([]string, []string, error)   { return nil, nil, errNW }
func (noSys) Running([]string) []string               { return nil }
func (noSys) CloseApps([]string) error                { return errNW }
func (noSys) Reachable(string) bool                   { return false }
func (noSys) RestrictACL(p, _ string) error {
	mode := os.FileMode(0o600)
	if st, err := os.Stat(p); err == nil && st.IsDir() {
		mode = 0o700
	}
	return os.Chmod(p, mode)
}
func (noSys) SetWallpaper(string) error    { return errNW }
func (noSys) Placeholder(fs.FileInfo) bool { return false }
func (noSys) Shadow(string) (func(string) string, func(), error) {
	return nil, nil, errNW
}
