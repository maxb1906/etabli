//go:build windows

package sys

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"github.com/go-ole/go-ole"
	"github.com/go-ole/go-ole/oleutil"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"

	"github.com/maxb1906/etabli/pkg/winutil"
)

// New renvoie l'accès système Windows.
func New() System { return winSys{run: winutil.ExecRunner{}} }

type winSys struct{ run winutil.Runner }

var (
	modfltlib                   = windows.NewLazySystemDLL("fltlib.dll")
	procFilterFindFirst         = modfltlib.NewProc("FilterFindFirst")
	procFilterFindNext          = modfltlib.NewProc("FilterFindNext")
	procFilterFindClose         = modfltlib.NewProc("FilterFindClose")
	modfwpuclnt                 = windows.NewLazySystemDLL("fwpuclnt.dll")
	procFwpmEngineOpen0         = modfwpuclnt.NewProc("FwpmEngineOpen0")
	procFwpmEngineClose0        = modfwpuclnt.NewProc("FwpmEngineClose0")
	procFwpmProviderCreateEnum  = modfwpuclnt.NewProc("FwpmProviderCreateEnumHandle0")
	procFwpmProviderEnum0       = modfwpuclnt.NewProc("FwpmProviderEnum0")
	procFwpmProviderDestroyEnum = modfwpuclnt.NewProc("FwpmProviderDestroyEnumHandle0")
	procFwpmFreeMemory0         = modfwpuclnt.NewProc("FwpmFreeMemory0")
)

func (w winSys) Paths() Paths {
	p := Paths{
		Windows: os.Getenv("SystemRoot"), SystemDrive: os.Getenv("SystemDrive"), ProgramData: os.Getenv("ProgramData"),
		UserTemp: os.TempDir(), UserLocalApp: os.Getenv("LOCALAPPDATA"), UserRoamApp: os.Getenv("APPDATA"), UserProfile: os.Getenv("USERPROFILE"),
	}
	for _, v := range []string{"ProgramFiles", "ProgramFiles(x86)"} {
		if d := os.Getenv(v); d != "" {
			p.ProgramFiles = append(p.ProgramFiles, d)
		}
	}
	if dir, ok := winutil.GetString(winutil.SystemRegistry(), winutil.HKLM, `SOFTWARE\Microsoft\Windows NT\CurrentVersion\ProfileList`, "ProfilesDirectory"); ok {
		p.UsersDir = expand(dir)
	} else {
		p.UsersDir = filepath.Join(p.SystemDrive+`\`, "Users")
	}
	p.DataDir = filepath.Join(p.ProgramData, "Purge")
	return p
}

func expand(s string) string {
	n, err := windows.ExpandEnvironmentStrings(windows.StringToUTF16Ptr(s), nil, 0)
	if err != nil || n == 0 {
		return s
	}
	buf := make([]uint16, n)
	if _, err := windows.ExpandEnvironmentStrings(windows.StringToUTF16Ptr(s), &buf[0], n); err != nil {
		return s
	}
	return windows.UTF16ToString(buf)
}

func (w winSys) CurrentUserSID() string {
	tu, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return ""
	}
	return tu.User.Sid.String()
}

func (w winSys) ResolveSID(s string) (string, bool) {
	sid, err := windows.StringToSid(s)
	if err != nil {
		return "", false
	}
	acc, dom, _, err := sid.LookupAccount("")
	if err != nil {
		return "", false
	}
	if dom != "" {
		return dom + `\` + acc, true
	}
	return acc, true
}

func (w winSys) DeleteProfileWMI(sid string) error {
	return winutil.WMIDeleteInstance("", fmt.Sprintf("Win32_UserProfile.SID='%s'", sid))
}

func (w winSys) ServiceState(name string) (string, error) {
	m, err := mgr.Connect()
	if err != nil {
		return "", err
	}
	defer m.Disconnect()
	s, err := m.OpenService(name)
	if err != nil {
		return "absent", nil
	}
	defer s.Close()
	st, err := s.Query()
	if err != nil {
		return "", err
	}
	if st.State == svc.Running {
		return "running", nil
	}
	return "stopped", nil
}

func (w winSys) StopService(ctx context.Context, name string) error {
	m, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer m.Disconnect()
	s, err := m.OpenService(name)
	if err != nil {
		return ErrAbsent
	}
	defer s.Close()
	st, err := s.Control(svc.Stop)
	if err != nil {
		if q, qerr := s.Query(); qerr == nil && q.State == svc.Stopped {
			return nil
		}
		return err
	}
	for st.State != svc.Stopped {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(300 * time.Millisecond):
		}
		if st, err = s.Query(); err != nil {
			return err
		}
	}
	return nil
}

func (w winSys) StartService(name string) error {
	m, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer m.Disconnect()
	s, err := m.OpenService(name)
	if err != nil {
		return ErrAbsent
	}
	defer s.Close()
	if err := s.Start(); err != nil && err != windows.ERROR_SERVICE_ALREADY_RUNNING {
		return err
	}
	return nil
}

func (w winSys) DeleteService(name string) error {
	m, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer m.Disconnect()
	s, err := m.OpenService(name)
	if err != nil {
		return ErrAbsent
	}
	defer s.Close()
	return s.Delete()
}

func (w winSys) KillProcess(image string) (int, error) {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return 0, err
	}
	defer windows.CloseHandle(snap)
	var pe windows.ProcessEntry32
	pe.Size = uint32(unsafe.Sizeof(pe))
	n := 0
	for err = windows.Process32First(snap, &pe); err == nil; err = windows.Process32Next(snap, &pe) {
		if !strings.EqualFold(windows.UTF16ToString(pe.ExeFile[:]), image) {
			continue
		}
		h, err := windows.OpenProcess(windows.PROCESS_TERMINATE, false, pe.ProcessID)
		if err != nil {
			continue
		}
		if windows.TerminateProcess(h, 0) == nil {
			n++
		}
		windows.CloseHandle(h)
	}
	return n, nil
}

func (w winSys) StartProcess(exe string, args ...string) error {
	return exec.Command(exe, args...).Start()
}

func withCOM(fn func() error) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := ole.CoInitializeEx(0, ole.COINIT_APARTMENTTHREADED); err == nil {
		defer ole.CoUninitialize()
	}
	return fn()
}

func scheduler(fn func(svc *ole.IDispatch) error) error {
	return withCOM(func() error {
		unk, err := oleutil.CreateObject("Schedule.Service")
		if err != nil {
			return err
		}
		defer unk.Release()
		s, err := unk.QueryInterface(ole.IID_IDispatch)
		if err != nil {
			return err
		}
		defer s.Release()
		if _, err := oleutil.CallMethod(s, "Connect"); err != nil {
			return err
		}
		return fn(s)
	})
}

func splitTaskPath(p string) (string, string) {
	i := strings.LastIndex(p, `\`)
	if i <= 0 {
		return `\`, strings.TrimPrefix(p, `\`)
	}
	return p[:i], p[i+1:]
}

func (w winSys) Tasks() ([]Task, error) {
	var out []Task
	err := scheduler(func(s *ole.IDispatch) error {
		rv, err := oleutil.CallMethod(s, "GetFolder", `\`)
		if err != nil {
			return err
		}
		root := rv.ToIDispatch()
		defer root.Release()
		walkFolder(root, &out, 0)
		return nil
	})
	return out, err
}

func walkFolder(folder *ole.IDispatch, out *[]Task, depth int) {
	if depth > 8 {
		return
	}
	if tv, err := oleutil.CallMethod(folder, "GetTasks", 1); err == nil {
		tasks := tv.ToIDispatch()
		oleutil.ForEach(tasks, func(v *ole.VARIANT) error {
			t := v.ToIDispatch()
			defer t.Release()
			task := Task{}
			if p, err := oleutil.GetProperty(t, "Path"); err == nil {
				task.Path = p.ToString()
			}
			if en, err := oleutil.GetProperty(t, "Enabled"); err == nil {
				task.Enabled = en.Val != 0
			}
			if dv, err := oleutil.GetProperty(t, "Definition"); err == nil {
				def := dv.ToIDispatch()
				if av, err := oleutil.GetProperty(def, "Actions"); err == nil {
					acts := av.ToIDispatch()
					oleutil.ForEach(acts, func(x *ole.VARIANT) error {
						a := x.ToIDispatch()
						defer a.Release()
						if task.Command == "" {
							if p, err := oleutil.GetProperty(a, "Path"); err == nil {
								task.Command = p.ToString()
							}
							if p, err := oleutil.GetProperty(a, "Arguments"); err == nil {
								task.Args = p.ToString()
							}
						}
						return nil
					})
					acts.Release()
				}
				def.Release()
			}
			if task.Command != "" {
				*out = append(*out, task)
			}
			return nil
		})
		tasks.Release()
	}
	if fv, err := oleutil.CallMethod(folder, "GetFolders", 0); err == nil {
		subs := fv.ToIDispatch()
		oleutil.ForEach(subs, func(v *ole.VARIANT) error {
			f := v.ToIDispatch()
			walkFolder(f, out, depth+1)
			f.Release()
			return nil
		})
		subs.Release()
	}
}

func (w winSys) TaskXML(path string) (string, error) {
	var xml string
	err := scheduler(func(s *ole.IDispatch) error {
		dir, name := splitTaskPath(path)
		fv, err := oleutil.CallMethod(s, "GetFolder", dir)
		if err != nil {
			return err
		}
		f := fv.ToIDispatch()
		defer f.Release()
		tv, err := oleutil.CallMethod(f, "GetTask", name)
		if err != nil {
			return err
		}
		t := tv.ToIDispatch()
		defer t.Release()
		x, err := oleutil.GetProperty(t, "Xml")
		if err != nil {
			return err
		}
		xml = x.ToString()
		return nil
	})
	return xml, err
}

func (w winSys) DeleteTask(path string) error {
	return scheduler(func(s *ole.IDispatch) error {
		dir, name := splitTaskPath(path)
		fv, err := oleutil.CallMethod(s, "GetFolder", dir)
		if err != nil {
			return err
		}
		f := fv.ToIDispatch()
		defer f.Release()
		_, err = oleutil.CallMethod(f, "DeleteTask", name, 0)
		return err
	})
}

func (w winSys) RegisterTask(path, xml string) error {
	return scheduler(func(s *ole.IDispatch) error {
		dir, name := splitTaskPath(path)
		fv, err := oleutil.CallMethod(s, "GetFolder", dir)
		if err != nil {
			return err
		}
		f := fv.ToIDispatch()
		defer f.Release()
		// TASK_CREATE_OR_UPDATE (6), principal du XML (TASK_LOGON_NONE = 0
		// laisse le Planificateur utiliser celui de la définition).
		_, err = oleutil.CallMethod(f, "RegisterTask", name, xml, 6, nil, nil, 0)
		return err
	})
}

func (w winSys) MiniFilters() ([]string, error) {
	buf := make([]byte, 4096)
	var ret uint32
	var h uintptr
	r, _, _ := procFilterFindFirst.Call(0, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), uintptr(unsafe.Pointer(&ret)), uintptr(unsafe.Pointer(&h)))
	if r != 0 {
		return nil, fmt.Errorf("FilterFindFirst : 0x%x", r)
	}
	defer procFilterFindClose.Call(h)
	var out []string
	for {
		// FILTER_FULL_INFORMATION : NextEntryOffset, FrameID,
		// NumberOfInstances (ULONG), FilterNameLength (USHORT), FilterNameBuffer.
		nameLen := int(*(*uint16)(unsafe.Pointer(&buf[12])))
		if 14+nameLen <= len(buf) {
			u := unsafe.Slice((*uint16)(unsafe.Pointer(&buf[14])), nameLen/2)
			out = append(out, syscall.UTF16ToString(u))
		}
		r, _, _ := procFilterFindNext.Call(h, 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), uintptr(unsafe.Pointer(&ret)))
		if r != 0 {
			break
		}
	}
	return out, nil
}

// fwpmProvider0 reprend le début de FWPM_PROVIDER0 (clé puis displayData).
type fwpmProvider0 struct {
	key  windows.GUID
	name *uint16
	desc *uint16
}

func (w winSys) WFPProviders() ([]string, error) {
	var engine uintptr
	const rpcCAuthnWinNT = 10
	if r, _, _ := procFwpmEngineOpen0.Call(0, rpcCAuthnWinNT, 0, 0, uintptr(unsafe.Pointer(&engine))); r != 0 {
		return nil, fmt.Errorf("FwpmEngineOpen0 : 0x%x", r)
	}
	defer procFwpmEngineClose0.Call(engine)
	var enum uintptr
	if r, _, _ := procFwpmProviderCreateEnum.Call(engine, 0, uintptr(unsafe.Pointer(&enum))); r != 0 {
		return nil, fmt.Errorf("FwpmProviderCreateEnumHandle0 : 0x%x", r)
	}
	defer procFwpmProviderDestroyEnum.Call(engine, enum)
	var out []string
	for {
		var entries **fwpmProvider0
		var n uint32
		if r, _, _ := procFwpmProviderEnum0.Call(engine, enum, 100, uintptr(unsafe.Pointer(&entries)), uintptr(unsafe.Pointer(&n))); r != 0 || n == 0 {
			break
		}
		for _, p := range unsafe.Slice(entries, n) {
			if p != nil && p.name != nil {
				out = append(out, windows.UTF16PtrToString(p.name))
			}
		}
		procFwpmFreeMemory0.Call(uintptr(unsafe.Pointer(&entries)))
		if n < 100 {
			break
		}
	}
	return out, nil
}

func (w winSys) SecurityCenterAV() ([]AVEntry, error) {
	var rows []struct {
		DisplayName            string
		PathToSignedProductExe string
		InstanceGuid           string
	}
	if err := winutil.WMIQuery(`root\SecurityCenter2`, "SELECT displayName, pathToSignedProductExe, instanceGuid FROM AntiVirusProduct", &rows); err != nil {
		return nil, err
	}
	var out []AVEntry
	for _, r := range rows {
		out = append(out, AVEntry{Name: r.DisplayName, Path: expand(r.PathToSignedProductExe), GUID: r.InstanceGuid})
	}
	return out, nil
}

func (w winSys) DeleteSecurityCenterAV(guid string) error {
	return winutil.WMIDeleteInstance(`root\SecurityCenter2`, fmt.Sprintf(`AntiVirusProduct.instanceGuid="%s"`, guid))
}

func (w winSys) FreeSpace(drive string) (uint64, error) {
	p, err := syscall.UTF16PtrFromString(strings.TrimSuffix(drive, `\`) + `\`)
	if err != nil {
		return 0, err
	}
	var free, total, tfree uint64
	err = windows.GetDiskFreeSpaceEx(p, &free, &total, &tfree)
	return free, err
}

func (w winSys) Run(ctx context.Context, timeout time.Duration, name string, args ...string) (winutil.CmdOutput, error) {
	return w.run.Run(ctx, timeout, name, args...)
}
