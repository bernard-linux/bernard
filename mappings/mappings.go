// Package mappings associe les applications d'un autre système (Windows)
// à leur équivalent sous Linux. La table vit dans windows.json : elle
// s'enrichit sans toucher au code.
package mappings

import (
	_ "embed"
	"encoding/json"
	"regexp"
	"sync"
)

//go:embed windows.json
var windowsJSON []byte

// Entry est une correspondance.
type Entry struct {
	Match string `json:"match"` // expression régulière sur le nom affiché (sans casse)
	// Flatpak ou Apt : ce qu'il faut installer sur la cible.
	Flatpak string `json:"flatpak,omitempty"`
	Apt     string `json:"apt,omitempty"`
	// Substitute : nom de l'application qui remplace celle de Windows
	// (équivalent, pas la même application).
	Substitute string `json:"substitute,omitempty"`
	// Builtin : équivalent déjà présent dans Linux, rien à installer.
	Builtin string `json:"builtin,omitempty"`
	// Windows : composant propre à Windows (antivirus, bibliothèques),
	// inutile sous Linux. Hardware : pilote ou outil d'un fabricant.
	Windows  bool `json:"windows,omitempty"`
	Hardware bool `json:"hardware,omitempty"`
	// Choices : plusieurs équivalents, au choix de l'utilisateur ; le
	// premier est proposé par défaut (Flatpak et Substitute l'ignorent).
	Choices []Choice `json:"choices,omitempty"`

	re *regexp.Regexp
}

// Choice est un équivalent possible.
type Choice struct {
	Flatpak string `json:"flatpak"`
	Name    string `json:"name"`
	// Apt : paquet qui, installé sur la cible, fournit déjà cette
	// application (LibreOffice livré avec Zorin OS ou Linux Mint).
	Apt string `json:"apt,omitempty"`
}

var (
	once    sync.Once
	entries []Entry
	loadErr error
)

func load() {
	if loadErr = json.Unmarshal(windowsJSON, &entries); loadErr != nil {
		return
	}
	for i := range entries {
		if entries[i].re, loadErr = regexp.Compile("(?i)" + entries[i].Match); loadErr != nil {
			return
		}
	}
}

// Windows renvoie la correspondance d'une application Windows d'après son
// nom affiché, ou nil.
func Windows(name string) *Entry {
	once.Do(load)
	if loadErr != nil {
		return nil
	}
	for i := range entries {
		if entries[i].re.MatchString(name) {
			return &entries[i]
		}
	}
	return nil
}

// Err signale une table illisible (vérifié par les tests).
func Err() error { once.Do(load); return loadErr }
