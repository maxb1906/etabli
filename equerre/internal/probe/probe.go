// Package probe lit l'état du poste pour les contrôles d'Équerre, en
// lecture seule stricte. L'implémentation Windows est dans probe_windows.go ;
// les tests utilisent une sonde factice.
package probe

import (
	"context"
	"strings"
	"time"

	"github.com/maxb1906/etabli/pkg/winutil"
)

// DSReg est l'état de jonction issu de « dsregcmd /status ».
type DSReg struct {
	DomainJoined     bool
	AzureAdJoined    bool
	EnterpriseJoined bool
	DomainName       string
	TenantName       string
	MDMUrl           string
}

// ParseDSReg lit la sortie texte de dsregcmd /status (clés non traduites).
func ParseDSReg(out string) DSReg {
	var d DSReg
	for _, line := range strings.Split(out, "\n") {
		k, v, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		k, v = strings.TrimSpace(k), strings.TrimSpace(v)
		yes := strings.EqualFold(v, "YES")
		switch k {
		case "DomainJoined":
			d.DomainJoined = yes
		case "AzureAdJoined":
			d.AzureAdJoined = yes
		case "EnterpriseJoined":
			d.EnterpriseJoined = yes
		case "DomainName":
			d.DomainName = v
		case "TenantName":
			d.TenantName = v
		case "MdmUrl":
			d.MDMUrl = v
		}
	}
	return d
}

// Enrollment est une inscription MDM (HKLM\SOFTWARE\Microsoft\Enrollments).
type Enrollment struct {
	Provider string
	UPN      string
}

// WinLicense décrit la licence Windows.
type WinLicense struct {
	Name        string
	Description string
	Status      int // 1 = sous licence (activé)
}

// OfficeInfo décrit Microsoft 365 Apps (Click-to-Run).
type OfficeInfo struct {
	Installed bool
	Version   string
	Channel   string // Current, MonthlyEnterprise, SemiAnnual…
	Platform  string // x64 | x86
	Products  string
	// Licence : subscription | shared | device | volume | none, et activée
	// (nil = indéterminé).
	LicenseMode string
	Activated   *bool
	Detail      string
}

// Service décrit un service Windows.
type Service struct {
	Name      string
	Display   string
	State     string // running | stopped | …
	StartType string // auto | manual | disabled | boot | system
	Path      string
}

// App est un logiciel installé.
type App struct {
	Name      string
	Version   string
	Publisher string
	Source    string // HKLM, HKCU, Wow6432, Appx
}

// AV est un produit de SecurityCenter2.
type AV struct {
	Name      string
	State     uint32
	Path      string
	Enabled   bool
	UpToDate  bool
	Timestamp string
}

// DecodeAVState décode productState : bits 12-15 = activé (1), bits 4-7 =
// signatures (0 = à jour).
func DecodeAVState(state uint32) (enabled, upToDate bool) {
	return (state>>12)&0xF == 1, (state>>4)&0xF == 0
}

// Defender décrit MSFT_MpComputerStatus.
type Defender struct {
	Available          bool
	AntivirusEnabled   bool
	RealTimeProtection bool
	SignatureAgeDays   int
}

// Proxy décrit une configuration de proxy.
type Proxy struct {
	Direct     bool
	Server     string
	Bypass     string
	AutoConfig string
	AutoDetect bool
}

// Printer est une imprimante.
type Printer struct {
	Name    string
	Default bool
}

// BitLocker décrit un volume chiffré.
type BitLocker struct {
	Present    bool
	Protection int // 1 = protection active
	Percentage float64
	// Sauvegarde de la clé : "ad", "entra", "" (non détectée).
	Backups []string
}

// TPM décrit la puce TPM.
type TPM struct {
	Present     bool
	Enabled     bool
	Activated   bool
	SpecVersion string // « 2.0, 0, 1.59 »
}

// LAPS décrit la configuration LAPS.
type LAPS struct {
	Mode   string // windows | legacy | none
	Detail string
}

// Device est un périphérique en erreur.
type Device struct {
	Name string
	Code uint32
}

// Probe donne accès à l'état du poste.
type Probe interface {
	Hostname() string
	Admin() bool
	DSReg() (DSReg, error)
	ComputerDN() (string, error)
	Enrollments() ([]Enrollment, error)
	SecureChannel(ctx context.Context) (bool, string, error)
	WindowsLicense() (WinLicense, error)
	Office() (OfficeInfo, error)
	Services() ([]Service, error)
	Apps() ([]App, error)
	FileVersion(path string) (string, bool)
	FileExists(path string) bool
	AntiVirus() ([]AV, error)
	Defender() (Defender, error)
	IsServer() bool
	Resolve(ctx context.Context, name string) ([]string, error)
	ResolveSRV(ctx context.Context, name string) ([]string, error)
	DomainController(domain string) (string, error)
	TimeOffset(ctx context.Context, server string) (time.Duration, error)
	ProxyWinHTTP() (Proxy, error)
	ProxyUser() (Proxy, error)
	Printers() ([]Printer, error)
	Build() (int, int)
	LastUpdate() (time.Time, error)
	RebootPending() []string
	MissingUpdates(ctx context.Context) ([]string, error)
	BitLocker(drive string) (BitLocker, error)
	SecureBoot() (bool, error)
	TPM() (TPM, error)
	LocalAdmins() ([]string, error)
	LAPS() (LAPS, error)
	Firewall() (map[string]bool, error) // domaine, prive, public
	PnPErrors() ([]Device, error)
	Disk(drive string) (free, total uint64, err error)
	RAM() (uint64, error)
	Registry() winutil.Registry
	RunScript(ctx context.Context, script string, timeout time.Duration) (int, string, error)
}

// ParseWinHTTP décode la valeur binaire WinHttpSettings
// (HKLM\…\Internet Settings\Connections) : version, compteur, drapeaux
// (bit 2 = proxy), longueur + serveur, longueur + liste d'exclusion.
func ParseWinHTTP(b []byte) Proxy {
	u32 := func(off int) (uint32, bool) {
		if off+4 > len(b) {
			return 0, false
		}
		return uint32(b[off]) | uint32(b[off+1])<<8 | uint32(b[off+2])<<16 | uint32(b[off+3])<<24, true
	}
	flags, ok := u32(8)
	if !ok {
		return Proxy{Direct: true}
	}
	n, _ := u32(12)
	off := 16
	server := ""
	if off+int(n) <= len(b) {
		server = string(b[off : off+int(n)])
	}
	off += int(n)
	bn, _ := u32(off)
	bypass := ""
	if off+4+int(bn) <= len(b) {
		bypass = string(b[off+4 : off+4+int(bn)])
	}
	if flags&2 == 0 || server == "" {
		return Proxy{Direct: true}
	}
	return Proxy{Server: server, Bypass: bypass}
}

// ParseStripchart lit la dernière mesure de « w32tm /stripchart /dataonly » :
// « 10:15:02, +00.0123456s ».
func ParseStripchart(out string) (time.Duration, bool) {
	var found bool
	var d time.Duration
	for _, line := range strings.Split(out, "\n") {
		_, v, ok := strings.Cut(line, ",")
		if !ok {
			continue
		}
		v = strings.TrimSpace(v)
		if !strings.HasSuffix(v, "s") {
			continue
		}
		if x, err := time.ParseDuration(strings.TrimPrefix(v, "+")); err == nil {
			d, found = x, true
		}
	}
	return d, found
}
