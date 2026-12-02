//go:build windows

package ui

import (
	"os"
	"strings"

	"github.com/bernard-linux/bernard/internal/fsutil"
)

// FindDisks liste les disques où écrire le paquet : toutes les lettres de
// lecteur sauf celle de Windows (clés USB et disques externes, qui
// apparaissent parfois comme disques fixes).
func FindDisks() []DiskInfo {
	sys := strings.ToUpper(strings.TrimSuffix(os.Getenv("SystemDrive"), ":"))
	if sys == "" {
		sys = "C"
	}
	var out []DiskInfo
	for l := 'D'; l <= 'Z'; l++ {
		if string(l) == sys {
			continue
		}
		root := string(l) + `:\`
		free, err := fsutil.FreeBytes(root)
		if err != nil || free == 0 {
			continue
		}
		out = append(out, DiskInfo{Path: root, Label: string(l) + ":", Free: free})
	}
	return out
}
