//go:build windows

package collect

import (
	"errors"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"
	"unsafe"

	"github.com/go-ole/go-ole"
	"github.com/go-ole/go-ole/oleutil"
	"golang.org/x/sys/windows"

	"github.com/maxb1906/etabli/pkg/winutil"
)

// NewSystem renvoie l'accès système Windows.
func NewSystem() System { return winSystem{} }

type winSystem struct{}

var (
	modpsapi                  = windows.NewLazySystemDLL("psapi.dll")
	procGetProcessMemoryInfo  = modpsapi.NewProc("GetProcessMemoryInfo")
	procGetProcessHandleCount = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetProcessHandleCount")
)

func (winSystem) LastBootTime() (time.Time, error) {
	var rows []struct{ LastBootUpTime time.Time }
	if err := winutil.WMIQuery("", "SELECT LastBootUpTime FROM Win32_OperatingSystem", &rows); err != nil {
		return time.Time{}, err
	}
	if len(rows) == 0 {
		return time.Time{}, errors.New("Win32_OperatingSystem vide")
	}
	return rows[0].LastBootUpTime, nil
}

func (winSystem) Uptime() time.Duration { return winutil.Uptime() }

type processMemoryCountersEx struct {
	cb                         uint32
	PageFaultCount             uint32
	PeakWorkingSetSize         uintptr
	WorkingSetSize             uintptr
	QuotaPeakPagedPoolUsage    uintptr
	QuotaPagedPoolUsage        uintptr
	QuotaPeakNonPagedPoolUsage uintptr
	QuotaNonPagedPoolUsage     uintptr
	PagefileUsage              uintptr
	PeakPagefileUsage          uintptr
	PrivateUsage               uintptr
}

func (winSystem) Processes() ([]ProcSample, error) {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, err
	}
	defer windows.CloseHandle(snap)
	var pe windows.ProcessEntry32
	pe.Size = uint32(unsafe.Sizeof(pe))
	var out []ProcSample
	for err = windows.Process32First(snap, &pe); err == nil; err = windows.Process32Next(snap, &pe) {
		if pe.ProcessID == 0 {
			continue
		}
		s := ProcSample{PID: pe.ProcessID, Name: windows.UTF16ToString(pe.ExeFile[:])}
		h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pe.ProcessID)
		if err == nil {
			var c, e, k, u windows.Filetime
			if windows.GetProcessTimes(h, &c, &e, &k, &u) == nil {
				s.CPU = time.Duration((filetimeTicks(k) + filetimeTicks(u)) * 100)
			}
			var m processMemoryCountersEx
			m.cb = uint32(unsafe.Sizeof(m))
			if r, _, _ := procGetProcessMemoryInfo.Call(uintptr(h), uintptr(unsafe.Pointer(&m)), uintptr(m.cb)); r != 0 {
				s.PrivateBytes, s.WorkingSet = uint64(m.PrivateUsage), uint64(m.WorkingSetSize)
			}
			var hc uint32
			if r, _, _ := procGetProcessHandleCount.Call(uintptr(h), uintptr(unsafe.Pointer(&hc))); r != 0 {
				s.Handles = hc
			}
			windows.CloseHandle(h)
		}
		out = append(out, s)
	}
	return out, nil
}

func filetimeTicks(f windows.Filetime) int64 {
	return int64(f.HighDateTime)<<32 | int64(f.LowDateTime)
}

func (winSystem) Memory() (MemInfo, error) {
	m, err := winutil.GlobalMemory()
	if err != nil {
		return MemInfo{}, err
	}
	used := float64(m.TotalCommit-m.AvailCommit) / mo
	limit := float64(m.TotalCommit) / mo
	mi := MemInfo{TotalMo: round1(float64(m.TotalPhys) / mo), DispoMo: round1(float64(m.AvailPhys) / mo), ChargePct: float64(m.LoadPercent),
		EngagementMo: round1(used), LimiteMo: round1(limit), FichierEchangeMo: round1(float64(m.TotalCommit-m.TotalPhys) / mo)}
	if limit > 0 {
		mi.EngagementPct = round1(used / limit * 100)
	}
	return mi, nil
}

func (winSystem) StartupFolders() []StartupFile {
	var out []StartupFile
	dirs := []struct {
		path   string
		common bool
	}{
		{filepath.Join(os.Getenv("APPDATA"), `Microsoft\Windows\Start Menu\Programs\Startup`), false},
		{filepath.Join(os.Getenv("ProgramData"), `Microsoft\Windows\Start Menu\Programs\StartUp`), true},
	}
	for _, d := range dirs {
		entries, err := os.ReadDir(d.path)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() || strings.EqualFold(e.Name(), "desktop.ini") {
				continue
			}
			out = append(out, StartupFile{Name: e.Name(), Target: filepath.Join(d.path, e.Name()), Common: d.common})
		}
	}
	return out
}

// LogonTasks parcourt le Planificateur de tâches (COM Schedule.Service) et
// garde les tâches qui ont un déclencheur « à l'ouverture de session ».
func (winSystem) LogonTasks() ([]LogonTask, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := ole.CoInitializeEx(0, ole.COINIT_MULTITHREADED); err == nil {
		defer ole.CoUninitialize()
	}
	unk, err := oleutil.CreateObject("Schedule.Service")
	if err != nil {
		return nil, err
	}
	defer unk.Release()
	svc, err := unk.QueryInterface(ole.IID_IDispatch)
	if err != nil {
		return nil, err
	}
	defer svc.Release()
	if _, err := oleutil.CallMethod(svc, "Connect"); err != nil {
		return nil, err
	}
	root, err := oleutil.CallMethod(svc, "GetFolder", `\`)
	if err != nil {
		return nil, err
	}
	folder := root.ToIDispatch()
	defer folder.Release()
	var out []LogonTask
	walkTasks(folder, &out, 0)
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out, nil
}

const taskTriggerLogon = 9

func walkTasks(folder *ole.IDispatch, out *[]LogonTask, depth int) {
	if depth > 8 {
		return
	}
	if tv, err := oleutil.CallMethod(folder, "GetTasks", 1); err == nil {
		tasks := tv.ToIDispatch()
		oleutil.ForEach(tasks, func(v *ole.VARIANT) error {
			t := v.ToIDispatch()
			defer t.Release()
			defv, err := oleutil.GetProperty(t, "Definition")
			if err != nil {
				return nil
			}
			def := defv.ToIDispatch()
			defer def.Release()
			logon := false
			if trv, err := oleutil.GetProperty(def, "Triggers"); err == nil {
				trs := trv.ToIDispatch()
				oleutil.ForEach(trs, func(x *ole.VARIANT) error {
					tr := x.ToIDispatch()
					defer tr.Release()
					if ty, err := oleutil.GetProperty(tr, "Type"); err == nil && ty.Val == taskTriggerLogon {
						logon = true
					}
					return nil
				})
				trs.Release()
			}
			if !logon {
				return nil
			}
			lt := LogonTask{}
			if p, err := oleutil.GetProperty(t, "Path"); err == nil {
				lt.Path = p.ToString()
			}
			if en, err := oleutil.GetProperty(t, "Enabled"); err == nil {
				lt.Enabled = en.Val != 0
			}
			if av, err := oleutil.GetProperty(def, "Actions"); err == nil {
				acts := av.ToIDispatch()
				oleutil.ForEach(acts, func(x *ole.VARIANT) error {
					a := x.ToIDispatch()
					defer a.Release()
					if p, err := oleutil.GetProperty(a, "Path"); err == nil && lt.Command == "" {
						lt.Command = p.ToString()
						if args, err := oleutil.GetProperty(a, "Arguments"); err == nil && args.ToString() != "" {
							lt.Command += " " + args.ToString()
						}
					}
					return nil
				})
				acts.Release()
			}
			*out = append(*out, lt)
			return nil
		})
		tasks.Release()
	}
	if fv, err := oleutil.CallMethod(folder, "GetFolders", 0); err == nil {
		subs := fv.ToIDispatch()
		oleutil.ForEach(subs, func(v *ole.VARIANT) error {
			f := v.ToIDispatch()
			walkTasks(f, out, depth+1)
			f.Release()
			return nil
		})
		subs.Release()
	}
}

func wmiDate(t time.Time) string {
	return t.UTC().Format("20060102150405") + ".000000+000"
}

func (winSystem) Reliability(since time.Time) ([]RelRecord, error) {
	var rows []struct {
		SourceName      string
		EventIdentifier uint32
		ProductName     string
		Message         string
		TimeGenerated   time.Time
	}
	q := "SELECT SourceName, EventIdentifier, ProductName, Message, TimeGenerated FROM Win32_ReliabilityRecords WHERE TimeGenerated >= '" + wmiDate(since) + "'"
	if err := winutil.WMIQuery("", q, &rows); err != nil {
		return nil, err
	}
	out := make([]RelRecord, 0, len(rows))
	for _, r := range rows {
		msg := r.Message
		if len(msg) > 300 {
			msg = msg[:300] + "…"
		}
		out = append(out, RelRecord{Source: r.SourceName, EventID: int(r.EventIdentifier), Product: r.ProductName, Message: msg, Time: r.TimeGenerated})
	}
	return out, nil
}

func (winSystem) StabilityIndex() (float64, error) {
	var rows []struct {
		SystemStabilityIndex float64
		TimeGenerated        time.Time
	}
	if err := winutil.WMIQuery("", "SELECT SystemStabilityIndex, TimeGenerated FROM Win32_ReliabilityStabilityMetrics", &rows); err != nil {
		return 0, err
	}
	if len(rows) == 0 {
		return 0, errors.New("aucun indice")
	}
	best := rows[0]
	for _, r := range rows[1:] {
		if r.TimeGenerated.After(best.TimeGenerated) {
			best = r
		}
	}
	return best.SystemStabilityIndex, nil
}

func (winSystem) DriverInfo(module string) (DriverInfo, error) {
	root := os.Getenv("SystemRoot")
	for _, p := range []string{filepath.Join(root, "System32", "drivers", module), filepath.Join(root, "System32", module)} {
		st, err := os.Stat(p)
		if err != nil {
			continue
		}
		fv, _ := winutil.GetFileVersion(p)
		return DriverInfo{Company: fv.Company, Version: fv.FileVersion, Date: st.ModTime()}, nil
	}
	return DriverInfo{}, os.ErrNotExist
}

func (winSystem) Reachable(host string) bool {
	c, err := net.DialTimeout("tcp", net.JoinHostPort(host, "445"), 1500*time.Millisecond)
	if err != nil {
		return false
	}
	c.Close()
	return true
}

func (winSystem) MinidumpDir() string { return filepath.Join(os.Getenv("SystemRoot"), "Minidump") }

func (winSystem) NumCPU() int { return runtime.NumCPU() }
