//go:build windows

package probe

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/go-ole/go-ole"
	"github.com/go-ole/go-ole/oleutil"
	"github.com/maxb1906/releve/inventory"
	"github.com/maxb1906/socle/v2/winutil"
	"golang.org/x/sys/windows"
)

var (
	modnetapi32                 = windows.NewLazySystemDLL("netapi32.dll")
	procDsGetDcNameW            = modnetapi32.NewProc("DsGetDcNameW")
	procNetLocalGroupGetMembers = modnetapi32.NewProc("NetLocalGroupGetMembers")
	procNetApiBufferFree        = modnetapi32.NewProc("NetApiBufferFree")
	modwinspool                 = windows.NewLazySystemDLL("winspool.drv")
	procEnumPrintersW           = modwinspool.NewProc("EnumPrintersW")
	procGetDefaultPrinterW      = modwinspool.NewProc("GetDefaultPrinterW")
	procGetComputerObjectNameW  = windows.NewLazySystemDLL("secur32.dll").NewProc("GetComputerObjectNameW")
)

// System est la sonde Windows.
type System struct {
	reg  winutil.Registry
	run  winutil.Runner
	once struct {
		apps, svcs, dsreg sync.Once
	}
	apps     []App
	appsErr  error
	svcs     []Service
	svcsErr  error
	dsreg    DSReg
	dsregErr error
}

// New crée la sonde Windows.
func New() Probe { return &System{reg: winutil.SystemRegistry(), run: winutil.ExecRunner{}} }

func sys32(exe string) string { return filepath.Join(os.Getenv("SystemRoot"), "System32", exe) }

func (s *System) Hostname() string { h, _ := os.Hostname(); return strings.ToUpper(h) }

func (s *System) Admin() bool { return winutil.IsAdmin() }

func (s *System) Registry() winutil.Registry { return s.reg }

func (s *System) DSReg() (DSReg, error) {
	s.once.dsreg.Do(func() {
		out, err := s.run.Run(context.Background(), 30*time.Second, sys32("dsregcmd.exe"), "/status")
		if err != nil {
			s.dsregErr = err
			return
		}
		s.dsreg = ParseDSReg(string(out.Stdout))
	})
	return s.dsreg, s.dsregErr
}

func (s *System) ComputerDN() (string, error) {
	const nameFullyQualifiedDN = 1
	n := uint32(1024)
	buf := make([]uint16, n)
	r, _, e := procGetComputerObjectNameW.Call(nameFullyQualifiedDN, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&n)))
	if r == 0 {
		return "", e
	}
	return windows.UTF16ToString(buf), nil
}

func (s *System) Enrollments() ([]Enrollment, error) {
	const base = `SOFTWARE\Microsoft\Enrollments`
	keys, err := s.reg.Subkeys(winutil.HKLM, base)
	if err != nil {
		return nil, err
	}
	var out []Enrollment
	for _, k := range keys {
		prov, _ := winutil.GetString(s.reg, winutil.HKLM, base+`\`+k, "ProviderID")
		upn, _ := winutil.GetString(s.reg, winutil.HKLM, base+`\`+k, "UPN")
		if prov != "" {
			out = append(out, Enrollment{Provider: prov, UPN: upn})
		}
	}
	return out, nil
}

func (s *System) SecureChannel(ctx context.Context) (bool, string, error) {
	domain, typ := winutil.JoinInfo()
	if typ != winutil.JoinDomain {
		return false, "", errors.New("poste hors domaine")
	}
	out, err := s.run.Run(ctx, 45*time.Second, sys32("nltest.exe"), "/sc_query:"+domain)
	if err != nil {
		return false, "", err
	}
	text := string(out.Stdout)
	ok := out.Code == 0 && strings.Contains(text, "NERR_Success")
	var detail []string
	for _, l := range strings.Split(text, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			detail = append(detail, l)
		}
	}
	return ok, strings.Join(detail, " | "), nil
}

func (s *System) WindowsLicense() (WinLicense, error) {
	var rows []struct {
		Name          string
		Description   string
		LicenseStatus uint32
	}
	q := "SELECT Name, Description, LicenseStatus FROM SoftwareLicensingProduct WHERE ApplicationID='55c92734-d682-4d71-983e-d6ec3f16059f' AND PartialProductKey IS NOT NULL"
	if err := winutil.WMIQuery("", q, &rows); err != nil {
		return WinLicense{}, err
	}
	if len(rows) == 0 {
		return WinLicense{}, errors.New("aucune licence Windows installée")
	}
	best := rows[0]
	for _, r := range rows {
		if r.LicenseStatus == 1 {
			best = r
		}
	}
	return WinLicense{Name: best.Name, Description: best.Description, Status: int(best.LicenseStatus)}, nil
}

var officeChannels = map[string]string{
	"492350f6-3a01-4f97-b9c0-c7c6ddf67d60": "Current",
	"55336b82-a18d-4dd6-b5f6-9e5095c314a6": "MonthlyEnterprise",
	"7ffbc6bf-bc32-4f92-8982-f9dd17fd3114": "SemiAnnual",
	"b8f9b850-328d-4355-9145-c59439a0c4cf": "SemiAnnualPreview",
	"64256afe-f5d9-4f86-8936-8840a6a4f5be": "CurrentPreview",
	"5440fd1f-7ecb-4221-8110-145efaa6372f": "Beta",
}

// ChannelFromURL déduit le canal d'Office de l'URL CDN.
func ChannelFromURL(u string) string {
	for guid, ch := range officeChannels {
		if strings.Contains(strings.ToLower(u), guid) {
			return ch
		}
	}
	return u
}

func (s *System) Office() (OfficeInfo, error) {
	const cfg = `SOFTWARE\Microsoft\Office\ClickToRun\Configuration`
	var o OfficeInfo
	if !s.reg.Exists(winutil.HKLM, cfg) {
		return o, nil
	}
	o.Installed = true
	o.Version, _ = winutil.GetString(s.reg, winutil.HKLM, cfg, "VersionToReport")
	o.Platform, _ = winutil.GetString(s.reg, winutil.HKLM, cfg, "Platform")
	o.Products, _ = winutil.GetString(s.reg, winutil.HKLM, cfg, "ProductReleaseIds")
	ch, _ := winutil.GetString(s.reg, winutil.HKLM, cfg, "UpdateChannel")
	if ch == "" {
		ch, _ = winutil.GetString(s.reg, winutil.HKLM, cfg, "CDNBaseUrl")
	}
	o.Channel = ChannelFromURL(ch)
	if v, _ := winutil.GetString(s.reg, winutil.HKLM, cfg, "SharedComputerLicensing"); v == "1" {
		o.LicenseMode, o.Detail = "shared", "activation partagée (SharedComputerLicensing=1)"
		return o, nil
	}
	if strings.Contains(strings.ToLower(o.Products), "volume") {
		o.LicenseMode = "volume"
		if ospp := findOSPP(); ospp != "" {
			out, err := s.run.Run(context.Background(), time.Minute, sys32("cscript.exe"), "//nologo", ospp, "/dstatus")
			if err == nil {
				act := strings.Contains(string(out.Stdout), "---LICENSED---")
				o.Activated = &act
				o.Detail = "ospp.vbs /dstatus"
			}
		}
		return o, nil
	}
	const vnext = `Software\Microsoft\Office\16.0\Common\Licensing\LicensingNext`
	if vals, err := s.reg.Values(winutil.HKCU, vnext); err == nil && len(vals) > 0 {
		o.LicenseMode = "subscription"
		act := false
		for _, v := range vals {
			if v.Type == winutil.RegDWORD && (v.Int == 2 || v.Int == 3) {
				act = true
			}
		}
		if act {
			o.Activated = &act
		}
		o.Detail = "LicensingNext (HKCU)"
		return o, nil
	}
	o.LicenseMode, o.Detail = "none", "aucune licence lisible pour cet utilisateur"
	return o, nil
}

func findOSPP() string {
	for _, pf := range []string{os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)")} {
		p := filepath.Join(pf, "Microsoft Office", "Office16", "OSPP.VBS")
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}

func startType(n uint64) string {
	switch n {
	case 0:
		return "boot"
	case 1:
		return "system"
	case 2:
		return "auto"
	case 3:
		return "manual"
	case 4:
		return "disabled"
	}
	return strconv.FormatUint(n, 10)
}

func (s *System) Services() ([]Service, error) {
	s.once.svcs.Do(func() { s.svcs, s.svcsErr = s.enumServices() })
	return s.svcs, s.svcsErr
}

func (s *System) enumServices() ([]Service, error) {
	h, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT|windows.SC_MANAGER_ENUMERATE_SERVICE)
	if err != nil {
		return nil, err
	}
	defer windows.CloseServiceHandle(h)
	var needed, count, resume uint32
	buf := make([]byte, 256*1024)
	var out []Service
	for {
		err := windows.EnumServicesStatusEx(h, windows.SC_ENUM_PROCESS_INFO, windows.SERVICE_WIN32|windows.SERVICE_DRIVER, windows.SERVICE_STATE_ALL, &buf[0], uint32(len(buf)), &needed, &count, &resume, nil)
		if err != nil && err != windows.ERROR_MORE_DATA {
			return nil, err
		}
		entries := unsafe.Slice((*windows.ENUM_SERVICE_STATUS_PROCESS)(unsafe.Pointer(&buf[0])), count)
		for _, e := range entries {
			name := windows.UTF16PtrToString(e.ServiceName)
			sv := Service{Name: name, Display: windows.UTF16PtrToString(e.DisplayName), State: stateName(e.ServiceStatusProcess.CurrentState)}
			key := `SYSTEM\CurrentControlSet\Services\` + name
			if st, ok := winutil.GetInt(s.reg, winutil.HKLM, key, "Start"); ok {
				sv.StartType = startType(st)
			}
			sv.Path, _ = winutil.GetString(s.reg, winutil.HKLM, key, "ImagePath")
			out = append(out, sv)
		}
		if err == nil {
			break
		}
		if needed > uint32(len(buf)) {
			buf = make([]byte, needed)
		}
	}
	return out, nil
}

func stateName(st uint32) string {
	switch st {
	case windows.SERVICE_RUNNING:
		return "running"
	case windows.SERVICE_STOPPED:
		return "stopped"
	case windows.SERVICE_START_PENDING:
		return "start_pending"
	case windows.SERVICE_STOP_PENDING:
		return "stop_pending"
	case windows.SERVICE_PAUSED:
		return "paused"
	}
	return "unknown"
}

// Apps lit les logiciels installés avec la collecte de Relevé (entrées de
// désinstallation fusionnées avec l'API Windows Installer, paquets Appx) :
// un seul inventaire pour les suites ; repli sur la lecture directe du
// registre si Relevé ne trouve rien.
func (s *System) Apps() ([]App, error) {
	s.once.apps.Do(func() {
		sw, _ := inventory.InstalledSoftware(context.Background())
		if len(sw) == 0 {
			s.apps, s.appsErr = ReadApps(s.reg)
			return
		}
		s.apps = FromInventory(sw)
	})
	return s.apps, s.appsErr
}

func (s *System) FileVersion(path string) (string, bool) {
	fv, err := winutil.GetFileVersion(os.ExpandEnv(path))
	if err != nil {
		return "", false
	}
	return fv.FileVersion, true
}

func (s *System) FileExists(path string) bool {
	_, err := os.Stat(expandWin(path))
	return err == nil
}

// expandWin développe les variables %VAR%.
func expandWin(p string) string {
	for {
		i := strings.Index(p, "%")
		if i < 0 {
			return p
		}
		j := strings.Index(p[i+1:], "%")
		if j < 0 {
			return p
		}
		name := p[i+1 : i+1+j]
		p = p[:i] + os.Getenv(name) + p[i+2+j:]
	}
}

func (s *System) AntiVirus() ([]AV, error) {
	var rows []struct {
		DisplayName            string
		ProductState           uint32
		PathToSignedProductExe string
		Timestamp              string
	}
	if err := winutil.WMIQuery(`root\SecurityCenter2`, "SELECT displayName, productState, pathToSignedProductExe, timestamp FROM AntiVirusProduct", &rows); err != nil {
		return nil, err
	}
	var out []AV
	for _, r := range rows {
		en, up := DecodeAVState(r.ProductState)
		out = append(out, AV{Name: r.DisplayName, State: r.ProductState, Path: r.PathToSignedProductExe, Enabled: en, UpToDate: up, Timestamp: r.Timestamp})
	}
	return out, nil
}

func (s *System) Defender() (Defender, error) {
	var rows []struct {
		AntivirusEnabled          bool
		RealTimeProtectionEnabled bool
		AntivirusSignatureAge     uint32
	}
	if err := winutil.WMIQuery(`root\Microsoft\Windows\Defender`, "SELECT AntivirusEnabled, RealTimeProtectionEnabled, AntivirusSignatureAge FROM MSFT_MpComputerStatus", &rows); err != nil || len(rows) == 0 {
		return Defender{}, err
	}
	r := rows[0]
	return Defender{Available: true, AntivirusEnabled: r.AntivirusEnabled, RealTimeProtection: r.RealTimeProtectionEnabled, SignatureAgeDays: int(r.AntivirusSignatureAge)}, nil
}

func (s *System) IsServer() bool {
	t, _ := winutil.GetString(s.reg, winutil.HKLM, `SYSTEM\CurrentControlSet\Control\ProductOptions`, "ProductType")
	return t != "" && !strings.EqualFold(t, "WinNT")
}

func (s *System) Resolve(ctx context.Context, name string) ([]string, error) {
	return net.DefaultResolver.LookupHost(ctx, name)
}

func (s *System) ResolveSRV(ctx context.Context, name string) ([]string, error) {
	_, srvs, err := net.DefaultResolver.LookupSRV(ctx, "", "", name)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, r := range srvs {
		out = append(out, strings.TrimSuffix(r.Target, "."))
	}
	return out, nil
}

func (s *System) DomainController(domain string) (string, error) {
	const dsForceRediscovery, dsReturnDNSName = 0x1, 0x40000000
	var d *uint16
	if domain != "" {
		d, _ = syscall.UTF16PtrFromString(domain)
	}
	var info *struct {
		DomainControllerName *uint16
	}
	r, _, _ := procDsGetDcNameW.Call(0, uintptr(unsafe.Pointer(d)), 0, 0, dsForceRediscovery|dsReturnDNSName, uintptr(unsafe.Pointer(&info)))
	if r != 0 {
		return "", syscall.Errno(r)
	}
	defer procNetApiBufferFree.Call(uintptr(unsafe.Pointer(info)))
	return strings.TrimPrefix(windows.UTF16PtrToString(info.DomainControllerName), `\\`), nil
}

func (s *System) TimeOffset(ctx context.Context, server string) (time.Duration, error) {
	out, err := s.run.Run(ctx, 30*time.Second, sys32("w32tm.exe"), "/stripchart", "/computer:"+server, "/samples:1", "/dataonly")
	if err != nil {
		return 0, err
	}
	d, ok := ParseStripchart(string(out.Stdout))
	if !ok {
		return 0, fmt.Errorf("mesure de l'heure impossible : %s", strings.TrimSpace(string(out.Stdout)))
	}
	return d, nil
}

const inetSettings = `Software\Microsoft\Windows\CurrentVersion\Internet Settings`

func (s *System) ProxyWinHTTP() (Proxy, error) {
	v, err := s.reg.Get(winutil.HKLM, `SOFTWARE\Microsoft\Windows\CurrentVersion\Internet Settings\Connections`, "WinHttpSettings")
	if err != nil {
		if err == winutil.ErrNotFound {
			return Proxy{Direct: true}, nil
		}
		return Proxy{}, err
	}
	return ParseWinHTTP(v.Bin), nil
}

func (s *System) ProxyUser() (Proxy, error) {
	var p Proxy
	en, _ := winutil.GetInt(s.reg, winutil.HKCU, inetSettings, "ProxyEnable")
	if en == 1 {
		p.Server, _ = winutil.GetString(s.reg, winutil.HKCU, inetSettings, "ProxyServer")
		p.Bypass, _ = winutil.GetString(s.reg, winutil.HKCU, inetSettings, "ProxyOverride")
	}
	p.AutoConfig, _ = winutil.GetString(s.reg, winutil.HKCU, inetSettings, "AutoConfigURL")
	if v, err := s.reg.Get(winutil.HKCU, inetSettings+`\Connections`, "DefaultConnectionSettings"); err == nil && len(v.Bin) > 8 {
		p.AutoDetect = v.Bin[8]&0x08 != 0
	}
	p.Direct = p.Server == "" && p.AutoConfig == ""
	return p, nil
}

func (s *System) Printers() ([]Printer, error) {
	const flags = 0x2 | 0x4 // PRINTER_ENUM_LOCAL | PRINTER_ENUM_CONNECTIONS
	var needed, returned uint32
	procEnumPrintersW.Call(flags, 0, 4, 0, 0, uintptr(unsafe.Pointer(&needed)), uintptr(unsafe.Pointer(&returned)))
	if needed == 0 {
		return nil, nil
	}
	buf := make([]byte, needed)
	r, _, e := procEnumPrintersW.Call(flags, 0, 4, uintptr(unsafe.Pointer(&buf[0])), uintptr(needed), uintptr(unsafe.Pointer(&needed)), uintptr(unsafe.Pointer(&returned)))
	if r == 0 {
		return nil, e
	}
	type printerInfo4 struct {
		PrinterName *uint16
		ServerName  *uint16
		Attributes  uint32
	}
	def := defaultPrinter()
	var out []Printer
	for _, p := range unsafe.Slice((*printerInfo4)(unsafe.Pointer(&buf[0])), returned) {
		name := windows.UTF16PtrToString(p.PrinterName)
		out = append(out, Printer{Name: name, Default: strings.EqualFold(name, def)})
	}
	runtime.KeepAlive(buf)
	return out, nil
}

func defaultPrinter() string {
	n := uint32(512)
	buf := make([]uint16, n)
	if r, _, _ := procGetDefaultPrinterW.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&n))); r == 0 {
		return ""
	}
	return windows.UTF16ToString(buf)
}

func (s *System) Build() (int, int) {
	const cv = `SOFTWARE\Microsoft\Windows NT\CurrentVersion`
	b, _ := winutil.GetString(s.reg, winutil.HKLM, cv, "CurrentBuild")
	build, _ := strconv.Atoi(b)
	ubr, _ := winutil.GetInt(s.reg, winutil.HKLM, cv, "UBR")
	return build, int(ubr)
}

// withCOM exécute fn sur un fil verrouillé avec COM initialisé.
func withCOM(fn func() error) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := ole.CoInitializeEx(0, ole.COINIT_APARTMENTTHREADED); err == nil {
		defer ole.CoUninitialize()
	}
	return fn()
}

func createDispatch(progID string) (*ole.IDispatch, error) {
	unk, err := oleutil.CreateObject(progID)
	if err != nil {
		return nil, err
	}
	defer unk.Release()
	return unk.QueryInterface(ole.IID_IDispatch)
}

func (s *System) LastUpdate() (time.Time, error) {
	var last time.Time
	err := withCOM(func() error {
		sess, err := createDispatch("Microsoft.Update.Session")
		if err != nil {
			return err
		}
		defer sess.Release()
		sv, err := oleutil.CallMethod(sess, "CreateUpdateSearcher")
		if err != nil {
			return err
		}
		searcher := sv.ToIDispatch()
		defer searcher.Release()
		cv, err := oleutil.CallMethod(searcher, "GetTotalHistoryCount")
		if err != nil {
			return err
		}
		n := int(cv.Val)
		if n == 0 {
			return nil
		}
		if n > 200 {
			n = 200
		}
		hv, err := oleutil.CallMethod(searcher, "QueryHistory", 0, n)
		if err != nil {
			return err
		}
		hist := hv.ToIDispatch()
		defer hist.Release()
		return oleutil.ForEach(hist, func(v *ole.VARIANT) error {
			e := v.ToIDispatch()
			defer e.Release()
			op, _ := oleutil.GetProperty(e, "Operation")
			rc, _ := oleutil.GetProperty(e, "ResultCode")
			dv, err := oleutil.GetProperty(e, "Date")
			if err != nil || op == nil || rc == nil || op.Val != 1 || (rc.Val != 2 && rc.Val != 3) {
				return nil
			}
			if t, ok := dv.Value().(time.Time); ok && t.After(last) {
				last = t
			}
			return nil
		})
	})
	return last, err
}

func (s *System) RebootPending() []string {
	var out []string
	if s.reg.Exists(winutil.HKLM, `SOFTWARE\Microsoft\Windows\CurrentVersion\Component Based Servicing\RebootPending`) {
		out = append(out, "Component Based Servicing\\RebootPending")
	}
	if s.reg.Exists(winutil.HKLM, `SOFTWARE\Microsoft\Windows\CurrentVersion\WindowsUpdate\Auto Update\RebootRequired`) {
		out = append(out, "WindowsUpdate\\RebootRequired")
	}
	if v, err := s.reg.Get(winutil.HKLM, `SYSTEM\CurrentControlSet\Control\Session Manager`, "PendingFileRenameOperations"); err == nil && len(v.Strs) > 0 {
		out = append(out, "PendingFileRenameOperations")
	}
	return out
}

func (s *System) MissingUpdates(ctx context.Context) ([]string, error) {
	type res struct {
		titles []string
		err    error
	}
	ch := make(chan res, 1)
	go func() {
		var titles []string
		err := withCOM(func() error {
			sess, err := createDispatch("Microsoft.Update.Session")
			if err != nil {
				return err
			}
			defer sess.Release()
			sv, err := oleutil.CallMethod(sess, "CreateUpdateSearcher")
			if err != nil {
				return err
			}
			searcher := sv.ToIDispatch()
			defer searcher.Release()
			rv, err := oleutil.CallMethod(searcher, "Search", "IsInstalled=0 and Type='Software' and IsHidden=0")
			if err != nil {
				return err
			}
			result := rv.ToIDispatch()
			defer result.Release()
			uv, err := oleutil.GetProperty(result, "Updates")
			if err != nil {
				return err
			}
			ups := uv.ToIDispatch()
			defer ups.Release()
			return oleutil.ForEach(ups, func(v *ole.VARIANT) error {
				u := v.ToIDispatch()
				defer u.Release()
				if t, err := oleutil.GetProperty(u, "Title"); err == nil {
					titles = append(titles, t.ToString())
				}
				return nil
			})
		})
		ch <- res{titles, err}
	}()
	select {
	case r := <-ch:
		return r.titles, r.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (s *System) BitLocker(drive string) (BitLocker, error) {
	var b BitLocker
	var rows []struct {
		DriveLetter      string
		ProtectionStatus uint32
	}
	q := fmt.Sprintf("SELECT DriveLetter, ProtectionStatus FROM Win32_EncryptableVolume WHERE DriveLetter='%s'", strings.ToUpper(strings.TrimSuffix(drive, `\`)))
	if err := winutil.WMIQuery(`root\CIMV2\Security\MicrosoftVolumeEncryption`, q, &rows); err != nil {
		return b, err
	}
	if len(rows) == 0 {
		return b, nil
	}
	b.Present, b.Protection = true, int(rows[0].ProtectionStatus)
	evs, err := winutil.SystemEvents().Query(winutil.EventQuery{Channel: "Microsoft-Windows-BitLocker/BitLocker Management", IDs: []int{784, 845}, Max: 50})
	if err == nil {
		for _, e := range evs {
			switch e.ID {
			case 845:
				b.Backups = appendOnce(b.Backups, "entra")
			case 784:
				b.Backups = appendOnce(b.Backups, "ad")
			}
		}
	}
	return b, nil
}

func appendOnce(s []string, v string) []string {
	for _, x := range s {
		if x == v {
			return s
		}
	}
	return append(s, v)
}

func (s *System) SecureBoot() (bool, error) {
	v, ok := winutil.GetInt(s.reg, winutil.HKLM, `SYSTEM\CurrentControlSet\Control\SecureBoot\State`, "UEFISecureBootEnabled")
	if !ok {
		return false, errors.New("état Secure Boot illisible (BIOS hérité ?)")
	}
	return v == 1, nil
}

func (s *System) TPM() (TPM, error) {
	var rows []struct {
		IsEnabled_InitialValue   bool
		IsActivated_InitialValue bool
		SpecVersion              string
	}
	if err := winutil.WMIQuery(`root\CIMV2\Security\MicrosoftTpm`, "SELECT IsEnabled_InitialValue, IsActivated_InitialValue, SpecVersion FROM Win32_Tpm", &rows); err != nil {
		return TPM{}, err
	}
	if len(rows) == 0 {
		return TPM{}, nil
	}
	r := rows[0]
	return TPM{Present: true, Enabled: r.IsEnabled_InitialValue, Activated: r.IsActivated_InitialValue, SpecVersion: r.SpecVersion}, nil
}

func (s *System) LocalAdmins() ([]string, error) {
	sid, err := windows.CreateWellKnownSid(windows.WinBuiltinAdministratorsSid)
	if err != nil {
		return nil, err
	}
	group, _, _, err := sid.LookupAccount("")
	if err != nil {
		return nil, err
	}
	g, _ := syscall.UTF16PtrFromString(group)
	var buf *byte
	var read, total uint32
	var resume uintptr
	r, _, _ := procNetLocalGroupGetMembers.Call(0, uintptr(unsafe.Pointer(g)), 3, uintptr(unsafe.Pointer(&buf)), 0xFFFFFFFF, uintptr(unsafe.Pointer(&read)), uintptr(unsafe.Pointer(&total)), uintptr(unsafe.Pointer(&resume)))
	if r != 0 {
		return nil, syscall.Errno(r)
	}
	defer procNetApiBufferFree.Call(uintptr(unsafe.Pointer(buf)))
	var out []string
	for _, p := range unsafe.Slice((**uint16)(unsafe.Pointer(buf)), read) {
		out = append(out, windows.UTF16PtrToString(p))
	}
	return out, nil
}

func (s *System) LAPS() (LAPS, error) {
	for _, k := range []string{`SOFTWARE\Microsoft\Policies\LAPS`, `SOFTWARE\Policies\Microsoft Windows\LAPS`} {
		if v, ok := winutil.GetInt(s.reg, winutil.HKLM, k, "BackupDirectory"); ok && v > 0 {
			dir := map[uint64]string{1: "Entra ID", 2: "Active Directory"}[v]
			return LAPS{Mode: "windows", Detail: "Windows LAPS → " + dir}, nil
		}
	}
	if v, ok := winutil.GetInt(s.reg, winutil.HKLM, `SOFTWARE\Policies\Microsoft Services\AdmPwd`, "AdmPwdEnabled"); ok && v == 1 {
		cse := filepath.Join(os.Getenv("ProgramFiles"), "LAPS", "CSE", "AdmPwd.dll")
		if _, err := os.Stat(cse); err == nil {
			return LAPS{Mode: "legacy", Detail: "LAPS hérité (AdmPwd.dll)"}, nil
		}
		return LAPS{Mode: "none", Detail: "stratégie LAPS hérité présente mais extension AdmPwd.dll absente"}, nil
	}
	return LAPS{Mode: "none"}, nil
}

func (s *System) Firewall() (map[string]bool, error) {
	out := map[string]bool{}
	err := withCOM(func() error {
		fw, err := createDispatch("HNetCfg.FwPolicy2")
		if err != nil {
			return err
		}
		defer fw.Release()
		for name, typ := range map[string]int{"domaine": 1, "prive": 2, "public": 4} {
			v, err := oleutil.GetProperty(fw, "FirewallEnabled", typ)
			if err != nil {
				return err
			}
			out[name] = v.Val != 0
		}
		return nil
	})
	return out, err
}

func (s *System) PnPErrors() ([]Device, error) {
	var rows []struct {
		Name                   string
		ConfigManagerErrorCode uint32
	}
	if err := winutil.WMIQuery("", "SELECT Name, ConfigManagerErrorCode FROM Win32_PnPEntity WHERE ConfigManagerErrorCode <> 0", &rows); err != nil {
		return nil, err
	}
	var out []Device
	for _, r := range rows {
		out = append(out, Device{Name: r.Name, Code: r.ConfigManagerErrorCode})
	}
	return out, nil
}

func (s *System) Disk(drive string) (uint64, uint64, error) {
	p, err := syscall.UTF16PtrFromString(strings.TrimSuffix(drive, `\`) + `\`)
	if err != nil {
		return 0, 0, err
	}
	var free, total, totalFree uint64
	if err := windows.GetDiskFreeSpaceEx(p, &free, &total, &totalFree); err != nil {
		return 0, 0, err
	}
	return free, total, nil
}

func (s *System) RAM() (uint64, error) {
	m, err := winutil.GlobalMemory()
	return m.TotalPhys, err
}

func (s *System) RunScript(ctx context.Context, script string, timeout time.Duration) (int, string, error) {
	ps := sys32(`WindowsPowerShell\v1.0\powershell.exe`)
	out, err := s.run.Run(ctx, timeout, ps, "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-Command", script)
	return out.Code, strings.TrimSpace(string(out.Stdout) + string(out.Stderr)), err
}
