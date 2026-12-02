//go:build !windows

package source

import (
	"encoding/base64"
	"os"
	"os/user"
	"strconv"
	"strings"
	"sync"
	"syscall"
)

// fillOwner note le propriétaire, l'identité et le nombre de noms d'un
// élément (systèmes de type Unix).
func fillOwner(e *Entry, info os.FileInfo, isDir bool) {
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return
	}
	e.User, e.Group = ownerNames(st.Uid, st.Gid)
	e.dev, e.ino = uint64(st.Dev), uint64(st.Ino)
	if st.Nlink > 1 && !isDir {
		e.Nlink = uint64(st.Nlink)
	}
}

func isWhiteout(info os.FileInfo) bool {
	st, ok := info.Sys().(*syscall.Stat_t)
	return ok && st.Rdev == 0
}

// readXattrs lit les attributs étendus d'un fichier (sans les étiquettes
// SELinux, propres à chaque machine).
func readXattrs(path string) map[string]string {
	size, err := syscall.Listxattr(path, nil)
	if err != nil || size <= 0 {
		return nil
	}
	buf := make([]byte, size)
	size, err = syscall.Listxattr(path, buf)
	if err != nil {
		return nil
	}
	var out map[string]string
	for _, name := range strings.Split(string(buf[:size]), "\x00") {
		if name == "" || name == "security.selinux" {
			continue
		}
		n, err := syscall.Getxattr(path, name, nil)
		if err != nil || n < 0 {
			continue
		}
		val := make([]byte, n)
		if n > 0 {
			if n, err = syscall.Getxattr(path, name, val); err != nil {
				continue
			}
		}
		if out == nil {
			out = map[string]string{}
		}
		out[name] = base64.StdEncoding.EncodeToString(val[:n])
	}
	return out
}

var (
	namesMu sync.Mutex
	users   = map[uint32]string{}
	groups  = map[uint32]string{}
)

// ownerNames traduit UID et GID en noms (mis en cache).
func ownerNames(uid, gid uint32) (string, string) {
	namesMu.Lock()
	defer namesMu.Unlock()
	u, ok := users[uid]
	if !ok {
		if x, err := user.LookupId(strconv.Itoa(int(uid))); err == nil {
			u = x.Username
		}
		users[uid] = u
	}
	g, ok := groups[gid]
	if !ok {
		if x, err := user.LookupGroupId(strconv.Itoa(int(gid))); err == nil {
			g = x.Name
		}
		groups[gid] = g
	}
	return u, g
}

func cloudOnly(info os.FileInfo) bool { return false }
