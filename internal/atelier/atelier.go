// Package atelier prépare un ordinateur remis à neuf pour un nouveau
// propriétaire (revente, don) : bilan honnête du matériel (batterie,
// disques, mémoire), mises à jour, comptes de préparation retirés, réseaux
// Wi-Fi de l'atelier oubliés, et fiche de prise en main pour l'acheteur.
//
// C'est un mode « expert » : il modifie cet ordinateur et certaines
// actions (comptes, Wi-Fi) ne s'annulent pas.
package atelier

import (
	"bufio"
	"context"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/bernard-linux/bernard/internal/hardware"
	"github.com/bernard-linux/bernard/internal/i18n"
	"github.com/bernard-linux/bernard/internal/settings"
	"github.com/bernard-linux/bernard/internal/sysexec"
	"github.com/bernard-linux/bernard/internal/system"
)

// Report est le bilan de l'ordinateur.
type Report struct {
	Vendor    string           `json:"vendor,omitempty"`
	Model     string           `json:"model,omitempty"`
	OS        string           `json:"os,omitempty"`
	CPU       string           `json:"cpu,omitempty"`
	Cores     int              `json:"cores,omitempty"`
	RAM       int64            `json:"ram,omitempty"` // octets
	GPUs      []string         `json:"gpus,omitempty"`
	Disks     []Disk           `json:"disks,omitempty"`
	Batteries []Battery        `json:"batteries,omitempty"`
	Accounts  []system.Account `json:"accounts,omitempty"`
	Wifi      []string         `json:"wifi,omitempty"` // réseaux mémorisés
	Apps      []string         `json:"apps,omitempty"` // applications du menu
	Warnings  []string         `json:"warnings,omitempty"`
}

// Disk est un disque interne.
type Disk struct {
	Name   string `json:"name"` // sda, nvme0n1
	Model  string `json:"model,omitempty"`
	Size   int64  `json:"size"`
	SSD    bool   `json:"ssd"`
	Health string `json:"health"` // ok, bad, unknown
}

// Battery est une batterie et son usure.
type Battery struct {
	Name    string `json:"name"`
	Percent int    `json:"percent"` // capacité restante par rapport au neuf
	Cycles  int    `json:"cycles,omitempty"`
}

// Seuils d'usure de la batterie.
const (
	BatteryGood = 70 // au-dessus : bonne
	BatteryWorn = 40 // en dessous : à remplacer
)

// State qualifie une batterie : good, worn, replace.
func (b Battery) State() string {
	switch {
	case b.Percent >= BatteryGood:
		return "good"
	case b.Percent >= BatteryWorn:
		return "worn"
	}
	return "replace"
}

func readTrim(root, p string) string {
	b, err := os.ReadFile(filepath.Join(root, p))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func readInt(root, p string) int64 {
	n, _ := strconv.ParseInt(readTrim(root, p), 10, 64)
	return n
}

// Diagnose lit le matériel et l'état de cet ordinateur (lecture seule).
func Diagnose(ctx context.Context, root string, run sysexec.Runner) Report {
	if root == "" {
		root = "/"
	}
	var r Report
	r.Vendor = readTrim(root, "sys/class/dmi/id/sys_vendor")
	r.Model = readTrim(root, "sys/class/dmi/id/product_name")
	if v := readTrim(root, "sys/class/dmi/id/product_version"); v != "" && !strings.EqualFold(v, "none") && !strings.Contains(r.Model, v) && len(v) < 30 {
		r.Model += " " + v
	}
	r.OS = osName(root)
	r.CPU, r.Cores = cpu(root)
	r.RAM = memTotal(root)
	r.GPUs = hardware.GPUs(root)
	r.Disks = disks(ctx, root, run)
	r.Batteries = batteries(root)
	if accs, err := system.HumanAccounts(); err == nil {
		r.Accounts = accs
	}
	r.Wifi = wifi(root)
	r.Apps = apps(root)
	return r
}

func osName(root string) string {
	f, err := os.Open(filepath.Join(root, "etc/os-release"))
	if err != nil {
		return ""
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if v, ok := strings.CutPrefix(sc.Text(), "PRETTY_NAME="); ok {
			return strings.Trim(v, `"`)
		}
	}
	return ""
}

var spaces = regexp.MustCompile(`\s+`)

func cpu(root string) (string, int) {
	f, err := os.Open(filepath.Join(root, "proc/cpuinfo"))
	if err != nil {
		return "", 0
	}
	defer f.Close()
	name, n := "", 0
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		k, v, ok := strings.Cut(sc.Text(), ":")
		if !ok {
			continue
		}
		switch strings.TrimSpace(k) {
		case "processor":
			n++
		case "model name":
			if name == "" {
				name = spaces.ReplaceAllString(strings.TrimSpace(v), " ")
			}
		}
	}
	return name, n
}

func memTotal(root string) int64 {
	f, err := os.Open(filepath.Join(root, "proc/meminfo"))
	if err != nil {
		return 0
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if v, ok := strings.CutPrefix(sc.Text(), "MemTotal:"); ok {
			kb, _ := strconv.ParseInt(strings.TrimSuffix(strings.TrimSpace(v), " kB"), 10, 64)
			return kb * 1024
		}
	}
	return 0
}

// disks liste les disques internes (ni clés USB, ni disques virtuels) et
// leur santé si smartctl est installé.
func disks(ctx context.Context, root string, run sysexec.Runner) []Disk {
	entries, _ := os.ReadDir(filepath.Join(root, "sys/block"))
	var out []Disk
	for _, e := range entries {
		n := e.Name()
		if strings.HasPrefix(n, "loop") || strings.HasPrefix(n, "ram") || strings.HasPrefix(n, "zram") ||
			strings.HasPrefix(n, "sr") || strings.HasPrefix(n, "dm-") || strings.HasPrefix(n, "md") {
			continue
		}
		base := filepath.Join("sys/block", n)
		if readTrim(root, base+"/removable") == "1" {
			continue
		}
		// Clé ou disque USB : le chemin du périphérique passe par « usb ».
		if dev, err := filepath.EvalSymlinks(filepath.Join(root, base)); err == nil && strings.Contains(dev, "/usb") {
			continue
		}
		size := readInt(root, base+"/size") * 512
		if size < 1e9 {
			continue // trop petit pour être un vrai disque (lecteur de cartes vide…)
		}
		d := Disk{Name: n, Model: readTrim(root, base+"/device/model"), Size: size,
			SSD: readTrim(root, base+"/queue/rotational") == "0", Health: "unknown"}
		if run != nil {
			if out, err := run(ctx, "smartctl", "-H", "/dev/"+n); err == nil || out != "" {
				switch {
				case strings.Contains(out, "PASSED") || strings.Contains(out, ": OK"):
					d.Health = "ok"
				case strings.Contains(out, "FAILED"):
					d.Health = "bad"
				}
			}
		}
		out = append(out, d)
	}
	return out
}

func batteries(root string) []Battery {
	dirs, _ := filepath.Glob(filepath.Join(root, "sys/class/power_supply/*"))
	var out []Battery
	for _, d := range dirs {
		rel, _ := filepath.Rel(root, d)
		if readTrim(root, rel+"/type") != "Battery" || readTrim(root, rel+"/scope") == "Device" {
			continue
		}
		full, design := readInt(root, rel+"/energy_full"), readInt(root, rel+"/energy_full_design")
		if design == 0 {
			full, design = readInt(root, rel+"/charge_full"), readInt(root, rel+"/charge_full_design")
		}
		if design <= 0 {
			continue
		}
		pct := int(full * 100 / design)
		if pct > 100 {
			pct = 100
		}
		out = append(out, Battery{Name: filepath.Base(d), Percent: pct, Cycles: int(readInt(root, rel+"/cycle_count"))})
	}
	return out
}

// wifi liste les réseaux Wi-Fi mémorisés par le système.
func wifi(root string) []string {
	files, _ := filepath.Glob(filepath.Join(root, "etc/NetworkManager/system-connections/*"))
	var out []string
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		if _, id, _, err := settings.SanitizeWifi(string(b), nil); err == nil && settings.ConnType(connType(string(b))) == "wifi" {
			out = append(out, id)
		}
	}
	sort.Strings(out)
	return out
}

func connType(content string) string {
	for _, l := range strings.Split(content, "\n") {
		if v, ok := strings.CutPrefix(strings.TrimSpace(l), "type="); ok {
			return v
		}
	}
	return ""
}

// apps liste les applications visibles dans le menu (paquets et Flatpak).
func apps(root string) []string {
	var files []string
	for _, dir := range []string{"usr/share/applications", "var/lib/flatpak/exports/share/applications"} {
		m, _ := filepath.Glob(filepath.Join(root, dir, "*.desktop"))
		files = append(files, m...)
	}
	lang := i18n.Lang()
	seen := map[string]bool{}
	var out []string
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		name, local, show := "", "", true
		inEntry := false
		for _, l := range strings.Split(string(b), "\n") {
			l = strings.TrimSpace(l)
			if strings.HasPrefix(l, "[") {
				inEntry = l == "[Desktop Entry]"
				continue
			}
			if !inEntry {
				continue
			}
			k, v, _ := strings.Cut(l, "=")
			switch k {
			case "Name":
				name = v
			case "Name[" + lang + "]":
				local = v
			case "NoDisplay", "Hidden":
				show = show && v != "true"
			case "Type":
				show = show && v == "Application"
			case "Categories":
				// Panneaux de réglages et outils système : pas des logiciels
				// à présenter à l'acheteur.
				show = show && !strings.Contains(v, "Settings") && !strings.Contains(v, "System;")
			}
		}
		if local != "" {
			name = local
		}
		if show && name != "" && !seen[name] {
			seen[name] = true
			out = append(out, name)
		}
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i]) < strings.ToLower(out[j]) })
	return out
}
