package minidump

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/maxb1906/etabli/pkg/contract"
)

// BugCheck décrit un code d'arrêt courant (dictionnaire embarqué FR/EN).
type BugCheck struct {
	Code    uint32
	Name    string
	Meaning contract.Text
	Hints   contract.Text
	// AddrParams : indices (0 à 3) des paramètres qui sont des adresses de
	// code, utilisés pour désigner le module fautif.
	AddrParams []int
}

var bugchecks = []BugCheck{
	{0x0A, "IRQL_NOT_LESS_OR_EQUAL",
		contract.T("Un pilote a accédé à la mémoire à un niveau d'interruption trop élevé.", "A driver accessed memory at too high an interrupt level."),
		contract.T("Mettre à jour ou désinstaller le pilote désigné\nTester la mémoire (mdsched)", "Update or remove the named driver\nTest memory (mdsched)"), []int{3}},
	{0x1A, "MEMORY_MANAGEMENT",
		contract.T("Erreur grave du gestionnaire de mémoire, souvent matérielle (RAM) ou pilote.", "Severe memory manager error, often hardware (RAM) or a driver."),
		contract.T("Lancer un diagnostic mémoire\nVérifier les mises à jour du BIOS et des pilotes", "Run a memory diagnostic\nCheck BIOS and driver updates"), nil},
	{0x1E, "KMODE_EXCEPTION_NOT_HANDLED",
		contract.T("Exception non gérée dans un programme en mode noyau (pilote).", "Unhandled exception in kernel-mode code (driver)."),
		contract.T("Identifier et mettre à jour le pilote désigné", "Identify and update the named driver"), []int{1}},
	{0x3B, "SYSTEM_SERVICE_EXCEPTION",
		contract.T("Exception lors d'un appel système, généralement causée par un pilote.", "Exception during a system call, usually caused by a driver."),
		contract.T("Mettre à jour le pilote désigné (graphique, antivirus, VPN…)", "Update the named driver (graphics, antivirus, VPN…)"), []int{1}},
	{0x50, "PAGE_FAULT_IN_NONPAGED_AREA",
		contract.T("Accès à une adresse mémoire invalide (pilote défectueux, RAM, antivirus).", "Invalid memory address referenced (faulty driver, RAM, antivirus)."),
		contract.T("Mettre à jour le pilote désigné\nTester la mémoire", "Update the named driver\nTest memory"), []int{2}},
	{0x7E, "SYSTEM_THREAD_EXCEPTION_NOT_HANDLED",
		contract.T("Un fil système a provoqué une exception non gérée (pilote).", "A system thread raised an unhandled exception (driver)."),
		contract.T("Mettre à jour ou revenir en arrière sur le pilote désigné", "Update or roll back the named driver"), []int{1}},
	{0x7F, "UNEXPECTED_KERNEL_MODE_TRAP",
		contract.T("Interruption inattendue du processeur (matériel, surcadençage, pilote).", "Unexpected processor trap (hardware, overclocking, driver)."),
		contract.T("Vérifier la température et le matériel\nDésactiver tout surcadençage", "Check temperature and hardware\nDisable any overclocking"), nil},
	{0x9F, "DRIVER_POWER_STATE_FAILURE",
		contract.T("Un pilote n'a pas répondu lors d'un changement d'état d'alimentation (veille, arrêt).", "A driver did not complete a power state transition (sleep, shutdown)."),
		contract.T("Mettre à jour les pilotes (réseau, graphique, USB, chipset)\nDésactiver le démarrage rapide pour tester", "Update drivers (network, graphics, USB, chipset)\nDisable Fast Startup to test"), nil},
	{0xC2, "BAD_POOL_CALLER",
		contract.T("Requête mémoire invalide d'un pilote.", "Invalid pool request by a driver."),
		contract.T("Mettre à jour le pilote incriminé (antivirus, filtres)", "Update the offending driver (antivirus, filters)"), nil},
	{0xC4, "DRIVER_VERIFIER_DETECTED_VIOLATION",
		contract.T("Le vérificateur de pilotes a détecté une violation.", "Driver Verifier detected a violation."),
		contract.T("Désactiver le vérificateur (verifier /reset) après identification du pilote", "Disable Driver Verifier (verifier /reset) after identifying the driver"), nil},
	{0xD1, "DRIVER_IRQL_NOT_LESS_OR_EQUAL",
		contract.T("Un pilote a accédé à une mémoire paginable à un niveau d'interruption trop élevé.", "A driver accessed pageable memory at too high an IRQL."),
		contract.T("Mettre à jour le pilote désigné (souvent réseau ou Wi-Fi)", "Update the named driver (often network or Wi-Fi)"), []int{3}},
	{0xEF, "CRITICAL_PROCESS_DIED",
		contract.T("Un processus système critique s'est arrêté.", "A critical system process died."),
		contract.T("DISM /RestoreHealth puis sfc /scannow (Purge : intégrité système)\nVérifier le disque", "DISM /RestoreHealth then sfc /scannow (Purge: system integrity)\nCheck the disk"), nil},
	{0xF4, "CRITICAL_OBJECT_TERMINATION",
		contract.T("Un processus critique s'est terminé, souvent suite à une erreur disque.", "A critical process terminated, often after a disk error."),
		contract.T("Vérifier l'état du disque (SMART) et les câbles", "Check disk health (SMART) and cables"), nil},
	{0x101, "CLOCK_WATCHDOG_TIMEOUT",
		contract.T("Un processeur ne répond plus aux interruptions d'horloge.", "A processor stopped responding to clock interrupts."),
		contract.T("Mettre à jour le BIOS et le chipset\nVérifier la température", "Update BIOS and chipset\nCheck temperature"), nil},
	{0x116, "VIDEO_TDR_FAILURE",
		contract.T("Le pilote graphique n'a pas pu être réinitialisé après un blocage.", "The display driver failed to recover from a timeout."),
		contract.T("Mettre à jour ou réinstaller proprement le pilote graphique", "Update or cleanly reinstall the graphics driver"), nil},
	{0x117, "VIDEO_TDR_TIMEOUT_DETECTED",
		contract.T("Le pilote graphique a cessé de répondre.", "The display driver stopped responding."),
		contract.T("Mettre à jour le pilote graphique", "Update the graphics driver"), nil},
	{0x124, "WHEA_UNCORRECTABLE_ERROR",
		contract.T("Erreur matérielle non corrigible (processeur, mémoire, bus PCIe).", "Uncorrectable hardware error (CPU, memory, PCIe bus)."),
		contract.T("Diagnostic matériel constructeur\nMettre à jour le BIOS\nVérifier la température", "Run the vendor hardware diagnostic\nUpdate the BIOS\nCheck temperature"), nil},
	{0x133, "DPC_WATCHDOG_VIOLATION",
		contract.T("Un appel différé (DPC) a duré trop longtemps : pilote ou micrologiciel de SSD.", "A deferred procedure call ran too long: driver or SSD firmware."),
		contract.T("Mettre à jour le micrologiciel du SSD et le pilote de stockage\nMettre à jour le chipset", "Update SSD firmware and storage driver\nUpdate chipset"), nil},
	{0x139, "KERNEL_SECURITY_CHECK_FAILURE",
		contract.T("Corruption d'une structure noyau détectée (pilote, mémoire).", "Kernel data structure corruption detected (driver, memory)."),
		contract.T("Mettre à jour les pilotes récents\nTester la mémoire", "Update recent drivers\nTest memory"), nil},
	{0x154, "UNEXPECTED_STORE_EXCEPTION",
		contract.T("Erreur du composant de stockage mémoire, souvent liée au disque.", "Memory store component error, often disk related."),
		contract.T("Vérifier le disque et son micrologiciel", "Check disk and firmware"), nil},
	{0x19, "BAD_POOL_HEADER",
		contract.T("En-tête de bloc mémoire corrompu (pilote).", "Corrupted pool header (driver)."),
		contract.T("Mettre à jour antivirus et pilotes de filtre", "Update antivirus and filter drivers"), nil},
	{0x24, "NTFS_FILE_SYSTEM",
		contract.T("Erreur du système de fichiers NTFS.", "NTFS file system error."),
		contract.T("chkdsk C: /scan\nVérifier l'état du disque", "chkdsk C: /scan\nCheck disk health"), nil},
	{0x7A, "KERNEL_DATA_INPAGE_ERROR",
		contract.T("Impossible de relire une page depuis le disque (disque, câble, fichier d'échange).", "Could not read a page back from disk (disk, cable, page file)."),
		contract.T("Vérifier le disque (SMART) et les câbles", "Check disk (SMART) and cables"), nil},
	{0xBE, "ATTEMPTED_WRITE_TO_READONLY_MEMORY",
		contract.T("Un pilote a tenté d'écrire dans une mémoire en lecture seule.", "A driver attempted to write to read-only memory."),
		contract.T("Mettre à jour le pilote désigné", "Update the named driver"), []int{0}},
	{0xFC, "ATTEMPTED_EXECUTE_OF_NOEXECUTE_MEMORY",
		contract.T("Tentative d'exécution de mémoire non exécutable (pilote).", "Attempt to execute non-executable memory (driver)."),
		contract.T("Mettre à jour le pilote désigné", "Update the named driver"), []int{0}},
	{0x109, "CRITICAL_STRUCTURE_CORRUPTION",
		contract.T("Corruption d'une structure critique du noyau (pilote, mémoire, logiciel de triche ou d'émulation).", "Critical kernel structure corruption (driver, memory, anti-cheat or emulation software)."),
		contract.T("Tester la mémoire\nDésinstaller les logiciels qui chargent des pilotes noyau", "Test memory\nRemove software that loads kernel drivers"), nil},
	{0x8E, "KERNEL_MODE_EXCEPTION_NOT_HANDLED",
		contract.T("Exception non gérée en mode noyau.", "Unhandled kernel-mode exception."),
		contract.T("Mettre à jour le pilote désigné\nTester la mémoire", "Update the named driver\nTest memory"), []int{1}},
}

// Lookup renvoie la description d'un code d'arrêt (les variantes 0x1000xxxx
// sont ramenées au code de base pour le texte).
func Lookup(code uint32) (BugCheck, bool) {
	for _, b := range bugchecks {
		if b.Code == code && !b.Meaning.IsZero() {
			return b, true
		}
	}
	if code&0x10000000 != 0 {
		if b, ok := Lookup(code &^ 0x10000000); ok {
			return b, true
		}
	}
	return BugCheck{Code: code, Name: fmt.Sprintf("0x%X", code)}, false
}

// AddressParams renvoie les indices des paramètres qui sont des adresses.
func AddressParams(code uint32) []int {
	for _, b := range bugchecks {
		if b.Code == code && b.AddrParams != nil {
			return b.AddrParams
		}
	}
	if code&0x10000000 != 0 {
		return AddressParams(code &^ 0x10000000)
	}
	return nil
}

// FormatCode rend un code d'arrêt « 0x0000009F ».
func FormatCode(code uint32) string { return fmt.Sprintf("0x%08X", code) }

// ParseBugCheckString lit la chaîne de l'événement 1001 (BugCheck) :
// « 0x0000009f (0x0000000000000003, 0xffff…, 0xffff…, 0xffff…) ».
func ParseBugCheckString(s string) (uint32, [4]uint64, bool) {
	var params [4]uint64
	s = strings.TrimSpace(s)
	head, rest, _ := strings.Cut(s, "(")
	code, err := strconv.ParseUint(strings.TrimPrefix(strings.ToLower(strings.TrimSpace(head)), "0x"), 16, 32)
	if err != nil {
		return 0, params, false
	}
	rest = strings.TrimSuffix(strings.TrimSpace(rest), ")")
	for i, p := range strings.Split(rest, ",") {
		if i >= 4 {
			break
		}
		v, err := strconv.ParseUint(strings.TrimPrefix(strings.ToLower(strings.TrimSpace(p)), "0x"), 16, 64)
		if err == nil {
			params[i] = v
		}
	}
	return uint32(code), params, true
}
