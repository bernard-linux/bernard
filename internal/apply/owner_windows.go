//go:build windows

package apply

import "io/fs"

// La cible est toujours un Linux ; ce paquet n'est compilé pour Windows que
// parce que l'interface en dépend.
func fsOwner(fi fs.FileInfo) (int, int) { return -1, -1 }
