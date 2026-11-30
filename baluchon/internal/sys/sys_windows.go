//go:build windows

package sys

import (
	"errors"
	"fmt"
	"io/fs"
	"net"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/maxb1906/etabli/baluchon/internal/model"
	"github.com/maxb1906/etabli/pkg/winutil"
)

// New renvoie l'accès système Windows.
func New() System { return winSys{} }

type winSys struct{}

var (
	modwlan                  = windows.NewLazySystemDLL("wlanapi.dll")
	procWlanOpenHandle       = modwlan.NewProc("WlanOpenHandle")
	procWlanCloseHandle      = modwlan.NewProc("WlanCloseHandle")
	procWlanEnumInterfaces   = modwlan.NewProc("WlanEnumInterfaces")
	procWlanGetProfileList   = modwlan.NewProc("WlanGetProfileList")
	procWlanGetProfile       = modwlan.NewProc("WlanGetProfile")
	procWlanSetProfile       = modwlan.NewProc("WlanSetProfile")
	procWlanFreeMemory       = modwlan.NewProc("WlanFreeMemory")
	procWNetAddConnection2W  = windows.NewLazySystemDLL("mpr.dll").NewProc("WNetAddConnection2W")
	modwinspool              = windows.NewLazySystemDLL("winspool.drv")
	procAddPrinterConnection = modwinspool.NewProc("AddPrinterConnectionW")
	procSetDefaultPrinter    = modwinspool.NewProc("SetDefaultPrinterW")
	procEnumPrintersW        = modwinspool.NewProc("EnumPrintersW")
	moduser32                = windows.NewLazySystemDLL("user32.dll")
	procSystemParametersInfo = moduser32.NewProc("SystemParametersInfoW")
	procEnumWindows          = moduser32.NewProc("EnumWindows")
	procGetWindowThreadPID   = moduser32.NewProc("GetWindowThreadProcessId")
	procPostMessageW         = moduser32.NewProc("PostMessageW")
	procIsWindowVisible      = moduser32.NewProc("IsWindowVisible")
)

var folderIDs = map[string]*windows.KNOWNFOLDERID{
	model.FolderDesktop: windows.FOLDERID_Desktop, model.FolderDocuments: windows.FOLDERID_Documents, model.FolderPictures: windows.FOLDERID_Pictures,
	model.FolderDownloads: windows.FOLDERID_Downloads, model.FolderVideos: windows.FOLDERID_Videos, model.FolderMusic: windows.FOLDERID_Music,
}

func (winSys) Current() (model.User, error) {
	tu, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return model.User{}, err
	}
	u := model.User{Name: winutil.CurrentUser(), SID: tu.User.Sid.String(), Current: true, Folders: map[string]string{},
		Reg: model.UserReg{Reg: winutil.SystemRegistry(), Root: winutil.HKCU}}
	u.Profile, _ = windows.KnownFolderPath(windows.FOLDERID_Profile, 0)
	u.AppData, _ = windows.KnownFolderPath(windows.FOLDERID_RoamingAppData, 0)
	u.LocalAppData, _ = windows.KnownFolderPath(windows.FOLDERID_LocalAppData, 0)
	for guid, id := range folderIDs {
		if p, err := windows.KnownFolderPath(id, 0); err == nil {
			u.Folders[guid] = p
		}
	}
	return u, nil
}

const profileList = `SOFTWARE\Microsoft\Windows NT\CurrentVersion\ProfileList`

func (w winSys) Users() ([]model.User, error) {
	reg := winutil.SystemRegistry()
	keys, err := reg.Subkeys(winutil.HKLM, profileList)
	if err != nil {
		return nil, err
	}
	var out []model.User
	for _, sid := range keys {
		if !strings.HasPrefix(sid, "S-1-5-21-") && !strings.HasPrefix(sid, "S-1-12-1-") || strings.HasSuffix(sid, ".bak") {
			continue
		}
		p, _ := winutil.GetString(reg, winutil.HKLM, profileList+`\`+sid, "ProfileImagePath")
		u := model.User{SID: sid, Profile: p, Name: filepath.Base(p)}
		if s, err := windows.StringToSid(sid); err == nil {
			if acc, dom, _, err := s.LookupAccount(""); err == nil {
				u.Name = dom + `\` + acc
			}
		}
		out = append(out, u)
	}
	return out, nil
}

func (w winSys) Open(sid string) (model.User, func(), error) {
	if cur, err := w.Current(); err == nil && strings.EqualFold(cur.SID, sid) {
		return cur, func() {}, nil
	}
	users, err := w.Users()
	if err != nil {
		return model.User{}, nil, err
	}
	var u *model.User
	for i := range users {
		if strings.EqualFold(users[i].SID, sid) || strings.EqualFold(users[i].Name, sid) || strings.EqualFold(filepath.Base(users[i].Profile), sid) {
			u = &users[i]
		}
	}
	if u == nil {
		return model.User{}, nil, fmt.Errorf("profil introuvable : %s", sid)
	}
	reg := winutil.SystemRegistry()
	release := func() {}
	if reg.Exists(winutil.HKU, u.SID) {
		u.Reg = model.UserReg{Reg: reg, Root: winutil.HKU, Prefix: u.SID}
	} else {
		mount := "Baluchon_" + u.SID
		if err := winutil.LoadHive(mount, filepath.Join(u.Profile, "NTUSER.DAT")); err != nil {
			return model.User{}, nil, fmt.Errorf("chargement de la ruche de %s : %w", u.Name, err)
		}
		u.Reg = model.UserReg{Reg: reg, Root: winutil.HKU, Prefix: mount}
		release = func() { winutil.UnloadHive(mount) }
	}
	u.FillFromHive()
	return *u, release, nil
}

type wlanIfaceList struct {
	count, index uint32
}

func withWlan(fn func(h uintptr, iface *windows.GUID) error) error {
	var h uintptr
	var ver uint32
	if r, _, _ := procWlanOpenHandle.Call(2, 0, uintptr(unsafe.Pointer(&ver)), uintptr(unsafe.Pointer(&h))); r != 0 {
		return fmt.Errorf("WlanOpenHandle : %w", syscall.Errno(r))
	}
	defer procWlanCloseHandle.Call(h, 0)
	var list *wlanIfaceList
	if r, _, _ := procWlanEnumInterfaces.Call(h, 0, uintptr(unsafe.Pointer(&list))); r != 0 {
		return fmt.Errorf("WlanEnumInterfaces : %w", syscall.Errno(r))
	}
	defer procWlanFreeMemory.Call(uintptr(unsafe.Pointer(list)))
	if list.count == 0 {
		return errors.New("aucune carte Wi-Fi")
	}
	// WLAN_INTERFACE_INFO : GUID puis description et état ; on prend la première.
	guid := (*windows.GUID)(unsafe.Add(unsafe.Pointer(list), 8))
	g := *guid
	return fn(h, &g)
}

func (winSys) WifiNames() ([]string, error) {
	var out []string
	err := withWlan(func(h uintptr, iface *windows.GUID) error {
		var pl *wlanIfaceList
		if r, _, _ := procWlanGetProfileList.Call(h, uintptr(unsafe.Pointer(iface)), 0, uintptr(unsafe.Pointer(&pl))); r != 0 {
			return syscall.Errno(r)
		}
		defer procWlanFreeMemory.Call(uintptr(unsafe.Pointer(pl)))
		const itemSize = 256*2 + 4 // strProfileName[256] + dwFlags
		for i := 0; i < int(pl.count); i++ {
			name := (*[256]uint16)(unsafe.Add(unsafe.Pointer(pl), 8+i*itemSize))
			out = append(out, windows.UTF16ToString(name[:]))
		}
		return nil
	})
	return out, err
}

func (w winSys) WifiProfiles() ([]model.Wifi, error) {
	names, err := w.WifiNames()
	if err != nil {
		return nil, err
	}
	var out []model.Wifi
	err = withWlan(func(h uintptr, iface *windows.GUID) error {
		for _, n := range names {
			np, _ := syscall.UTF16PtrFromString(n)
			var xml *uint16
			flags := uint32(4) // WLAN_PROFILE_GET_PLAINTEXT_KEY (clé en clair si administrateur)
			var access uint32
			if r, _, _ := procWlanGetProfile.Call(h, uintptr(unsafe.Pointer(iface)), uintptr(unsafe.Pointer(np)), 0, uintptr(unsafe.Pointer(&xml)), uintptr(unsafe.Pointer(&flags)), uintptr(unsafe.Pointer(&access))); r != 0 {
				continue
			}
			x := windows.UTF16PtrToString(xml)
			procWlanFreeMemory.Call(uintptr(unsafe.Pointer(xml)))
			out = append(out, model.Wifi{Name: n, XML: x, HasKey: strings.Contains(x, "<protected>false</protected>"), EAP: strings.Contains(x, "<OneX")})
		}
		return nil
	})
	return out, err
}

func (winSys) SetWifi(xml string) error {
	return withWlan(func(h uintptr, iface *windows.GUID) error {
		x, _ := syscall.UTF16PtrFromString(xml)
		var reason uint32
		if r, _, _ := procWlanSetProfile.Call(h, uintptr(unsafe.Pointer(iface)), 0, uintptr(unsafe.Pointer(x)), 0, 1, 0, uintptr(unsafe.Pointer(&reason))); r != 0 {
			return fmt.Errorf("WlanSetProfile : %w (raison %d)", syscall.Errno(r), reason)
		}
		return nil
	})
}

func (winSys) MapDrive(letter, remote, user string) error {
	type netResource struct {
		Scope, Type, DisplayType, Usage uint32
		LocalName, RemoteName           *uint16
		Comment, Provider               *uint16
	}
	l, _ := syscall.UTF16PtrFromString(strings.TrimSuffix(letter, ":") + ":")
	rm, _ := syscall.UTF16PtrFromString(remote)
	nr := netResource{Type: 1, LocalName: l, RemoteName: rm}
	var u *uint16
	if user != "" {
		u, _ = syscall.UTF16PtrFromString(user)
	}
	if r, _, _ := procWNetAddConnection2W.Call(uintptr(unsafe.Pointer(&nr)), 0, uintptr(unsafe.Pointer(u)), 1); r != 0 {
		return fmt.Errorf("WNetAddConnection2 : %w", syscall.Errno(r))
	}
	return nil
}

func (winSys) AddPrinter(name string) error {
	n, _ := syscall.UTF16PtrFromString(name)
	if r, _, e := procAddPrinterConnection.Call(uintptr(unsafe.Pointer(n))); r == 0 {
		return e
	}
	return nil
}

func (winSys) SetDefaultPrinter(name string) error {
	n, _ := syscall.UTF16PtrFromString(name)
	if r, _, e := procSetDefaultPrinter.Call(uintptr(unsafe.Pointer(n))); r == 0 {
		return e
	}
	return nil
}

func (winSys) Printers() ([]string, []string, error) {
	const flags = 0x2 | 0x4
	var needed, returned uint32
	procEnumPrintersW.Call(flags, 0, 4, 0, 0, uintptr(unsafe.Pointer(&needed)), uintptr(unsafe.Pointer(&returned)))
	if needed == 0 {
		return nil, nil, nil
	}
	buf := make([]byte, needed)
	if r, _, e := procEnumPrintersW.Call(flags, 0, 4, uintptr(unsafe.Pointer(&buf[0])), uintptr(needed), uintptr(unsafe.Pointer(&needed)), uintptr(unsafe.Pointer(&returned))); r == 0 {
		return nil, nil, e
	}
	type pi4 struct {
		Name, Server *uint16
		Attributes   uint32
	}
	var network, local []string
	for _, p := range unsafe.Slice((*pi4)(unsafe.Pointer(&buf[0])), returned) {
		name := windows.UTF16PtrToString(p.Name)
		if p.Attributes&0x10 != 0 || strings.HasPrefix(name, `\\`) {
			network = append(network, name)
		} else {
			local = append(local, name)
		}
	}
	return network, local, nil
}

func processes() map[uint32]string {
	out := map[uint32]string{}
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return out
	}
	defer windows.CloseHandle(snap)
	var pe windows.ProcessEntry32
	pe.Size = uint32(unsafe.Sizeof(pe))
	for err = windows.Process32First(snap, &pe); err == nil; err = windows.Process32Next(snap, &pe) {
		out[pe.ProcessID] = strings.ToLower(windows.UTF16ToString(pe.ExeFile[:]))
	}
	return out
}

func (winSys) Running(images []string) []string {
	procs := processes()
	var out []string
	seen := map[string]bool{}
	for _, name := range procs {
		for _, img := range images {
			if name == strings.ToLower(img) && !seen[name] {
				seen[name] = true
				out = append(out, name)
			}
		}
	}
	return out
}

// CloseApps demande la fermeture des fenêtres des applications (WM_CLOSE,
// comme un clic sur la croix) puis attend jusqu'à 15 s.
func (w winSys) CloseApps(images []string) error {
	procs := processes()
	targets := map[uint32]bool{}
	for pid, name := range procs {
		for _, img := range images {
			if name == strings.ToLower(img) {
				targets[pid] = true
			}
		}
	}
	cb := syscall.NewCallback(func(hwnd uintptr, _ uintptr) uintptr {
		var pid uint32
		procGetWindowThreadPID.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
		if vis, _, _ := procIsWindowVisible.Call(hwnd); vis != 0 && targets[pid] {
			procPostMessageW.Call(hwnd, 0x0010, 0, 0) // WM_CLOSE
		}
		return 1
	})
	procEnumWindows.Call(cb, 0)
	for i := 0; i < 30; i++ {
		if len(w.Running(images)) == 0 {
			return nil
		}
		time.Sleep(500 * time.Millisecond)
	}
	return fmt.Errorf("applications encore ouvertes : %s", strings.Join(w.Running(images), ", "))
}

func (winSys) Reachable(host string) bool {
	c, err := net.DialTimeout("tcp", net.JoinHostPort(host, "445"), 1500*time.Millisecond)
	if err != nil {
		return false
	}
	c.Close()
	return true
}

// RestrictACL pose une DACL protégée : utilisateur, SYSTEM et
// Administrateurs en contrôle total, propriétaire = utilisateur.
func (winSys) RestrictACL(path, sid string) error {
	user, err := windows.StringToSid(sid)
	if err != nil {
		return err
	}
	system, _ := windows.CreateWellKnownSid(windows.WinLocalSystemSid)
	admins, _ := windows.CreateWellKnownSid(windows.WinBuiltinAdministratorsSid)
	var entries []windows.EXPLICIT_ACCESS
	for _, s := range []*windows.SID{user, system, admins} {
		entries = append(entries, windows.EXPLICIT_ACCESS{
			AccessPermissions: windows.GENERIC_ALL, AccessMode: windows.SET_ACCESS, Inheritance: windows.SUB_CONTAINERS_AND_OBJECTS_INHERIT,
			Trustee: windows.TRUSTEE{TrusteeForm: windows.TRUSTEE_IS_SID, TrusteeType: windows.TRUSTEE_IS_UNKNOWN, TrusteeValue: windows.TrusteeValueFromSID(s)},
		})
	}
	acl, err := windows.ACLFromEntries(entries, nil)
	if err != nil {
		return err
	}
	info := windows.SECURITY_INFORMATION(windows.DACL_SECURITY_INFORMATION | windows.PROTECTED_DACL_SECURITY_INFORMATION)
	if err := windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, info, nil, nil, acl, nil); err != nil {
		return err
	}
	// Le changement de propriétaire exige SeRestorePrivilege : best effort.
	winutil.EnablePrivilege("SeRestorePrivilege")
	windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION, user, nil, nil, nil)
	return nil
}

func (winSys) SetWallpaper(path string) error {
	p, _ := syscall.UTF16PtrFromString(path)
	if r, _, e := procSystemParametersInfo.Call(20, 0, uintptr(unsafe.Pointer(p)), 3); r == 0 {
		return e
	}
	return nil
}

func (winSys) Shadow(volume string) (func(string) string, func(), error) {
	s, err := winutil.CreateShadow(volume)
	if err != nil {
		return nil, nil, err
	}
	return s.Path, func() { s.Delete() }, nil
}

func (winSys) Placeholder(info fs.FileInfo) bool {
	d, ok := info.Sys().(*syscall.Win32FileAttributeData)
	if !ok {
		return false
	}
	const recallOnData, recallOnOpen, offline = 0x400000, 0x40000, 0x1000
	return d.FileAttributes&(recallOnData|recallOnOpen|offline) != 0
}
