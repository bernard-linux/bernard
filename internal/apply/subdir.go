package apply

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/bernard-linux/bernard/internal/engine"
	"github.com/bernard-linux/bernard/internal/homemap"
	"github.com/bernard-linux/bernard/internal/i18n"
	"github.com/bernard-linux/bernard/internal/inventory"
	"github.com/bernard-linux/bernard/internal/journal"
	"github.com/bernard-linux/bernard/internal/transfer"
)

// TargetEnv décrit la cible pour placer les données d'une source Windows
// (remplacé dans les tests).
var TargetEnv = func() homemap.Env { return homemap.SystemEnv("/") }

// subDest prépare, dans le dossier personnel, le dossier où placer un jeu de
// données venant d'une source Windows (« @PICTURES » → ~/Images). Chaque
// dossier créé appartient au compte et figure au journal (annulation).
func subDest(r *engine.Receiver, home string, ds inventory.DataSet, env homemap.Env, own *transfer.Owner) (string, error) {
	rel, err := homemap.Resolve(home, ds.Sub, env)
	if err != nil {
		return "", err
	}
	cur := home
	for _, part := range strings.Split(rel, "/") {
		cur = filepath.Join(cur, part)
		perm := os.FileMode(0o755)
		if strings.HasPrefix(part, ".") {
			perm = 0o700
		}
		created, err := transfer.EnsureDir(cur, perm)
		if err != nil {
			return "", err
		}
		if !created {
			continue
		}
		if err := own.Apply(cur); err != nil {
			return "", err
		}
		if err := r.Journal.Append(journal.Record{T: journal.RecDir, Dst: cur}); err != nil {
			return "", err
		}
	}
	if err := transfer.SafeParents(home, filepath.Join(cur, "x")); err != nil {
		return "", err
	}
	return cur, nil
}

// afterSub termine la mise en place d'un profil de Firefox ou de
// Thunderbird : il doit figurer dans profiles.ini pour être utilisé.
func afterSub(dst string, ds inventory.DataSet, own *transfer.Owner) error {
	tok, _, _ := strings.Cut(strings.TrimPrefix(ds.Sub, "@"), "/")
	if !strings.HasPrefix(ds.Sub, "@") || !homemap.Browsers[tok].Mozilla {
		return nil
	}
	ini := filepath.Join(filepath.Dir(dst), "profiles.ini")
	if err := transfer.SafeParents(filepath.Dir(dst), ini); err != nil {
		return err
	}
	cur, err := os.ReadFile(ini)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	next := homemap.MozillaProfiles(string(cur), filepath.Base(dst))
	if next == string(cur) {
		return nil
	}
	if fi, err := os.Lstat(ini); err == nil && !fi.Mode().IsRegular() {
		return i18n.Errorf("%s existe déjà et n'est pas un fichier", ini)
	}
	if err := os.WriteFile(ini, []byte(next), 0o644); err != nil {
		return err
	}
	return own.Apply(ini)
}

// windowsUserDirs fixe les dossiers usuels d'un compte créé pour une source
// Windows, dans la langue de la cible, s'ils ne le sont pas encore : les
// documents arrivent ainsi dans les dossiers que le bureau affiche.
func windowsUserDirs(home string, env homemap.Env, own *transfer.Owner) error {
	cfg := filepath.Join(home, ".config")
	if created, err := transfer.EnsureDir(cfg, 0o700); err != nil {
		return err
	} else if created {
		if err := own.Apply(cfg); err != nil {
			return err
		}
	}
	for name, content := range map[string]string{
		"user-dirs.dirs":   homemap.UserDirsFile(env.Lang),
		"user-dirs.locale": env.Lang + "\n",
	} {
		p := filepath.Join(cfg, name)
		if _, err := os.Lstat(p); err == nil {
			continue
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			return err
		}
		if err := own.Apply(p); err != nil {
			return err
		}
	}
	return nil
}
