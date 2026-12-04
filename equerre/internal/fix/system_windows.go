//go:build windows

package fix

import (
	"errors"
	"time"

	"github.com/maxb1906/socle/v2/winutil"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
)

type real struct{}

// Real renvoie le système Windows.
func Real() System { return real{} }

func (real) Registry() winutil.Registry { return winutil.SystemRegistry() }

var startNames = map[uint32]string{mgr.StartAutomatic: "auto", mgr.StartManual: "manual", mgr.StartDisabled: "disabled"}

func startCode(s string) (uint32, bool) {
	for k, v := range startNames {
		if v == s {
			return k, true
		}
	}
	return 0, false
}

func (real) Service(name string) (Svc, error) {
	m, err := mgr.Connect()
	if err != nil {
		return Svc{}, err
	}
	defer m.Disconnect()
	s, err := m.OpenService(name)
	if err != nil {
		return Svc{}, err
	}
	defer s.Close()
	cfg, err := s.Config()
	if err != nil {
		return Svc{}, err
	}
	st, err := s.Query()
	if err != nil {
		return Svc{}, err
	}
	return Svc{StartType: startNames[cfg.StartType], Running: st.State == svc.Running}, nil
}

func (real) SetService(name string, want Svc) error {
	m, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer m.Disconnect()
	s, err := m.OpenService(name)
	if err != nil {
		return err
	}
	defer s.Close()
	cfg, err := s.Config()
	if err != nil {
		return err
	}
	if code, ok := startCode(want.StartType); ok && code != cfg.StartType {
		cfg.StartType = code
		if err := s.UpdateConfig(cfg); err != nil {
			return err
		}
	}
	st, err := s.Query()
	if err != nil {
		return err
	}
	switch {
	case want.Running && st.State != svc.Running:
		if err := s.Start(); err != nil {
			return err
		}
		return wait(s, svc.Running)
	case !want.Running && st.State == svc.Running:
		if _, err := s.Control(svc.Stop); err != nil {
			return err
		}
		return wait(s, svc.Stopped)
	}
	return nil
}

func wait(s *mgr.Service, want svc.State) error {
	for i := 0; i < 60; i++ {
		if st, err := s.Query(); err == nil && st.State == want {
			return nil
		}
		time.Sleep(500 * time.Millisecond)
	}
	return errors.New("délai dépassé en attendant le service")
}
