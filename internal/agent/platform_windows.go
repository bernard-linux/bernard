//go:build windows

package agent

import (
	"context"
	"sync"

	"github.com/bernard-linux/bernard/internal/collect/windows"
	"github.com/bernard-linux/bernard/internal/inventory"
	"github.com/bernard-linux/bernard/internal/remote"
	"github.com/bernard-linux/bernard/internal/settings"
	"github.com/bernard-linux/bernard/internal/version"
)

var (
	extrasMu sync.Mutex
	extras   settings.Extras
)

// Collect fait l'inventaire de cet ordinateur sous Windows (lecture seule).
// root est ignoré.
func Collect(ctx context.Context, root string, noData bool) (*inventory.Inventory, error) {
	inv, ex, err := windows.Collect(ctx, version.Version, noData)
	if err != nil {
		return nil, err
	}
	extrasMu.Lock()
	extras = ex
	extrasMu.Unlock()
	return inv, nil
}

// Extras renvoie les réglages lus lors du dernier inventaire (Wi-Fi).
func Extras() settings.Extras {
	extrasMu.Lock()
	defer extrasMu.Unlock()
	return extras
}

// platformServer sert les réseaux Wi-Fi lus pendant l'inventaire. Windows
// ne livre pas les mots de passe des comptes : la cible les fait choisir.
func platformServer(ctx context.Context, srv *remote.Server, inv *inventory.Inventory, root string) {
	srv.Extras = func() (any, error) { return Extras(), nil }
}

// Admin indique que l'agent a les droits administrateur.
func Admin() bool { return windows.IsAdmin() }

// PackExtras renvoie les réseaux Wi-Fi lus pendant l'inventaire. Windows ne
// livre pas les mots de passe des comptes.
func PackExtras(ctx context.Context, inv *inventory.Inventory, root string) (any, map[string]string) {
	return Extras(), nil
}

// PackPrepare : aucun service à arrêter sous Windows.
func PackPrepare(ctx context.Context, root string) func(inventory.DataSet) (func(), error) {
	return nil
}
