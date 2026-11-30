//go:build !windows

package collect

import (
	"runtime"
	"time"

	"github.com/maxb1906/etabli/pkg/winutil"
)

// NewSystem renvoie, hors Windows, un accès qui signale chaque mesure comme
// indisponible.
func NewSystem() System { return noSystem{} }

type noSystem struct{}

func (noSystem) LastBootTime() (time.Time, error)           { return time.Time{}, winutil.ErrNotWindows }
func (noSystem) Uptime() time.Duration                      { return 0 }
func (noSystem) Processes() ([]ProcSample, error)           { return nil, winutil.ErrNotWindows }
func (noSystem) Memory() (MemInfo, error)                   { return MemInfo{}, winutil.ErrNotWindows }
func (noSystem) StartupFolders() []StartupFile              { return nil }
func (noSystem) LogonTasks() ([]LogonTask, error)           { return nil, winutil.ErrNotWindows }
func (noSystem) Reliability(time.Time) ([]RelRecord, error) { return nil, winutil.ErrNotWindows }
func (noSystem) StabilityIndex() (float64, error)           { return 0, winutil.ErrNotWindows }
func (noSystem) DriverInfo(string) (DriverInfo, error)      { return DriverInfo{}, winutil.ErrNotWindows }
func (noSystem) Reachable(string) bool                      { return false }
func (noSystem) MinidumpDir() string                        { return "/nonexistent/Minidump" }
func (noSystem) NumCPU() int                                { return runtime.NumCPU() }
