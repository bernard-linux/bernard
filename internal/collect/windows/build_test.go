package windows

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bernard-linux/bernard/internal/inventory"
)

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// fakeWindows reproduit l'arborescence d'un PC sous Windows.
func fakeWindows(t *testing.T) (root string, opt Options) {
	root = t.TempDir()
	c := filepath.Join(root, "C")
	users := filepath.Join(c, "Users")
	arnaud := filepath.Join(users, "Arnaud François")
	write(t, filepath.Join(arnaud, "NTUSER.DAT"), "registre")
	write(t, filepath.Join(arnaud, "Documents", "lettre.odt"), "lettre")
	write(t, filepath.Join(arnaud, "Documents", "desktop.ini"), "x")
	write(t, filepath.Join(arnaud, "Pictures", "chat.jpg"), "miaou")
	write(t, filepath.Join(arnaud, "OneDrive", "Documents", "cloud.txt"), "nuage")
	write(t, filepath.Join(arnaud, "OneDrive", "Partage", "a.txt"), "a")
	write(t, filepath.Join(arnaud, "Projets", "site", "index.php"), "<?php")
	write(t, filepath.Join(arnaud, ".ssh", "id_ed25519"), "clé")
	write(t, filepath.Join(arnaud, "AppData", "Local", "Temp", "x.tmp"), "tmp")
	ff := filepath.Join(arnaud, "AppData", "Roaming", "Mozilla", "Firefox")
	write(t, filepath.Join(ff, "profiles.ini"), "[Profile0]\r\nName=default-release\r\nIsRelative=1\r\nPath=Profiles/ab.default-release\r\nDefault=1\r\n")
	write(t, filepath.Join(ff, "Profiles", "ab.default-release", "places.sqlite"), "favoris")
	write(t, filepath.Join(ff, "Profiles", "ab.default-release", "logins.json"), "{}")
	write(t, filepath.Join(ff, "Profiles", "ab.default-release", "compatibility.ini"), "WINNT")
	write(t, filepath.Join(ff, "Profiles", "ab.default-release", "parent.lock"), "")
	chrome := filepath.Join(arnaud, "AppData", "Local", "Google", "Chrome", "User Data", "Default")
	write(t, filepath.Join(chrome, "Bookmarks"), "{}")
	write(t, filepath.Join(chrome, "Login Data"), "chiffré")
	// Photos redirigées sur D:.
	d := filepath.Join(root, "D")
	write(t, filepath.Join(d, "Photos", "2019", "plage.jpg"), "plage")
	write(t, filepath.Join(d, "Archives", "vieux.zip"), "zip")
	write(t, filepath.Join(d, "pagefile.sys"), "swap")
	write(t, filepath.Join(d, "$RECYCLE.BIN", "x"), "corbeille")
	// Dossier à la racine de C:.
	write(t, filepath.Join(c, "xampp", "htdocs", "index.html"), "site")
	write(t, filepath.Join(c, "Windows", "System32", "ntoskrnl.exe"), "noyau")
	// Profils système et dossier public.
	write(t, filepath.Join(users, "Default", "NTUSER.DAT"), "x")
	write(t, filepath.Join(users, "Public", "Documents", "commun.pdf"), "pdf")

	si := &SysInfo{Profile: arnaud, Admin: true}
	si.OS.Caption = "Microsoft Windows 10 Famille"
	si.Profiles = append(si.Profiles, struct {
		LocalPath string
		SID       string
	}{arnaud, "S-1-5-21-1"})
	si.Users = append(si.Users, struct {
		Name     string
		FullName string
	}{"Arnaud François", "Arnaud FRANCOIS"})
	si.Admins = append(si.Admins, struct{ Name string }{`PC-SALON\Arnaud François`})
	si.Shell = map[string]string{"My Pictures": filepath.Join(d, "Photos")}
	wlan, _ := ParseWlan([]byte(wlanXML))
	opt = Options{
		AgentVersion: "test", Hostname: "PC-SALON", Info: si,
		UsersRoot: users, SystemDrive: c, Drives: []string{d}, Wifi: []WlanProfile{wlan},
	}
	return root, opt
}

func TestBuild(t *testing.T) {
	_, opt := fakeWindows(t)
	inv, ex := Build(opt)
	if err := inv.Validate(); err != nil {
		t.Fatal(err)
	}
	if len(inv.Users) != 1 || inv.Users[0].Login != "arnaud-francois" || inv.Users[0].FullName != "Arnaud FRANCOIS" {
		t.Fatalf("comptes : %+v", inv.Users)
	}
	if len(inv.Users[0].Groups) == 0 || inv.Users[0].Groups[0] != "sudo" {
		t.Errorf("administrateur de Windows non repris : %v", inv.Users[0].Groups)
	}
	if inv.Source.OS != "windows" || inv.Source.Version != "Windows 10 Famille" {
		t.Errorf("source : %+v", inv.Source)
	}
	subs := map[string]inventory.DataSet{}
	docs := 0
	for _, d := range inv.DataSets {
		if d.Sub == "@DOCUMENTS" {
			docs++
		}
		subs[d.Sub+"|"+filepath.Base(d.Path)] = d
	}
	if docs != 2 {
		t.Errorf("%d jeux de données vers Documents, attendu 2 (profil et OneDrive)", docs)
	}
	want := []string{
		"@DOCUMENTS|Documents", // Documents du profil
		"@DOCUMENTS|Documents", // et ceux de OneDrive
		"@PICTURES|Photos",     // dossier redirigé sur D:
		"@FIREFOX/ab.default-release|ab.default-release",
		"@CHROME/Default|Default",
		"OneDrive|OneDrive",
		"|Arnaud François", // reste du profil
		"@PUBLICSHARE/Documents|Documents",
		"Disque C/xampp|xampp",
		"Disque D|D",
	}
	for _, w := range want {
		if _, ok := subs[w]; !ok {
			t.Errorf("jeu de données absent : %s", w)
		}
	}
	// Le profil Windows vide (Pictures) n'est pas ajouté ; Windows et le
	// profil Default ne sont jamais copiés.
	for k := range subs {
		if strings.Contains(k, "Windows") || strings.Contains(k, "Default|Default") && !strings.HasPrefix(k, "@CHROME") {
			t.Errorf("inattendu : %s", k)
		}
	}
	files := func(sub, base string) (int64, []string) {
		d := subs[sub+"|"+base]
		return d.Files, d.Excluded
	}
	if n, _ := files("@DOCUMENTS", "Documents"); n != 1 {
		t.Errorf("Documents : %d fichiers (desktop.ini exclu)", n)
	}
	if n, _ := files("@FIREFOX/ab.default-release", "ab.default-release"); n != 2 {
		t.Errorf("profil Firefox : %d fichiers (verrou et compatibility.ini exclus)", n)
	}
	if n, _ := files("@CHROME/Default", "Default"); n != 1 {
		t.Errorf("Chrome : %d fichiers (favoris seulement)", n)
	}
	// Reste du profil : Projets et .ssh, sans AppData ni OneDrive.
	if n, _ := files("", "Arnaud François"); n != 2 {
		t.Errorf("reste du profil : %d fichiers", n)
	}
	// Disque D : sans le dossier Photos déjà copié, ni fichiers de Windows.
	if n, ex := files("Disque D", "D"); n != 1 || !contains(ex, "Photos") {
		t.Errorf("disque D : %d fichiers, exclusions %v", n, ex)
	}
	// OneDrive : sans son dossier Documents déjà copié.
	if n, _ := files("OneDrive", "OneDrive"); n != 1 {
		t.Errorf("OneDrive : %d fichiers", n)
	}
	if len(inv.Network.Wifi) != 1 || len(ex.Wifi) != 1 {
		t.Errorf("Wi-Fi : %v / %d", inv.Network.Wifi, len(ex.Wifi))
	}
	var chromeWarn bool
	for _, w := range inv.Warnings {
		chromeWarn = chromeWarn || strings.Contains(w, "Google Chrome")
	}
	if !chromeWarn {
		t.Error("pas d'avertissement pour les mots de passe de Chrome")
	}
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func TestBuildNotAdmin(t *testing.T) {
	_, opt := fakeWindows(t)
	opt.Info.Admin = false
	opt.Wifi[0].Protected = true
	inv, ex := Build(opt)
	if len(ex.Wifi) != 0 || len(ex.Warnings) != 1 {
		t.Errorf("Wi-Fi sans mot de passe : %+v", ex)
	}
	if len(inv.Warnings) == 0 || !strings.Contains(inv.Warnings[0], "administrateur") {
		t.Errorf("avertissements : %v", inv.Warnings)
	}
}
