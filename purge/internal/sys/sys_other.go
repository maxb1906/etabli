//go:build !windows

package sys

import (
	"context"
	"os"
	"path/filepath"
	"time"

	"github.com/maxb1906/etabli/pkg/winutil"
)

// New renvoie, hors Windows, un accès dont les opérations échouent
// (ErrNotWindows) ; les chemins pointent vers PURGE_ROOT ou le dossier
// temporaire pour que les simulations restent possibles.
func New() System { return noSys{} }

type noSys struct{}

var errNW = winutil.ErrNotWindows

func (noSys) Paths() Paths {
	root := os.Getenv("PURGE_ROOT")
	if root == "" {
		root = filepath.Join(os.TempDir(), "purge-simulation")
	}
	return Paths{Windows: filepath.Join(root, "Windows"), SystemDrive: root, ProgramData: filepath.Join(root, "ProgramData"),
		ProgramFiles: []string{filepath.Join(root, "Program Files")}, UsersDir: filepath.Join(root, "Users"),
		UserTemp: filepath.Join(root, "Temp"), UserLocalApp: filepath.Join(root, "Local"), UserRoamApp: filepath.Join(root, "Roaming"),
		UserProfile: filepath.Join(root, "Users", "courant"), DataDir: filepath.Join(root, "ProgramData", "Purge")}
}
func (noSys) CurrentUserSID() string                    { return "" }
func (noSys) ResolveSID(string) (string, bool)          { return "", false }
func (noSys) DeleteProfileWMI(string) error             { return errNW }
func (noSys) ServiceState(string) (string, error)       { return "", errNW }
func (noSys) StopService(context.Context, string) error { return errNW }
func (noSys) StartService(string) error                 { return errNW }
func (noSys) DeleteService(string) error                { return errNW }
func (noSys) KillProcess(string) (int, error)           { return 0, errNW }
func (noSys) StartProcess(string, ...string) error      { return errNW }
func (noSys) Tasks() ([]Task, error)                    { return nil, errNW }
func (noSys) TaskXML(string) (string, error)            { return "", errNW }
func (noSys) DeleteTask(string) error                   { return errNW }
func (noSys) RegisterTask(string, string) error         { return errNW }
func (noSys) MiniFilters() ([]string, error)            { return nil, errNW }
func (noSys) WFPProviders() ([]string, error)           { return nil, errNW }
func (noSys) SecurityCenterAV() ([]AVEntry, error)      { return nil, errNW }
func (noSys) DeleteSecurityCenterAV(string) error       { return errNW }
func (noSys) FreeSpace(string) (uint64, error)          { return 0, errNW }
func (noSys) Run(context.Context, time.Duration, string, ...string) (winutil.CmdOutput, error) {
	return winutil.CmdOutput{}, errNW
}
