package collect

import (
	"encoding/csv"
	"encoding/xml"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/maxb1906/socle/v2/suite"
	"golang.org/x/text/encoding/charmap"
)

const powercfg = "powercfg.exe"

// CollectPower lit batterie, SRUM, veille moderne et réveils via powercfg
// (aucune API publique équivalente). Les rapports HTML officiels sont
// joints dans artefacts/.
func CollectPower(env *Env) Power {
	p := Power{Batteries: []Battery{}, SRUM: []AppEnergy{}, Artefacts: []string{}}
	tmp := env.TempDir
	if tmp == "" {
		tmp = os.TempDir()
	}
	xmlPath := filepath.Join(tmp, "loupe-battery.xml")
	if _, err := env.Run.Run(env.Ctx, time.Minute, powercfg, "/batteryreport", "/xml", "/output", xmlPath); err == nil {
		if b, err := os.ReadFile(xmlPath); err == nil {
			p.Batteries, _ = ParseBatteryXML(b)
		}
		os.Remove(xmlPath)
	} else {
		env.Gap("unavailable", suite.T3("Rapport de batterie indisponible (powercfg).", "Batterijrapport niet beschikbaar (powercfg).", "Battery report unavailable (powercfg)."))
	}
	if len(p.Batteries) > 0 && env.ArtefactDir != "" {
		out := filepath.Join(env.ArtefactDir, "battery-report.html")
		if _, err := env.Run.Run(env.Ctx, time.Minute, powercfg, "/batteryreport", "/output", out); err == nil {
			p.Artefacts = append(p.Artefacts, "artefacts/battery-report.html")
		}
	}
	if o, err := env.Run.Run(env.Ctx, 30*time.Second, powercfg, "/a"); err == nil {
		p.VeilleModerne = strings.Contains(decodeOEM(o.Stdout), "S0")
	}
	if p.VeilleModerne && env.ArtefactDir != "" {
		out := filepath.Join(env.ArtefactDir, "sleepstudy.html")
		if _, err := env.Run.Run(env.Ctx, 2*time.Minute, powercfg, "/sleepstudy", "/output", out); err == nil {
			p.Artefacts = append(p.Artefacts, "artefacts/sleepstudy.html")
		}
	}
	if o, err := env.Run.Run(env.Ctx, 30*time.Second, powercfg, "/waketimers"); err == nil {
		p.MinuteursReveil = strings.Join(readLines(decodeOEM(o.Stdout)), "\n")
	}
	if o, err := env.Run.Run(env.Ctx, 30*time.Second, powercfg, "/lastwake"); err == nil {
		p.DernierReveil = strings.Join(readLines(decodeOEM(o.Stdout)), "\n")
	}
	if !env.Admin {
		env.Gap("not_admin", suite.T3("Énergie par application (SRUM) : droits administrateur requis.", "Energie per toepassing (SRUM): beheerdersrechten vereist.", "Energy per application (SRUM): administrator rights required."))
		return p
	}
	csvPath := filepath.Join(tmp, "loupe-srum.csv")
	if _, err := env.Run.Run(env.Ctx, 3*time.Minute, powercfg, "/srumutil", "/output", csvPath, "/csv"); err == nil {
		if f, err := os.Open(csvPath); err == nil {
			p.SRUM, err = ParseSRUM(f)
			p.SRUMDisponible = err == nil && len(p.SRUM) > 0
			f.Close()
		}
		os.Remove(csvPath)
	}
	return p
}

// decodeOEM convertit la sortie d'une commande console (page de codes OEM
// 850 quand elle n'est pas en UTF-8).
func decodeOEM(b []byte) string {
	if utf8.Valid(b) {
		return string(b)
	}
	s, err := charmap.CodePage850.NewDecoder().Bytes(b)
	if err != nil {
		return string(b)
	}
	return string(s)
}

// ParseBatteryXML lit le rapport XML de powercfg /batteryreport.
func ParseBatteryXML(b []byte) ([]Battery, error) {
	var doc struct {
		Batteries []struct {
			ID                 string `xml:"Id"`
			Manufacturer       string `xml:"Manufacturer"`
			DesignCapacity     int64  `xml:"DesignCapacity"`
			FullChargeCapacity int64  `xml:"FullChargeCapacity"`
			CycleCount         int64  `xml:"CycleCount"`
		} `xml:"Batteries>Battery"`
	}
	if err := xml.Unmarshal(b, &doc); err != nil {
		return nil, err
	}
	out := []Battery{}
	for _, x := range doc.Batteries {
		bt := Battery{Nom: strings.TrimSpace(x.Manufacturer + " " + x.ID), ConceptionMWh: x.DesignCapacity, PleineChargeMWh: x.FullChargeCapacity, Cycles: x.CycleCount}
		if x.DesignCapacity > 0 {
			bt.SantePct = round1(float64(x.FullChargeCapacity) / float64(x.DesignCapacity) * 100)
		}
		out = append(out, bt)
	}
	return out, nil
}

// ParseSRUM agrège l'export CSV de powercfg /srumutil par application :
// colonne d'application (en-tête contenant « App »), somme des colonnes
// « Energy » et des colonnes de temps CPU (« CPU » + « Time », en ms).
func ParseSRUM(r io.Reader) ([]AppEnergy, error) {
	cr := csv.NewReader(r)
	cr.FieldsPerRecord = -1
	cr.LazyQuotes = true
	header, err := cr.Read()
	if err != nil {
		return nil, err
	}
	appCol := -1
	var energy, cpu []int
	for i, h := range header {
		lh := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(h, "\ufeff")))
		switch {
		case appCol < 0 && (lh == "appid" || lh == "app id" || lh == "application" || strings.HasPrefix(lh, "app")):
			appCol = i
		case strings.Contains(lh, "energy"):
			energy = append(energy, i)
		case strings.Contains(lh, "cpu") && strings.Contains(lh, "time"):
			cpu = append(cpu, i)
		}
	}
	if appCol < 0 || len(energy) == 0 {
		return nil, io.ErrUnexpectedEOF
	}
	agg := map[string]*AppEnergy{}
	for {
		rec, err := cr.Read()
		if err == io.EOF {
			break
		}
		if err != nil || appCol >= len(rec) {
			continue
		}
		name := filepath.Base(strings.ReplaceAll(strings.TrimSpace(rec[appCol]), `\`, "/"))
		if name == "" || name == "." {
			continue
		}
		a := agg[strings.ToLower(name)]
		if a == nil {
			a = &AppEnergy{Nom: name}
			agg[strings.ToLower(name)] = a
		}
		for _, i := range energy {
			if i < len(rec) {
				v, _ := strconv.ParseFloat(strings.TrimSpace(rec[i]), 64)
				a.Energie += v
			}
		}
		for _, i := range cpu {
			if i < len(rec) {
				v, _ := strconv.ParseFloat(strings.TrimSpace(rec[i]), 64)
				a.CPUSec += v / 1000
			}
		}
	}
	out := make([]AppEnergy, 0, len(agg))
	for _, a := range agg {
		a.CPUSec = round1(a.CPUSec)
		out = append(out, *a)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Energie > out[j].Energie })
	if len(out) > 15 {
		out = out[:15]
	}
	return out, nil
}
