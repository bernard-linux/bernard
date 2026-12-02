//go:build windows

package transfer

import (
	"errors"

	"github.com/bernard-linux/bernard/internal/i18n"
)

// L'agent Windows ne fait que lire et envoyer : ces fonctions d'écriture
// côté cible n'y servent pas.
const oNoFollow = 0

var errNotSup = errors.New("not supported")

func setXattr(path, name string, val []byte) error { return errNotSup }

func mknodWhiteout(dst string) error {
	return i18n.Errorf("%s : fichier spécial impossible sous Windows", dst)
}
