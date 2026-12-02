//go:build !windows

package apply

import (
	"io/fs"
	"syscall"
)

// fsOwner renvoie le propriétaire d'un fichier (-1 s'il est inconnu).
func fsOwner(fi fs.FileInfo) (int, int) {
	if st, ok := fi.Sys().(*syscall.Stat_t); ok {
		return int(st.Uid), int(st.Gid)
	}
	return -1, -1
}
