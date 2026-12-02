//go:build !windows

package agent

import (
	"context"
	"os"
	"path/filepath"

	"github.com/bernard-linux/bernard/internal/collect/linux"
	"github.com/bernard-linux/bernard/internal/inventory"
	"github.com/bernard-linux/bernard/internal/remote"
	"github.com/bernard-linux/bernard/internal/services"
	"github.com/bernard-linux/bernard/internal/sysexec"
	"github.com/bernard-linux/bernard/internal/version"
)

// Collect fait l'inventaire (lecture seule). root vaut "/" pour cet
// ordinateur, ou le point de montage d'un système qui ne tourne pas.
func Collect(ctx context.Context, root string, noData bool) (*inventory.Inventory, error) {
	if root == "" {
		root = "/"
	}
	return linux.Collect(ctx, linux.Options{
		Root: root, SkipData: noData, AgentVersion: version.Version,
		Offline: filepath.Clean(root) != "/",
	})
}

// platformServer ajoute ce qui exige les droits administrateur : mots de
// passe, réglages système, mise en pause des services.
func platformServer(ctx context.Context, srv *remote.Server, inv *inventory.Inventory, root string) {
	if os.Geteuid() != 0 {
		return
	}
	var logins []string
	for _, u := range inv.Users {
		logins = append(logins, u.Login)
	}
	srv.Secrets = func() (map[string]string, error) { return linux.ReadPasswordHashes(root, logins) }
	srv.Extras = func() (any, error) {
		return linux.CollectExtras(ctx, root, inv.Source.Desktop, inv.Users, sysexec.Run), nil
	}
	if filepath.Clean(root) == "/" {
		svc := services.New()
		srv.Prepare = func(ds inventory.DataSet) (func(), error) { return svc.Pause(ctx, ds.Service) }
	}
}

// Admin indique que l'agent a les droits administrateur.
func Admin() bool { return os.Geteuid() == 0 }

// PackExtras lit, en administrateur, ce qui va dans le manifeste chiffré
// d'un paquet : réglages (dont le Wi-Fi) et mots de passe des comptes.
func PackExtras(ctx context.Context, inv *inventory.Inventory, root string) (any, map[string]string) {
	if !Admin() {
		return nil, nil
	}
	extras := linux.CollectExtras(ctx, root, inv.Source.Desktop, inv.Users, sysexec.Run)
	var logins []string
	for _, u := range inv.Users {
		logins = append(logins, u.Login)
	}
	secrets, _ := linux.ReadPasswordHashes(root, logins)
	return extras, secrets
}

// PackPrepare arrête les services (bases…) pendant l'écriture de leurs
// données dans le paquet, sur la machine courante en administrateur.
func PackPrepare(ctx context.Context, root string) func(inventory.DataSet) (func(), error) {
	f := services.PrepareFor(ctx, Admin() && filepath.Clean(root) == "/")
	if f == nil {
		return nil
	}
	return func(ds inventory.DataSet) (func(), error) { return f(ds.Service) }
}
