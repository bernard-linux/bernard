//go:build !windows

package fsutil

import "syscall"

// FreeBytes renvoie l'espace disponible pour un utilisateur sous path.
func FreeBytes(path string) (int64, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return 0, err
	}
	return int64(st.Bavail) * int64(st.Bsize), nil
}

// Sync écrit sur les disques ce qui est encore en mémoire.
func Sync() { syscall.Sync() }
