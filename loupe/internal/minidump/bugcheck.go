package minidump

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/maxb1906/socle/v2/suite"
)

// BugCheck décrit un code d'arrêt courant (dictionnaire embarqué FR/EN).
type BugCheck struct {
	Code    uint32
	Name    string
	Meaning suite.Text
	Hints   suite.Text
	// AddrParams : indices (0 à 3) des paramètres qui sont des adresses de
	// code, utilisés pour désigner le module fautif.
	AddrParams []int
}

var bugchecks = []BugCheck{
	{0x0A, "IRQL_NOT_LESS_OR_EQUAL",
		suite.T3("Un pilote a accédé à la mémoire à un niveau d'interruption trop élevé.", "Een stuurprogramma heeft geheugen benaderd op een te hoog interruptniveau.", "A driver accessed memory at too high an interrupt level."),
		suite.T3("Mettre à jour ou désinstaller le pilote désigné\nTester la mémoire (mdsched)", "Het genoemde stuurprogramma bijwerken of verwijderen\nHet geheugen testen (mdsched)", "Update or remove the named driver\nTest memory (mdsched)"), []int{3}},
	{0x1A, "MEMORY_MANAGEMENT",
		suite.T3("Erreur grave du gestionnaire de mémoire, souvent matérielle (RAM) ou pilote.", "Ernstige fout van het geheugenbeheer, vaak hardware (RAM) of een stuurprogramma.", "Severe memory manager error, often hardware (RAM) or a driver."),
		suite.T3("Lancer un diagnostic mémoire\nVérifier les mises à jour du BIOS et des pilotes", "Een geheugendiagnose uitvoeren\nBIOS- en stuurprogramma-updates controleren", "Run a memory diagnostic\nCheck BIOS and driver updates"), nil},
	{0x1E, "KMODE_EXCEPTION_NOT_HANDLED",
		suite.T3("Exception non gérée dans un programme en mode noyau (pilote).", "Onbehandelde uitzondering in kernelcode (stuurprogramma).", "Unhandled exception in kernel-mode code (driver)."),
		suite.T3("Identifier et mettre à jour le pilote désigné", "Het genoemde stuurprogramma identificeren en bijwerken", "Identify and update the named driver"), []int{1}},
	{0x3B, "SYSTEM_SERVICE_EXCEPTION",
		suite.T3("Exception lors d'un appel système, généralement causée par un pilote.", "Uitzondering tijdens een systeemaanroep, meestal veroorzaakt door een stuurprogramma.", "Exception during a system call, usually caused by a driver."),
		suite.T3("Mettre à jour le pilote désigné (graphique, antivirus, VPN…)", "Het genoemde stuurprogramma bijwerken (grafisch, antivirus, VPN…)", "Update the named driver (graphics, antivirus, VPN…)"), []int{1}},
	{0x50, "PAGE_FAULT_IN_NONPAGED_AREA",
		suite.T3("Accès à une adresse mémoire invalide (pilote défectueux, RAM, antivirus).", "Ongeldig geheugenadres benaderd (defect stuurprogramma, RAM, antivirus).", "Invalid memory address referenced (faulty driver, RAM, antivirus)."),
		suite.T3("Mettre à jour le pilote désigné\nTester la mémoire", "Het genoemde stuurprogramma bijwerken\nHet geheugen testen", "Update the named driver\nTest memory"), []int{2}},
	{0x7E, "SYSTEM_THREAD_EXCEPTION_NOT_HANDLED",
		suite.T3("Un fil système a provoqué une exception non gérée (pilote).", "Een systeemthread gaf een onbehandelde uitzondering (stuurprogramma).", "A system thread raised an unhandled exception (driver)."),
		suite.T3("Mettre à jour ou revenir en arrière sur le pilote désigné", "Het genoemde stuurprogramma bijwerken of terugzetten", "Update or roll back the named driver"), []int{1}},
	{0x7F, "UNEXPECTED_KERNEL_MODE_TRAP",
		suite.T3("Interruption inattendue du processeur (matériel, surcadençage, pilote).", "Onverwachte processortrap (hardware, overklokken, stuurprogramma).", "Unexpected processor trap (hardware, overclocking, driver)."),
		suite.T3("Vérifier la température et le matériel\nDésactiver tout surcadençage", "Temperatuur en hardware controleren\nElke overklokking uitschakelen", "Check temperature and hardware\nDisable any overclocking"), nil},
	{0x9F, "DRIVER_POWER_STATE_FAILURE",
		suite.T3("Un pilote n'a pas répondu lors d'un changement d'état d'alimentation (veille, arrêt).", "Een stuurprogramma heeft een overgang van energietoestand niet voltooid (slaapstand, afsluiten).", "A driver did not complete a power state transition (sleep, shutdown)."),
		suite.T3("Mettre à jour les pilotes (réseau, graphique, USB, chipset)\nDésactiver le démarrage rapide pour tester", "Stuurprogramma's bijwerken (netwerk, grafisch, USB, chipset)\nSnel opstarten uitschakelen om te testen", "Update drivers (network, graphics, USB, chipset)\nDisable Fast Startup to test"), nil},
	{0xC2, "BAD_POOL_CALLER",
		suite.T3("Requête mémoire invalide d'un pilote.", "Ongeldig poolverzoek door een stuurprogramma.", "Invalid pool request by a driver."),
		suite.T3("Mettre à jour le pilote incriminé (antivirus, filtres)", "Het betrokken stuurprogramma bijwerken (antivirus, filters)", "Update the offending driver (antivirus, filters)"), nil},
	{0xC4, "DRIVER_VERIFIER_DETECTED_VIOLATION",
		suite.T3("Le vérificateur de pilotes a détecté une violation.", "Driver Verifier heeft een overtreding gedetecteerd.", "Driver Verifier detected a violation."),
		suite.T3("Désactiver le vérificateur (verifier /reset) après identification du pilote", "Driver Verifier uitschakelen (verifier /reset) na identificatie van het stuurprogramma", "Disable Driver Verifier (verifier /reset) after identifying the driver"), nil},
	{0xD1, "DRIVER_IRQL_NOT_LESS_OR_EQUAL",
		suite.T3("Un pilote a accédé à une mémoire paginable à un niveau d'interruption trop élevé.", "Een stuurprogramma heeft wisselbaar geheugen benaderd op een te hoge IRQL.", "A driver accessed pageable memory at too high an IRQL."),
		suite.T3("Mettre à jour le pilote désigné (souvent réseau ou Wi-Fi)", "Het genoemde stuurprogramma bijwerken (vaak netwerk of wifi)", "Update the named driver (often network or Wi-Fi)"), []int{3}},
	{0xEF, "CRITICAL_PROCESS_DIED",
		suite.T3("Un processus système critique s'est arrêté.", "Een kritiek systeemproces is gestopt.", "A critical system process died."),
		suite.T3("DISM /RestoreHealth puis sfc /scannow (Purge : intégrité système)\nVérifier le disque", "DISM /RestoreHealth en daarna sfc /scannow (Purge: systeemintegriteit)\nDe schijf controleren", "DISM /RestoreHealth then sfc /scannow (Purge: system integrity)\nCheck the disk"), nil},
	{0xF4, "CRITICAL_OBJECT_TERMINATION",
		suite.T3("Un processus critique s'est terminé, souvent suite à une erreur disque.", "Een kritiek proces is beëindigd, vaak na een schijffout.", "A critical process terminated, often after a disk error."),
		suite.T3("Vérifier l'état du disque (SMART) et les câbles", "De gezondheid van de schijf (SMART) en de kabels controleren", "Check disk health (SMART) and cables"), nil},
	{0x101, "CLOCK_WATCHDOG_TIMEOUT",
		suite.T3("Un processeur ne répond plus aux interruptions d'horloge.", "Een processor reageert niet meer op klokinterrupts.", "A processor stopped responding to clock interrupts."),
		suite.T3("Mettre à jour le BIOS et le chipset\nVérifier la température", "BIOS en chipset bijwerken\nDe temperatuur controleren", "Update BIOS and chipset\nCheck temperature"), nil},
	{0x116, "VIDEO_TDR_FAILURE",
		suite.T3("Le pilote graphique n'a pas pu être réinitialisé après un blocage.", "Het beeldschermstuurprogramma kon zich niet herstellen na een time-out.", "The display driver failed to recover from a timeout."),
		suite.T3("Mettre à jour ou réinstaller proprement le pilote graphique", "Het grafische stuurprogramma bijwerken of netjes opnieuw installeren", "Update or cleanly reinstall the graphics driver"), nil},
	{0x117, "VIDEO_TDR_TIMEOUT_DETECTED",
		suite.T3("Le pilote graphique a cessé de répondre.", "Het beeldschermstuurprogramma reageert niet meer.", "The display driver stopped responding."),
		suite.T3("Mettre à jour le pilote graphique", "Het grafische stuurprogramma bijwerken", "Update the graphics driver"), nil},
	{0x124, "WHEA_UNCORRECTABLE_ERROR",
		suite.T3("Erreur matérielle non corrigible (processeur, mémoire, bus PCIe).", "Niet-corrigeerbare hardwarefout (CPU, geheugen, PCIe-bus).", "Uncorrectable hardware error (CPU, memory, PCIe bus)."),
		suite.T3("Diagnostic matériel constructeur\nMettre à jour le BIOS\nVérifier la température", "De hardwarediagnose van de fabrikant uitvoeren\nHet BIOS bijwerken\nDe temperatuur controleren", "Run the vendor hardware diagnostic\nUpdate the BIOS\nCheck temperature"), nil},
	{0x133, "DPC_WATCHDOG_VIOLATION",
		suite.T3("Un appel différé (DPC) a duré trop longtemps : pilote ou micrologiciel de SSD.", "Een uitgestelde procedure-aanroep duurde te lang: stuurprogramma of SSD-firmware.", "A deferred procedure call ran too long: driver or SSD firmware."),
		suite.T3("Mettre à jour le micrologiciel du SSD et le pilote de stockage\nMettre à jour le chipset", "SSD-firmware en opslagstuurprogramma bijwerken\nChipset bijwerken", "Update SSD firmware and storage driver\nUpdate chipset"), nil},
	{0x139, "KERNEL_SECURITY_CHECK_FAILURE",
		suite.T3("Corruption d'une structure noyau détectée (pilote, mémoire).", "Beschadiging van een kernelgegevensstructuur gedetecteerd (stuurprogramma, geheugen).", "Kernel data structure corruption detected (driver, memory)."),
		suite.T3("Mettre à jour les pilotes récents\nTester la mémoire", "Recente stuurprogramma's bijwerken\nHet geheugen testen", "Update recent drivers\nTest memory"), nil},
	{0x154, "UNEXPECTED_STORE_EXCEPTION",
		suite.T3("Erreur du composant de stockage mémoire, souvent liée au disque.", "Fout in het onderdeel geheugenopslag, vaak schijfgerelateerd.", "Memory store component error, often disk related."),
		suite.T3("Vérifier le disque et son micrologiciel", "Schijf en firmware controleren", "Check disk and firmware"), nil},
	{0x19, "BAD_POOL_HEADER",
		suite.T3("En-tête de bloc mémoire corrompu (pilote).", "Beschadigde poolheader (stuurprogramma).", "Corrupted pool header (driver)."),
		suite.T3("Mettre à jour antivirus et pilotes de filtre", "Antivirus- en filterstuurprogramma's bijwerken", "Update antivirus and filter drivers"), nil},
	{0x24, "NTFS_FILE_SYSTEM",
		suite.T3("Erreur du système de fichiers NTFS.", "Fout in het NTFS-bestandssysteem.", "NTFS file system error."),
		suite.T3("chkdsk C: /scan\nVérifier l'état du disque", "chkdsk C: /scan\nDe gezondheid van de schijf controleren", "chkdsk C: /scan\nCheck disk health"), nil},
	{0x7A, "KERNEL_DATA_INPAGE_ERROR",
		suite.T3("Impossible de relire une page depuis le disque (disque, câble, fichier d'échange).", "Een pagina kon niet van de schijf worden teruggelezen (schijf, kabel, wisselbestand).", "Could not read a page back from disk (disk, cable, page file)."),
		suite.T3("Vérifier le disque (SMART) et les câbles", "Schijf (SMART) en kabels controleren", "Check disk (SMART) and cables"), nil},
	{0xBE, "ATTEMPTED_WRITE_TO_READONLY_MEMORY",
		suite.T3("Un pilote a tenté d'écrire dans une mémoire en lecture seule.", "Een stuurprogramma probeerde naar alleen-lezengeheugen te schrijven.", "A driver attempted to write to read-only memory."),
		suite.T3("Mettre à jour le pilote désigné", "Het genoemde stuurprogramma bijwerken", "Update the named driver"), []int{0}},
	{0xFC, "ATTEMPTED_EXECUTE_OF_NOEXECUTE_MEMORY",
		suite.T3("Tentative d'exécution de mémoire non exécutable (pilote).", "Poging om niet-uitvoerbaar geheugen uit te voeren (stuurprogramma).", "Attempt to execute non-executable memory (driver)."),
		suite.T3("Mettre à jour le pilote désigné", "Het genoemde stuurprogramma bijwerken", "Update the named driver"), []int{0}},
	{0x109, "CRITICAL_STRUCTURE_CORRUPTION",
		suite.T3("Corruption d'une structure critique du noyau (pilote, mémoire, logiciel de triche ou d'émulation).", "Beschadiging van een kritieke kernelstructuur (stuurprogramma, geheugen, anti-cheat- of emulatiesoftware).", "Critical kernel structure corruption (driver, memory, anti-cheat or emulation software)."),
		suite.T3("Tester la mémoire\nDésinstaller les logiciels qui chargent des pilotes noyau", "Het geheugen testen\nSoftware verwijderen die kernelstuurprogramma's laadt", "Test memory\nRemove software that loads kernel drivers"), nil},
	{0x8E, "KERNEL_MODE_EXCEPTION_NOT_HANDLED",
		suite.T3("Exception non gérée en mode noyau.", "Onbehandelde uitzondering in kernelmodus.", "Unhandled kernel-mode exception."),
		suite.T3("Mettre à jour le pilote désigné\nTester la mémoire", "Het genoemde stuurprogramma bijwerken\nHet geheugen testen", "Update the named driver\nTest memory"), []int{1}},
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
