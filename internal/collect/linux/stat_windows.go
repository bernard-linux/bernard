//go:build windows

package linux

// Ce paquet lit un système Linux ; il n'est compilé pour Windows que parce
// que la cible et l'interface en dépendent. Ces fonctions n'y servent pas.

import (
	"io/fs"
	"time"
)

func atime(fi fs.FileInfo) (time.Time, bool) { return time.Time{}, false }

func fileID(fi fs.FileInfo) (dev, ino, nlink uint64, ok bool) { return 0, 0, 0, false }

func usedBytes(fi fs.FileInfo) int64 { return fi.Size() }

func statfs(p string) (size, used int64) { return 0, 0 }
