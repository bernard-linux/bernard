package ui

import (
	"context"
	"errors"
	"os"
	"os/user"
	"path/filepath"
	"strconv"

	"github.com/bernard-linux/bernard/internal/atelier"
	"github.com/bernard-linux/bernard/internal/homemap"
	"github.com/bernard-linux/bernard/internal/i18n"
	"github.com/bernard-linux/bernard/internal/sysexec"
	"github.com/bernard-linux/bernard/internal/system"
)

// StepAtelier : mode atelier (expert), préparation de cet ordinateur pour
// un nouveau propriétaire.
const StepAtelier = "atelier"

// AtelierState est l'état du mode atelier.
type AtelierState struct {
	Report *atelier.Report `json:"report,omitempty"`
	Result *atelier.Result `json:"result,omitempty"`
	// Fiche : emplacement de la fiche de prise en main enregistrée.
	Fiche string `json:"fiche,omitempty"`
}

// ShowAtelier ouvre le mode atelier et fait le bilan de l'ordinateur.
func (c *Controller) ShowAtelier() error {
	if SourceOnly {
		return errors.New(i18n.T("le mode atelier n'existe que sous Linux"))
	}
	c.update(func(s *State) {
		s.Step, s.Role, s.Error, s.Busy, s.Atelier = StepAtelier, "atelier", "", true, &AtelierState{}
	})
	go func() {
		r := atelier.Diagnose(context.Background(), "/", sysexec.Exec)
		c.update(func(s *State) {
			if s.Atelier != nil {
				s.Atelier.Report, s.Busy = &r, false
			}
		})
	}()
	return nil
}

// AtelierPrepare applique les options choisies, puis enregistre la fiche.
func (c *Controller) AtelierPrepare(o atelier.Options, f atelier.FicheOptions) error {
	snap := c.Snapshot()
	if snap.Step != StepAtelier || snap.Atelier == nil || snap.Atelier.Report == nil {
		return errors.New(i18n.T("le bilan de l'ordinateur n'est pas encore prêt"))
	}
	if err := atelier.Check(o, snap.Atelier.Report.Accounts); err != nil {
		return err
	}
	ctx, err := c.begin()
	if err != nil {
		return err
	}
	c.update(func(s *State) { s.Busy, s.Error, s.Log = true, "", nil })
	go func() {
		defer c.end()
		self, _ := os.Executable()
		p := &atelier.Preparer{Sys: system.New(), Exec: sysexec.Run, Bernard: self, Root: "/", Log: c.log}
		res := p.Prepare(ctx, o)
		r := atelier.Diagnose(ctx, "/", sysexec.Exec)
		if o.Owner != nil && f.Owner == "" {
			f.Owner = o.Owner.Login
		}
		path, ferr := saveFiche(atelier.Fiche(r, f))
		if ferr != nil {
			res.Failed[i18n.T("Fiche de prise en main")] = ferr.Error()
		}
		c.update(func(s *State) {
			if s.Atelier != nil {
				s.Atelier.Report, s.Atelier.Result, s.Atelier.Fiche = &r, res, path
			}
			s.Busy = false
		})
	}()
	return nil
}

// AtelierFiche renvoie la fiche de prise en main (aperçu), sans rien
// modifier.
func (c *Controller) AtelierFiche(f atelier.FicheOptions) ([]byte, error) {
	snap := c.Snapshot()
	if snap.Atelier == nil || snap.Atelier.Report == nil {
		return nil, errors.New(i18n.T("le bilan de l'ordinateur n'est pas encore prêt"))
	}
	f.Preview = true
	return atelier.Fiche(*snap.Atelier.Report, f), nil
}

// saveFiche range la fiche dans le dossier Documents de la personne qui a
// ouvert Bernard (et non dans celui de l'administrateur).
func saveFiche(html []byte) (string, error) {
	uid := os.Getenv("PKEXEC_UID")
	if uid == "" {
		uid = os.Getenv("SUDO_UID")
	}
	if uid == "" {
		return "", errors.New(i18n.T("compte de la session inconnu"))
	}
	u, err := user.LookupId(uid)
	if err != nil {
		return "", err
	}
	docs := homemap.UserDirs(u.HomeDir)["DOCUMENTS"]
	if docs == "" {
		docs = homemap.FolderName("DOCUMENTS", homemap.SystemLang("/"))
	}
	dir := filepath.Join(u.HomeDir, docs)
	if fi, err := os.Lstat(dir); err != nil || !fi.IsDir() {
		dir = u.HomeDir
	}
	path := filepath.Join(dir, atelier.FicheName())
	if fi, err := os.Lstat(path); err == nil && !fi.Mode().IsRegular() {
		return "", i18n.Errorf("%s existe déjà et n'est pas un fichier", path)
	}
	if err := os.WriteFile(path, html, 0o644); err != nil {
		return "", err
	}
	n, _ := strconv.Atoi(uid)
	g, _ := strconv.Atoi(u.Gid)
	os.Lchown(path, n, g)
	return path, nil
}
