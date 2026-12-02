package atelier

import (
	"context"
	"os"
	"path/filepath"

	"github.com/bernard-linux/bernard/internal/i18n"
	"github.com/bernard-linux/bernard/internal/settings"
	"github.com/bernard-linux/bernard/internal/sysexec"
	"github.com/bernard-linux/bernard/internal/system"
)

// Options : ce que l'atelier doit faire. Tout est facultatif.
type Options struct {
	Update bool `json:"update"` // mises à jour (apt, Flatpak)
	Clean  bool `json:"clean"`  // caches, journaux, rapports d'erreur
	// Owner : compte du futur propriétaire, administrateur. Son mot de
	// passe provisoire devra être changé à la première connexion.
	Owner *Owner `json:"owner,omitempty"`
	// Remove : comptes de préparation supprimés au prochain démarrage.
	Remove []string `json:"remove,omitempty"`
	// ForgetWifi : réseaux Wi-Fi de l'atelier oubliés.
	ForgetWifi bool `json:"forgetWifi"`
}

// Owner est le compte créé pour le futur propriétaire.
type Owner struct {
	Login    string `json:"login"`
	FullName string `json:"fullName,omitempty"`
	Password string `json:"password"`
}

// Result liste ce qui a été fait et ce qui a échoué.
type Result struct {
	Done   []string          `json:"done,omitempty"`
	Failed map[string]string `json:"failed,omitempty"`
}

// Preparer exécute les actions (remplaçable dans les tests).
type Preparer struct {
	Sys     *system.System
	Exec    sysexec.Executor
	Bernard string // chemin de bernard, pour la suppression au démarrage
	Root    string // « / » ; dossier factice dans les tests
	Log     func(string)
}

func (p *Preparer) log(s string) {
	if p.Log != nil {
		p.Log(s)
	}
}

// Check vérifie les options avant d'agir : au moins un administrateur doit
// rester, sinon plus personne ne pourrait gérer l'ordinateur.
func Check(o Options, accounts []system.Account) error {
	removed := map[string]bool{}
	for _, l := range o.Remove {
		removed[l] = true
		found := false
		for _, a := range accounts {
			found = found || a.Login == l
		}
		if !found {
			return i18n.Errorf("%s n'est pas un compte utilisateur de cet ordinateur", l)
		}
	}
	if o.Owner != nil {
		if o.Owner.Login == "" || len(o.Owner.Password) < 4 {
			return i18n.Errorf("compte du futur propriétaire : identifiant et mot de passe provisoire (4 caractères au moins) requis")
		}
		if removed[o.Owner.Login] {
			return i18n.Errorf("le compte %s ne peut pas être créé et supprimé à la fois", o.Owner.Login)
		}
		return nil
	}
	for _, a := range accounts {
		if a.Admin && !removed[a.Login] {
			return nil
		}
	}
	if len(o.Remove) == 0 {
		return nil
	}
	return i18n.Errorf("au moins un compte administrateur doit rester : créez celui du futur propriétaire ou gardez-en un")
}

// Prepare applique les options. Chaque étape est indépendante : un échec
// n'arrête pas les suivantes.
func (p *Preparer) Prepare(ctx context.Context, o Options) *Result {
	res := &Result{Failed: map[string]string{}}
	note := func(label string, err error) {
		if err != nil {
			res.Failed[label] = err.Error()
			p.log(i18n.Tf("%s : échec (%v)", label, err))
			return
		}
		res.Done = append(res.Done, label)
		p.log(label)
	}
	run := func(name string, args ...string) error {
		_, err := p.Exec(ctx, sysexec.Cmd{Name: name, Args: args, Env: []string{"DEBIAN_FRONTEND=noninteractive"}, Combined: true})
		return err
	}
	if o.Update {
		p.log(i18n.T("Mises à jour en cours…"))
		err := run("apt-get", "update")
		if err == nil {
			err = run("apt-get", "-y", "-o", "Dpkg::Options::=--force-confdef", "-o", "Dpkg::Options::=--force-confold", "full-upgrade")
		}
		note(i18n.T("Mises à jour du système"), err)
		if _, ferr := p.Exec(ctx, sysexec.Cmd{Name: "flatpak", Args: []string{"--version"}}); ferr == nil {
			note(i18n.T("Mises à jour des applications Flatpak"), run("flatpak", "update", "--system", "--noninteractive", "--assumeyes"))
		}
	}
	if o.Owner != nil {
		spec := system.UserSpec{Login: o.Owner.Login, FullName: o.Owner.FullName, Groups: []string{"sudo", "adm", "lpadmin"}, Password: o.Owner.Password}
		label := i18n.Tf("Compte du futur propriétaire « %s »", o.Owner.Login)
		_, err := p.Sys.CreateUser(ctx, spec)
		if err == nil {
			// Mot de passe à changer à la première connexion.
			err = run("passwd", "--expire", "--", o.Owner.Login)
		}
		note(label, err)
	}
	for _, login := range o.Remove {
		note(i18n.Tf("Compte « %s » supprimé au prochain démarrage", login), p.Sys.ScheduleRemoval(ctx, login, p.Bernard))
	}
	if o.ForgetWifi {
		files, _ := filepath.Glob(filepath.Join(p.Root, "etc/NetworkManager/system-connections/*"))
		for _, f := range files {
			b, err := os.ReadFile(f)
			if err != nil || settings.ConnType(connType(string(b))) != "wifi" {
				continue
			}
			_, id, uuid, err := settings.SanitizeWifi(string(b), nil)
			if err != nil {
				continue
			}
			note(i18n.Tf("Wi-Fi « %s » oublié", id), run("nmcli", "connection", "delete", "uuid", uuid))
		}
	}
	if o.Clean {
		err := run("apt-get", "-y", "autoremove", "--purge")
		if err == nil {
			err = run("apt-get", "clean")
		}
		if err == nil {
			err = run("journalctl", "--rotate")
		}
		if err == nil {
			err = run("journalctl", "--vacuum-time=1s")
		}
		crash, _ := filepath.Glob(filepath.Join(p.Root, "var/crash/*"))
		for _, c := range crash {
			os.RemoveAll(c)
		}
		note(i18n.T("Nettoyage (paquets inutiles, caches, journaux, rapports d'erreur)"), err)
	}
	return res
}
