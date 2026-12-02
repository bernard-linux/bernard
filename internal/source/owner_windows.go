//go:build windows

package source

import (
	"os"
	"syscall"
)

// Sous Windows, les fichiers d'un dossier personnel n'ont ni propriétaire
// Unix ni attributs étendus à reprendre : la cible les attribue au compte de
// destination. Les liens durs y sont rares ; ils sont copiés comme fichiers.
func fillOwner(e *Entry, info os.FileInfo, isDir bool) {}

func isWhiteout(info os.FileInfo) bool { return false }

func readXattrs(path string) map[string]string { return nil }

// Attributs des fichiers « à la demande » (OneDrive, autres nuages).
const (
	attrOffline            = 0x00001000
	attrRecallOnOpen       = 0x00040000
	attrRecallOnDataAccess = 0x00400000
)

// cloudOnly indique un fichier dont le contenu est resté dans le nuage.
func cloudOnly(info os.FileInfo) bool {
	d, ok := info.Sys().(*syscall.Win32FileAttributeData)
	return ok && d.FileAttributes&(attrOffline|attrRecallOnOpen|attrRecallOnDataAccess) != 0
}
