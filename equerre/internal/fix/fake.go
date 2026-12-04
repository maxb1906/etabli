package fix

import (
	"errors"

	"github.com/maxb1906/socle/v2/winutil"
)

// Fake est un système en mémoire (tests).
type Fake struct {
	Reg      *winutil.MemRegistry
	Services map[string]Svc
	FailSvc  bool
}

// NewFake crée un système factice.
func NewFake() *Fake { return &Fake{Reg: winutil.NewMemRegistry(), Services: map[string]Svc{}} }

func (f *Fake) Registry() winutil.Registry { return f.Reg }
func (f *Fake) Service(n string) (Svc, error) {
	s, ok := f.Services[n]
	if !ok {
		return s, errors.New("absent")
	}
	return s, nil
}
func (f *Fake) SetService(n string, s Svc) error {
	if f.FailSvc {
		return errors.New("accès refusé")
	}
	f.Services[n] = s
	return nil
}
