// Package collect rassemble les constats de Loupe (démarrage, ouverture de
// session, instabilité, consommation, énergie, fiabilité). Les noms JSON sont
// ceux utilisés par les règles (internal/rules/rules.yaml).
package collect

import (
	"context"
	"time"

	"github.com/maxb1906/etabli/pkg/contract"
	"github.com/maxb1906/etabli/pkg/winutil"
)

// Diagnosis est le résultat complet (data de result.json, schéma loupe/1).
type Diagnosis struct {
	PeriodeJours int                `json:"periode_jours"`
	Boot         Boot               `json:"boot"`
	Session      Logon              `json:"session"`
	BSOD         BSOD               `json:"bsod"`
	Fiabilite    Reliability        `json:"fiabilite"`
	Conso        Procs              `json:"conso"`
	Energie      Power              `json:"energie"`
	Conclusions  []contract.Finding `json:"conclusions"`
	Lacunes      []contract.Gap     `json:"lacunes"`
}

// Boot regroupe les mesures de démarrage et d'arrêt.
type Boot struct {
	Source               string        `json:"source"` // diagnostics-performance | kernel-general | aucune
	Dernier              *BootRun      `json:"dernier,omitempty"`
	Historique           []BootRun     `json:"historique"`
	MoyenneMs            int64         `json:"moyenne_ms"`
	Degradations         []Degradation `json:"degradations"`
	Arrets               []BootRun     `json:"arrets"`
	ArretsLents          []Degradation `json:"arrets_lents"`
	DemarrageRapide      bool          `json:"demarrage_rapide"`
	DernierDemarrage     time.Time     `json:"dernier_demarrage_noyau"`
	UptimeJours          float64       `json:"uptime_jours"`
	TypeDernierDemarrage string        `json:"type_dernier_demarrage,omitempty"` // froid | rapide | reprise
}

// BootRun est un démarrage (événement 100) ou un arrêt (200).
type BootRun struct {
	Date        time.Time `json:"date"`
	TotalMs     int64     `json:"total_ms"`
	PrincipalMs int64     `json:"chemin_principal_ms,omitempty"`
	PostMs      int64     `json:"post_demarrage_ms,omitempty"`
}

// Degradation est un élément qui a ralenti le démarrage ou l'arrêt
// (événements 101 à 110, 201 à 203), agrégé par fichier.
type Degradation struct {
	Type          string    `json:"type"` // application | pilote | service | systeme
	EventID       int       `json:"evenement"`
	Nom           string    `json:"nom"`
	Fichier       string    `json:"fichier"`
	TotalMs       int64     `json:"total_ms"`
	DegradationMs int64     `json:"degradation_ms"`
	Occurrences   int       `json:"occurrences"`
	Derniere      time.Time `json:"derniere"`
}

// Logon regroupe l'ouverture de session.
type Logon struct {
	GPO       GPO              `json:"gpo"`
	Services  []ServiceFailure `json:"services"`
	Profil    Profile          `json:"profil"`
	Demarrage Startup          `json:"demarrage"`
	Lecteurs  []NetDrive       `json:"lecteurs"`
}

// GPO décrit le dernier traitement des stratégies de groupe.
type GPO struct {
	Disponible    bool      `json:"disponible"`
	OrdinateurMs  int64     `json:"ordinateur_ms"`
	UtilisateurMs int64     `json:"utilisateur_ms"`
	Date          time.Time `json:"date"`
	CSE           []Timed   `json:"cse"`
	Scripts       []Timed   `json:"scripts"`
}

// Timed est une extension GPO ou un script avec sa durée.
type Timed struct {
	Nom     string    `json:"nom"`
	TempsMs int64     `json:"temps_ms"`
	Erreur  int64     `json:"erreur"`
	Date    time.Time `json:"date"`
}

// ServiceFailure agrège les erreurs du gestionnaire de services.
type ServiceFailure struct {
	Nom         string    `json:"nom"`
	Evenements  []int     `json:"evenements"`
	Occurrences int       `json:"occurrences"`
	Derniere    time.Time `json:"derniere"`
}

// Profile compte les incidents du service de profils utilisateur.
type Profile struct {
	Temporaire     int       `json:"temporaire"`      // 1511
	Sauvegarde     int       `json:"sauvegarde"`      // 1515
	FuitesRegistre int       `json:"fuites_registre"` // 1530
	Derniere       time.Time `json:"derniere"`
}

// Startup liste les applications lancées à l'ouverture de session.
type Startup struct {
	Entrees []StartupEntry `json:"entrees"`
	Actives int            `json:"actives"`
	Total   int            `json:"total"`
}

// StartupEntry est une application au démarrage.
type StartupEntry struct {
	Nom      string `json:"nom"`
	Commande string `json:"commande"`
	Source   string `json:"source"` // HKLM\Run, HKCU\Run, Wow6432\Run, dossier, tâche…
	Actif    bool   `json:"actif"`
}

// NetDrive est un lecteur réseau persistant.
type NetDrive struct {
	Nom       string `json:"nom"` // lettre
	Chemin    string `json:"chemin"`
	Joignable bool   `json:"joignable"`
}

// BSOD regroupe l'instabilité.
type BSOD struct {
	Plantages      []Crash    `json:"plantages"`
	Total30j       int        `json:"total_30j"`
	TotalPeriode   int        `json:"total_periode"`
	ArretsBrutaux  []Shutdown `json:"arrets_brutaux"`
	Brutaux30j     int        `json:"brutaux_30j"`
	WHEA           WHEA       `json:"whea"`
	Minidumps      []DumpInfo `json:"minidumps"`
	MinidumpsLus   bool       `json:"minidumps_lus"`
	Groupes        []Group    `json:"groupes"`
	Debogueur      string     `json:"debogueur,omitempty"`
	MinidumpsTotal int        `json:"minidumps_total"`
}

// Crash est un écran bleu (événement 1001, 41 avec code, ou minidump).
type Crash struct {
	Date    time.Time `json:"date"`
	Code    string    `json:"code"`
	CodeNom string    `json:"code_nom"`
	Params  []string  `json:"parametres"`
	Source  string    `json:"source"`
	Fichier string    `json:"fichier,omitempty"`
}

// Shutdown est un arrêt non propre (Kernel-Power 41 sans code, 6008).
type Shutdown struct {
	Date   time.Time `json:"date"`
	Source string    `json:"source"`
}

// WHEA compte les erreurs matérielles.
type WHEA struct {
	Total    int            `json:"total"`
	ParID    map[string]int `json:"par_evenement"`
	Derniere time.Time      `json:"derniere"`
}

// DumpInfo résume un minidump.
type DumpInfo struct {
	Fichier    string    `json:"fichier"`
	Date       time.Time `json:"date"`
	Code       string    `json:"code"`
	CodeNom    string    `json:"code_nom"`
	Suspect    string    `json:"suspect"`
	Confiance  string    `json:"confiance"` // haute (cdb) | moyenne | faible
	Editeur    string    `json:"editeur"`
	Version    string    `json:"version"`
	DatePilote string    `json:"date_pilote"`
	Microsoft  bool      `json:"microsoft"`
	Modules    int       `json:"modules"`
	Analyse    string    `json:"analyse,omitempty"` // extrait de !analyze -v
	Erreur     string    `json:"erreur,omitempty"`
}

// Group regroupe les plantages par cause probable.
type Group struct {
	Nom         string    `json:"nom"` // module suspect ou nom du code
	Module      string    `json:"module"`
	Code        string    `json:"code"`
	CodeNom     string    `json:"code_nom"`
	Occurrences int       `json:"occurrences"`
	Derniere    time.Time `json:"derniere"`
	Editeur     string    `json:"editeur"`
	Version     string    `json:"version"`
	DatePilote  string    `json:"date_pilote"`
	Confiance   string    `json:"confiance"`
	Microsoft   bool      `json:"microsoft"`
}

// Reliability résume le moniteur de fiabilité.
type Reliability struct {
	Disponible         bool       `json:"disponible"`
	Indice             *float64   `json:"indice,omitempty"` // absent si inconnu
	MajEchec30j        int        `json:"maj_echec_30j"`
	PlantagesApplis30j int        `json:"plantages_applis_30j"`
	Applis             []AppCrash `json:"applis"`
	Echecs             []RelEvent `json:"echecs_maj"`
}

// AppCrash compte les plantages d'une application.
type AppCrash struct {
	Nom       string    `json:"nom"`
	Plantages int       `json:"plantages"`
	Blocages  int       `json:"blocages"`
	Derniere  time.Time `json:"derniere"`
}

// RelEvent est un enregistrement du moniteur de fiabilité.
type RelEvent struct {
	Date    time.Time `json:"date"`
	Produit string    `json:"produit"`
	Message string    `json:"message"`
}

// Procs regroupe la consommation.
type Procs struct {
	Instantane  []ProcInfo `json:"instantane"`
	Memoire     MemInfo    `json:"memoire"`
	Echantillon *Sampling  `json:"echantillon,omitempty"`
	Fuites      []Leak     `json:"fuites"`
}

// ProcInfo est un processus dans l'instantané.
type ProcInfo struct {
	Nom     string  `json:"nom"`
	PID     uint32  `json:"pid"`
	RamMo   float64 `json:"ram_mo"` // mémoire privée
	WSMo    float64 `json:"ws_mo"`
	CPUSec  float64 `json:"cpu_s"`
	Handles uint32  `json:"handles"`
}

// MemInfo décrit la mémoire du poste.
type MemInfo struct {
	TotalMo          float64 `json:"total_mo"`
	DispoMo          float64 `json:"dispo_mo"`
	ChargePct        float64 `json:"charge_pct"`
	EngagementMo     float64 `json:"engagement_mo"`
	LimiteMo         float64 `json:"limite_mo"`
	EngagementPct    float64 `json:"engagement_pct"`
	FichierEchangeMo float64 `json:"fichier_echange_mo"`
}

// Sampling est le résultat de l'échantillonnage.
type Sampling struct {
	Minutes      int        `json:"minutes"`
	Echantillons int        `json:"echantillons"`
	TopCPU       []ProcStat `json:"top_cpu"`
	TopRAM       []ProcStat `json:"top_ram"`
}

// ProcStat agrège un processus échantillonné.
type ProcStat struct {
	Nom        string  `json:"nom"`
	PID        uint32  `json:"pid"`
	CPUMoyen   float64 `json:"cpu_moyen"`
	CPUPic     float64 `json:"cpu_pic"`
	RamMoyenMo float64 `json:"ram_moyen_mo"`
	RamPicMo   float64 `json:"ram_pic_mo"`
}

// Leak est une fuite mémoire probable.
type Leak struct {
	Nom          string  `json:"nom"`
	PID          uint32  `json:"pid"`
	DebutMo      float64 `json:"debut_mo"`
	FinMo        float64 `json:"fin_mo"`
	CroissanceMo float64 `json:"croissance_mo"`
}

// Power regroupe l'énergie.
type Power struct {
	Batteries       []Battery   `json:"batteries"`
	SRUM            []AppEnergy `json:"srum"`
	SRUMDisponible  bool        `json:"srum_disponible"`
	VeilleModerne   bool        `json:"veille_moderne"`
	MinuteursReveil string      `json:"minuteurs_reveil,omitempty"`
	DernierReveil   string      `json:"dernier_reveil,omitempty"`
	Artefacts       []string    `json:"artefacts"`
}

// Battery décrit l'usure d'une batterie.
type Battery struct {
	Nom             string  `json:"nom"`
	ConceptionMWh   int64   `json:"conception_mwh"`
	PleineChargeMWh int64   `json:"pleine_charge_mwh"`
	Cycles          int64   `json:"cycles"`
	SantePct        float64 `json:"sante_pct"`
}

// AppEnergy est la consommation SRUM d'une application.
type AppEnergy struct {
	Nom     string  `json:"nom"`
	Energie float64 `json:"energie"`
	CPUSec  float64 `json:"cpu_s"`
}

// ProcSample est un relevé brut d'un processus.
type ProcSample struct {
	PID          uint32
	Name         string
	PrivateBytes uint64
	WorkingSet   uint64
	CPU          time.Duration
	Handles      uint32
}

// StartupFile est un raccourci d'un dossier Démarrage.
type StartupFile struct {
	Name   string
	Target string
	Common bool
}

// LogonTask est une tâche planifiée déclenchée à l'ouverture de session.
type LogonTask struct {
	Path    string
	Command string
	Enabled bool
}

// RelRecord est un enregistrement Win32_ReliabilityRecords.
type RelRecord struct {
	Source  string
	EventID int
	Product string
	Message string
	Time    time.Time
}

// DriverInfo décrit un pilote présent sur le poste.
type DriverInfo struct {
	Company string
	Version string
	Date    time.Time
}

// System donne accès aux API Windows sans équivalent dans winutil.
type System interface {
	LastBootTime() (time.Time, error)
	Uptime() time.Duration
	Processes() ([]ProcSample, error)
	Memory() (MemInfo, error)
	StartupFolders() []StartupFile
	LogonTasks() ([]LogonTask, error)
	Reliability(since time.Time) ([]RelRecord, error)
	StabilityIndex() (float64, error)
	DriverInfo(module string) (DriverInfo, error)
	Reachable(host string) bool
	MinidumpDir() string
	NumCPU() int
}

// Env est l'environnement d'une collecte.
type Env struct {
	Ctx            context.Context
	Events         winutil.EventSource
	Reg            winutil.Registry
	Run            winutil.Runner
	Sys            System
	Now            time.Time
	Admin          bool
	Days           int
	SampleMinutes  int
	SampleInterval time.Duration
	ArtefactDir    string // dossier des pièces jointes (powercfg)
	TempDir        string
	Debugger       string // chemin de cdb.exe/kd.exe s'il est présent
	Progress       func(pct int, label string)

	gaps []contract.Gap
}

// Gap enregistre une lacune.
func (e *Env) Gap(reason string, impact contract.Text) {
	e.gaps = append(e.gaps, contract.Gap{Reason: reason, Impact: impact})
}

func (e *Env) progress(pct int, label string) {
	if e.Progress != nil {
		e.Progress(pct, label)
	}
}

// Since renvoie le début de la période analysée.
func (e *Env) Since() time.Time { return e.Now.AddDate(0, 0, -e.Days) }
