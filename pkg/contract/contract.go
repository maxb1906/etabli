// Package contract définit le contrat commun entre les outils de la suite
// Établi (Baluchon, Loupe, Équerre, Purge) et la console :
//
//	<outil>.exe <commande> [--json] [--out <dossier>] [--profile <fichier>]
//	                       [--dry-run|--apply] [--lang fr|en] [--quiet]
//	<outil>.exe --contract
//
// Sortie dans --out : manifest.json, result.json, report.html, journal.jsonl
// (outils qui écrivent) et artefacts/. Codes de sortie 0 à 5.
//
// L'enveloppe result.json reprend celle du contrat « suite » de Géomètre
// (texte FR/EN pré-rendu, compteurs, lacunes, artefacts) pour qu'une
// passerelle reste possible sans recoder les outils.
package contract

import (
	"encoding/json"
	"time"
)

// Version est la version du contrat implémentée par ce paquet.
const Version = "etabli/1"

// Noms des fichiers produits dans --out.
const (
	ManifestFile = "manifest.json"
	ResultFile   = "result.json"
	ReportFile   = "report.html"
	MarkdownFile = "ticket.md"
	JournalFile  = "journal.jsonl"
	ArtefactsDir = "artefacts"
)

// Codes de sortie du contrat.
const (
	ExitOK        = 0 // OK / conforme
	ExitWarn      = 1 // avertissements
	ExitFail      = 2 // échecs / non conforme
	ExitError     = 3 // erreur d'exécution (droits, prérequis, usage)
	ExitCancelled = 4 // annulé par l'utilisateur
	ExitReboot    = 5 // redémarrage requis
)

// Status est le statut global d'une exécution.
type Status string

const (
	StatusOK        Status = "ok"
	StatusWarn      Status = "warn"
	StatusFail      Status = "fail"
	StatusError     Status = "error"
	StatusCancelled Status = "cancelled"
)

// Rank ordonne les statuts du meilleur au pire.
func (s Status) Rank() int {
	switch s {
	case StatusOK:
		return 0
	case StatusWarn:
		return 1
	case StatusFail:
		return 2
	case StatusCancelled:
		return 3
	case StatusError:
		return 4
	}
	return 5
}

// Worst renvoie le pire des deux statuts.
func Worst(a, b Status) Status {
	if a == "" {
		return b
	}
	if b.Rank() > a.Rank() {
		return b
	}
	return a
}

// ExitCode calcule le code de sortie. Priorité : erreur > annulé > échec >
// redémarrage requis > avertissement > OK.
func ExitCode(s Status, reboot bool) int {
	switch s {
	case StatusError:
		return ExitError
	case StatusCancelled:
		return ExitCancelled
	case StatusFail:
		return ExitFail
	}
	if reboot {
		return ExitReboot
	}
	if s == StatusWarn {
		return ExitWarn
	}
	return ExitOK
}

// Severity est la gravité d'un constat.
type Severity string

const (
	SevCritical Severity = "critical"
	SevHigh     Severity = "high"
	SevMedium   Severity = "medium"
	SevLow      Severity = "low"
	SevInfo     Severity = "info"
)

// Severities liste les gravités de la plus forte à la plus faible.
var Severities = []Severity{SevCritical, SevHigh, SevMedium, SevLow, SevInfo}

// Rank vaut 0 pour critical … 4 pour info, 5 si inconnue.
func (s Severity) Rank() int {
	for i, v := range Severities {
		if v == s {
			return i
		}
	}
	return len(Severities)
}

// ParseSeverity accepte les noms anglais et français (critique, haute,
// moyenne, basse/faible, info).
func ParseSeverity(v string) (Severity, bool) {
	switch v {
	case "critical", "critique":
		return SevCritical, true
	case "high", "haute", "elevee", "élevée":
		return SevHigh, true
	case "medium", "moyenne":
		return SevMedium, true
	case "low", "basse", "faible":
		return SevLow, true
	case "info":
		return SevInfo, true
	}
	return "", false
}

// Risk est le niveau de risque d'une commande ou d'une action.
type Risk string

const (
	RiskNone   Risk = "none"   // lecture seule
	RiskLow    Risk = "low"    // caches
	RiskMedium Risk = "medium" // profils, restauration
	RiskHigh   Risk = "high"   // résidus de pilotes, filtres
)

// Rank ordonne les risques.
func (r Risk) Rank() int {
	switch r {
	case RiskNone:
		return 0
	case RiskLow:
		return 1
	case RiskMedium:
		return 2
	case RiskHigh:
		return 3
	}
	return 4
}

// Admin indique le besoin de droits administrateur.
type Admin string

const (
	AdminNo          Admin = "no"
	AdminRecommended Admin = "recommended"
	AdminRequired    Admin = "required"
)

// Text est un texte pré-rendu en français et en anglais.
type Text struct {
	FR string `json:"fr"`
	EN string `json:"en"`
}

// T construit un Text.
func T(fr, en string) Text { return Text{FR: fr, EN: en} }

// In rend le texte dans la langue demandée, avec repli sur l'autre langue.
func (t Text) In(lang string) string {
	if lang == "en" && t.EN != "" {
		return t.EN
	}
	if t.FR != "" {
		return t.FR
	}
	return t.EN
}

// IsZero indique un texte vide.
func (t Text) IsZero() bool { return t.FR == "" && t.EN == "" }

// FlagSpec décrit une option propre à une commande.
type FlagSpec struct {
	Name string `json:"name"`
	Kind string `json:"kind"` // bool | string | int
	Desc Text   `json:"description"`
}

// CommandInfo décrit une commande dans la réponse de --contract.
type CommandInfo struct {
	Name   string     `json:"name"`
	Desc   Text       `json:"description"`
	Risk   Risk       `json:"risk"`
	Writes bool       `json:"writes"` // modifie le poste (donc simulation par défaut)
	Admin  Admin      `json:"admin"`
	Args   string     `json:"args,omitempty"`
	Flags  []FlagSpec `json:"flags,omitempty"`
	Output bool       `json:"output"` // produit un dossier --out
}

// Info est la réponse JSON de « <outil>.exe --contract ».
type Info struct {
	Contract  string            `json:"contract"`
	Tool      string            `json:"tool"`
	Title     Text              `json:"title"`
	Version   string            `json:"version"`
	OS        string            `json:"os"`
	Arch      string            `json:"arch"`
	Writes    bool              `json:"writes"`
	Commands  []CommandInfo     `json:"commands"`
	Flags     []string          `json:"flags"`
	ExitCodes map[string]string `json:"exit_codes"`
	Outputs   []string          `json:"outputs"`
	Langs     []string          `json:"langs"`
}

// Host décrit le poste.
type Host struct {
	Name   string `json:"name"`
	OS     string `json:"os"`
	Arch   string `json:"arch"`
	Domain string `json:"domain,omitempty"`
}

// Finding est un constat (conclusion Loupe, écart Équerre, action Purge…).
type Finding struct {
	ID       string            `json:"id"`
	Severity Severity          `json:"severity"`
	Title    Text              `json:"title"`
	Hint     Text              `json:"hint,omitzero"`
	Params   map[string]string `json:"params,omitempty"`
	// Link renvoie vers une action d'un autre outil, par exemple
	// « purge:cache.wu » : la console propose alors l'action correspondante.
	Link string `json:"link,omitempty"`
}

// Gap est une partie de l'analyse non réalisée (droits, indisponible…).
type Gap struct {
	Reason string `json:"reason"` // not_admin, not_windows, unavailable, skipped, timeout…
	Impact Text   `json:"impact"`
}

// Counts compte les constats par gravité.
type Counts struct {
	Critical int `json:"critical"`
	High     int `json:"high"`
	Medium   int `json:"medium"`
	Low      int `json:"low"`
	Info     int `json:"info"`
}

// Add incrémente le compteur de la gravité donnée.
func (c *Counts) Add(s Severity) {
	switch s {
	case SevCritical:
		c.Critical++
	case SevHigh:
		c.High++
	case SevMedium:
		c.Medium++
	case SevLow:
		c.Low++
	default:
		c.Info++
	}
}

// FileHash est l'empreinte d'un fichier produit.
type FileHash struct {
	Path   string `json:"path"` // relatif à --out, séparateur « / »
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size"`
}

// Result est l'enveloppe commune result.json.
type Result struct {
	Contract       string          `json:"contract"`
	Schema         string          `json:"schema"` // schéma de Data, ex. « loupe/1 »
	Tool           string          `json:"tool"`
	Version        string          `json:"version"`
	Command        string          `json:"command"`
	Profile        string          `json:"profile,omitempty"`
	Mode           string          `json:"mode"` // dry-run | apply | read-only
	Host           Host            `json:"host"`
	User           string          `json:"user"`
	Admin          bool            `json:"admin"`
	Started        time.Time       `json:"started"`
	Ended          time.Time       `json:"ended"`
	Status         Status          `json:"status"`
	ExitCode       int             `json:"exit_code"`
	RebootRequired bool            `json:"reboot_required"`
	Summary        []Text          `json:"summary"`
	Counts         Counts          `json:"counts"`
	Findings       []Finding       `json:"findings"`
	Gaps           []Gap           `json:"gaps"`
	Artifacts      []FileHash      `json:"artifacts"`
	Data           json.RawMessage `json:"data,omitempty"`
}

// Manifest est le fichier manifest.json, écrit en dernier.
type Manifest struct {
	Contract string     `json:"contract"`
	Tool     string     `json:"tool"`
	Version  string     `json:"version"`
	Command  string     `json:"command"`
	Mode     string     `json:"mode"`
	Host     Host       `json:"host"`
	User     string     `json:"user"`
	Started  time.Time  `json:"started"`
	Ended    time.Time  `json:"ended"`
	Status   Status     `json:"status"`
	ExitCode int        `json:"exit_code"`
	Files    []FileHash `json:"files"`
}

// ExitCodeDescriptions documente les codes de sortie dans --contract.
var ExitCodeDescriptions = map[string]string{
	"0": "ok",
	"1": "warnings",
	"2": "failures / non compliant",
	"3": "execution error (rights, prerequisites, usage)",
	"4": "cancelled by user",
	"5": "reboot required",
}
