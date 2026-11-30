//go:build !windows

package probe

import (
	"context"
	"time"

	"github.com/maxb1906/etabli/pkg/winutil"
)

// New renvoie, hors Windows, une sonde dont chaque lecture est
// indisponible (les contrôles passent en « erreur » avec la raison).
func New() Probe { return noProbe{} }

type noProbe struct{}

var errNW = winutil.ErrNotWindows

func (noProbe) Hostname() string                                    { return "" }
func (noProbe) Admin() bool                                         { return false }
func (noProbe) DSReg() (DSReg, error)                               { return DSReg{}, errNW }
func (noProbe) ComputerDN() (string, error)                         { return "", errNW }
func (noProbe) Enrollments() ([]Enrollment, error)                  { return nil, errNW }
func (noProbe) SecureChannel(context.Context) (bool, string, error) { return false, "", errNW }
func (noProbe) WindowsLicense() (WinLicense, error)                 { return WinLicense{}, errNW }
func (noProbe) Office() (OfficeInfo, error)                         { return OfficeInfo{}, errNW }
func (noProbe) Services() ([]Service, error)                        { return nil, errNW }
func (noProbe) Apps() ([]App, error)                                { return nil, errNW }
func (noProbe) FileVersion(string) (string, bool)                   { return "", false }
func (noProbe) FileExists(string) bool                              { return false }
func (noProbe) AntiVirus() ([]AV, error)                            { return nil, errNW }
func (noProbe) Defender() (Defender, error)                         { return Defender{}, errNW }
func (noProbe) IsServer() bool                                      { return false }
func (noProbe) Resolve(context.Context, string) ([]string, error)   { return nil, errNW }
func (noProbe) ResolveSRV(context.Context, string) ([]string, error) {
	return nil, errNW
}
func (noProbe) DomainController(string) (string, error) { return "", errNW }
func (noProbe) TimeOffset(context.Context, string) (time.Duration, error) {
	return 0, errNW
}
func (noProbe) ProxyWinHTTP() (Proxy, error)                     { return Proxy{}, errNW }
func (noProbe) ProxyUser() (Proxy, error)                        { return Proxy{}, errNW }
func (noProbe) Printers() ([]Printer, error)                     { return nil, errNW }
func (noProbe) Build() (int, int)                                { return 0, 0 }
func (noProbe) LastUpdate() (time.Time, error)                   { return time.Time{}, errNW }
func (noProbe) RebootPending() []string                          { return nil }
func (noProbe) MissingUpdates(context.Context) ([]string, error) { return nil, errNW }
func (noProbe) BitLocker(string) (BitLocker, error)              { return BitLocker{}, errNW }
func (noProbe) SecureBoot() (bool, error)                        { return false, errNW }
func (noProbe) TPM() (TPM, error)                                { return TPM{}, errNW }
func (noProbe) LocalAdmins() ([]string, error)                   { return nil, errNW }
func (noProbe) LAPS() (LAPS, error)                              { return LAPS{}, errNW }
func (noProbe) Firewall() (map[string]bool, error)               { return nil, errNW }
func (noProbe) PnPErrors() ([]Device, error)                     { return nil, errNW }
func (noProbe) Disk(string) (uint64, uint64, error)              { return 0, 0, errNW }
func (noProbe) RAM() (uint64, error)                             { return 0, errNW }
func (noProbe) Registry() winutil.Registry                       { return winutil.SystemRegistry() }
func (noProbe) RunScript(context.Context, string, time.Duration) (int, string, error) {
	return 0, "", errNW
}
