//go:build !windows

package ui

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/bernard-linux/bernard/internal/fsutil"
)

// FindDisks liste les disques externes montés, avec leur espace libre.
func FindDisks() []DiskInfo {
	b, err := os.ReadFile("/proc/mounts")
	if err != nil {
		return nil
	}
	var out []DiskInfo
	seen := map[string]bool{}
	for _, l := range strings.Split(string(b), "\n") {
		f := strings.Fields(l)
		if len(f) < 3 {
			continue
		}
		mp := strings.ReplaceAll(f[1], `\040`, " ")
		if !(strings.HasPrefix(mp, "/media/") || strings.HasPrefix(mp, "/run/media/") || strings.HasPrefix(mp, "/mnt/")) || seen[mp] {
			continue
		}
		// Un vrai disque (périphérique bloc), monté en écriture ; les essais
		// peuvent autoriser un disque en mémoire (BERNARD_TEST_DISKS).
		opts := ""
		if len(f) > 3 {
			opts = "," + f[3] + ","
		}
		if strings.Contains(opts, ",ro,") || (!strings.HasPrefix(f[0], "/dev/") && os.Getenv("BERNARD_TEST_DISKS") == "") {
			continue
		}
		free, err := fsutil.FreeBytes(mp)
		if err != nil || free == 0 {
			continue
		}
		seen[mp] = true
		out = append(out, DiskInfo{Path: mp, Label: filepath.Base(mp), Free: free})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Label < out[j].Label })
	return out
}
