package homemap

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestResolve(t *testing.T) {
	home := t.TempDir()
	fr := Env{Lang: "fr"}
	cases := map[string]string{
		"@PICTURES":          "Images",
		"@DOCUMENTS/Projets": "Documents/Projets",
		"@DOWNLOAD":          "Téléchargements",
		"Disque D":           "Disque D",
		"@FIREFOX/ab.def":    ".mozilla/firefox/ab.def",
		"@CHROME/Default":    ".config/google-chrome/Default",
	}
	for in, want := range cases {
		got, err := Resolve(home, in, fr)
		if err != nil || got != want {
			t.Errorf("%s : %q (%v), attendu %q", in, got, err, want)
		}
	}
	if _, err := Resolve(home, "@INCONNU", fr); err == nil {
		t.Error("emplacement inconnu accepté")
	}
	if _, err := Resolve(home, "../etc", fr); err == nil {
		t.Error("sortie du dossier personnel acceptée")
	}
	// Navigateur installé en Flatpak ou en Snap.
	fp := Env{Lang: "en", Flatpak: func(id string) bool { return id == "org.mozilla.firefox" }}
	if got, _ := Resolve(home, "@FIREFOX/x", fp); got != ".var/app/org.mozilla.firefox/.mozilla/firefox/x" {
		t.Errorf("Flatpak : %s", got)
	}
	sn := Env{Lang: "en", Snap: func(n string) bool { return n == "firefox" }}
	if got, _ := Resolve(home, "@FIREFOX/x", sn); got != "snap/firefox/common/.mozilla/firefox/x" {
		t.Errorf("Snap : %s", got)
	}
	// Dossiers déjà définis sur la cible : ils priment.
	os.MkdirAll(filepath.Join(home, ".config"), 0o755)
	os.WriteFile(filepath.Join(home, ".config/user-dirs.dirs"), []byte("XDG_PICTURES_DIR=\"$HOME/Photos\"\nXDG_MUSIC_DIR=\"/etc\"\n"), 0o644)
	if got, _ := Resolve(home, "@PICTURES", fr); got != "Photos" {
		t.Errorf("user-dirs.dirs ignoré : %s", got)
	}
	if got, _ := Resolve(home, "@MUSIC", fr); got != "Musique" {
		t.Errorf("chemin absolu de user-dirs.dirs suivi : %s", got)
	}
}

func TestSystemLang(t *testing.T) {
	root := t.TempDir()
	if SystemLang(root) != "en" {
		t.Error("défaut")
	}
	os.MkdirAll(filepath.Join(root, "etc/default"), 0o755)
	os.WriteFile(filepath.Join(root, "etc/default/locale"), []byte("LANG=\"fr_BE.UTF-8\"\n"), 0o644)
	if SystemLang(root) != "fr" {
		t.Error("fr_BE")
	}
}

func TestMozillaProfiles(t *testing.T) {
	ini := MozillaProfiles("", "ab.default-release")
	if !strings.Contains(ini, "[General]") || !strings.Contains(ini, "Path=ab.default-release") || !strings.Contains(ini, "Default=1") {
		t.Fatalf("nouveau fichier :\n%s", ini)
	}
	ini2 := MozillaProfiles(ini, "cd.autre")
	if strings.Count(ini2, "Default=1") != 1 || !strings.Contains(ini2, "[Profile1]") || !strings.Contains(ini2, "Name=autre") {
		t.Fatalf("second profil :\n%s", ini2)
	}
	if MozillaProfiles(ini2, "cd.autre") != ini2 {
		t.Error("profil ajouté deux fois")
	}
}

func TestUserDirsFile(t *testing.T) {
	s := UserDirsFile("fr")
	if !strings.Contains(s, `XDG_PICTURES_DIR="$HOME/Images"`) || !strings.Contains(s, `XDG_DOWNLOAD_DIR="$HOME/Téléchargements"`) {
		t.Error(s)
	}
}
