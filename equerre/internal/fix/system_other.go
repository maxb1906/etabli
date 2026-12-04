//go:build !windows

package fix

import (
	"errors"

	"github.com/maxb1906/socle/v2/winutil"
)

type other struct{}

var errWin = errors.New("Windows uniquement")

// Real renvoie le système réel (Windows uniquement).
func Real() System { return other{} }

func (other) Registry() winutil.Registry   { return winutil.NewMemRegistry() }
func (other) Service(string) (Svc, error)  { return Svc{}, errWin }
func (other) SetService(string, Svc) error { return errWin }
