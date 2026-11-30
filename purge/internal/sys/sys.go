// Package sys donne à Purge accès aux opérations Windows sans équivalent
// dans pkg/winutil : comptes, profils (WMI), services, processus, tâches
// planifiées, minifiltres, fournisseurs WFP, SecurityCenter2. Les tests
// utilisent un faux (Fake).
package sys

import (
	"context"
	"errors"
	"time"

	"github.com/maxb1906/etabli/pkg/winutil"
)

// Task est une tâche planifiée avec action d'exécution.
type Task struct {
	Path    string // \Dossier\Nom
	Command string // exécutable de la première action
	Args    string
	Enabled bool
}

// AVEntry est un produit de SecurityCenter2.
type AVEntry struct {
	Name string
	Path string
	GUID string
}

// Paths regroupe les dossiers système utiles.
type Paths struct {
	Windows      string
	SystemDrive  string // C:
	ProgramData  string
	ProgramFiles []string
	UsersDir     string // C:\Users
	UserTemp     string
	UserLocalApp string
	UserRoamApp  string
	UserProfile  string
	DataDir      string // C:\ProgramData\Purge
}

// System regroupe les opérations système.
type System interface {
	Paths() Paths
	CurrentUserSID() string
	ResolveSID(sid string) (string, bool)
	DeleteProfileWMI(sid string) error
	ServiceState(name string) (string, error) // running | stopped | absent
	StopService(ctx context.Context, name string) error
	StartService(name string) error
	DeleteService(name string) error
	KillProcess(image string) (int, error)
	StartProcess(exe string, args ...string) error
	Tasks() ([]Task, error)
	TaskXML(path string) (string, error)
	DeleteTask(path string) error
	RegisterTask(path, xml string) error
	MiniFilters() ([]string, error)
	WFPProviders() ([]string, error)
	SecurityCenterAV() ([]AVEntry, error)
	DeleteSecurityCenterAV(guid string) error
	FreeSpace(drive string) (uint64, error)
	Run(ctx context.Context, timeout time.Duration, name string, args ...string) (winutil.CmdOutput, error)
}

// ErrAbsent signale un service ou une tâche introuvable.
var ErrAbsent = errors.New("absent")
