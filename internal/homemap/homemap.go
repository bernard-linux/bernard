// Package homemap place, sur la cible, les données venant d'un système qui
// n'organise pas le dossier personnel comme Linux (Windows) : dossiers
// usuels traduits selon la langue de la cible (« Pictures » → « Images »),
// profils des navigateurs rangés là où la version installée les cherche
// (paquet, Snap ou Flatpak).
package homemap

import (
	"bufio"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/bernard-linux/bernard/internal/i18n"
)

// Dossiers usuels (clés de xdg-user-dirs).
var xdgKeys = []string{"DESKTOP", "DOWNLOAD", "TEMPLATES", "PUBLICSHARE", "DOCUMENTS", "MUSIC", "PICTURES", "VIDEOS"}

// names donne le nom des dossiers usuels créés par xdg-user-dirs dans
// chaque langue.
var names = map[string]map[string]string{
	"en": {"DESKTOP": "Desktop", "DOWNLOAD": "Downloads", "TEMPLATES": "Templates", "PUBLICSHARE": "Public",
		"DOCUMENTS": "Documents", "MUSIC": "Music", "PICTURES": "Pictures", "VIDEOS": "Videos"},
	"fr": {"DESKTOP": "Bureau", "DOWNLOAD": "Téléchargements", "TEMPLATES": "Modèles", "PUBLICSHARE": "Public",
		"DOCUMENTS": "Documents", "MUSIC": "Musique", "PICTURES": "Images", "VIDEOS": "Vidéos"},
	"nl": {"DESKTOP": "Bureaublad", "DOWNLOAD": "Downloads", "TEMPLATES": "Sjablonen", "PUBLICSHARE": "Openbaar",
		"DOCUMENTS": "Documenten", "MUSIC": "Muziek", "PICTURES": "Afbeeldingen", "VIDEOS": "Video's"},
	"de": {"DESKTOP": "Schreibtisch", "DOWNLOAD": "Downloads", "TEMPLATES": "Vorlagen", "PUBLICSHARE": "Öffentlich",
		"DOCUMENTS": "Dokumente", "MUSIC": "Musik", "PICTURES": "Bilder", "VIDEOS": "Videos"},
	"es": {"DESKTOP": "Escritorio", "DOWNLOAD": "Descargas", "TEMPLATES": "Plantillas", "PUBLICSHARE": "Público",
		"DOCUMENTS": "Documentos", "MUSIC": "Música", "PICTURES": "Imágenes", "VIDEOS": "Vídeos"},
	"it": {"DESKTOP": "Scrivania", "DOWNLOAD": "Scaricati", "TEMPLATES": "Modelli", "PUBLICSHARE": "Pubblici",
		"DOCUMENTS": "Documenti", "MUSIC": "Musica", "PICTURES": "Immagini", "VIDEOS": "Video"},
}

// Browser décrit où une famille de navigateurs range ses profils.
type Browser struct {
	Flatpak string // identifiant Flathub
	Snap    string // nom du Snap, s'il existe
	Deb     string // dossier relatif au dossier personnel (paquet)
	InApp   string // dossier relatif au dossier de l'application Flatpak ou Snap
	Mozilla bool   // profils déclarés dans profiles.ini
}

// Browsers : emplacements connus, par jeton.
var Browsers = map[string]Browser{
	"FIREFOX":     {Flatpak: "org.mozilla.firefox", Snap: "firefox", Deb: ".mozilla/firefox", InApp: ".mozilla/firefox", Mozilla: true},
	"THUNDERBIRD": {Flatpak: "org.mozilla.Thunderbird", Snap: "thunderbird", Deb: ".thunderbird", InApp: ".thunderbird", Mozilla: true},
	"CHROME":      {Flatpak: "com.google.Chrome", Deb: ".config/google-chrome", InApp: "config/google-chrome"},
	"EDGE":        {Flatpak: "com.microsoft.Edge", Deb: ".config/microsoft-edge", InApp: "config/microsoft-edge"},
	"BRAVE":       {Flatpak: "com.brave.Browser", Deb: ".config/BraveSoftware/Brave-Browser", InApp: "config/BraveSoftware/Brave-Browser"},
	"CHROMIUM":    {Flatpak: "org.chromium.Chromium", Snap: "chromium", Deb: ".config/chromium", InApp: "config/chromium"},
}

// Env décrit la cible.
type Env struct {
	Lang string // « fr », « en »… (langue du système)
	// Flatpak et Snap indiquent si une application est installée sous
	// cette forme. Deb indique si le navigateur est installé en paquet ;
	// nul : inconnu.
	Flatpak func(id string) bool
	Snap    func(name string) bool
}

// SystemEnv lit la cible réelle.
func SystemEnv(root string) Env {
	return Env{
		Lang: SystemLang(root),
		Flatpak: func(id string) bool {
			_, err := os.Stat(filepath.Join(root, "var/lib/flatpak/app", id))
			return err == nil
		},
		Snap: func(name string) bool {
			_, err := os.Stat(filepath.Join(root, "snap", name, "current"))
			return err == nil
		},
	}
}

// SystemLang renvoie la langue du système (deux lettres), « en » par défaut.
func SystemLang(root string) string {
	for _, f := range []string{"etc/default/locale", "etc/locale.conf"} {
		file, err := os.Open(filepath.Join(root, f))
		if err != nil {
			continue
		}
		sc := bufio.NewScanner(file)
		for sc.Scan() {
			k, v, ok := strings.Cut(strings.TrimSpace(sc.Text()), "=")
			if ok && (k == "LANG" || k == "LANGUAGE") {
				v = strings.Trim(v, `"'`)
				if len(v) >= 2 && v != "C" && !strings.HasPrefix(v, "C.") && v != "POSIX" {
					file.Close()
					return strings.ToLower(v[:2])
				}
			}
		}
		file.Close()
	}
	return "en"
}

// FolderName renvoie le nom du dossier usuel key dans la langue lang.
func FolderName(key, lang string) string {
	if m, ok := names[lang]; ok {
		return m[key]
	}
	return names["en"][key]
}

// IsFolder indique si key est un dossier usuel.
func IsFolder(key string) bool { _, ok := names["en"][key]; return ok }

// UserDirs lit ~/.config/user-dirs.dirs : clé → chemin relatif au dossier
// personnel.
func UserDirs(home string) map[string]string {
	out := map[string]string{}
	b, err := os.ReadFile(filepath.Join(home, ".config/user-dirs.dirs"))
	if err != nil {
		return out
	}
	for _, l := range strings.Split(string(b), "\n") {
		k, v, ok := strings.Cut(strings.TrimSpace(l), "=")
		if !ok || !strings.HasPrefix(k, "XDG_") || !strings.HasSuffix(k, "_DIR") {
			continue
		}
		v = strings.Trim(v, `"`)
		rel, ok := strings.CutPrefix(v, "$HOME/")
		if !ok || rel == "" || !filepath.IsLocal(rel) {
			continue
		}
		out[strings.TrimSuffix(strings.TrimPrefix(k, "XDG_"), "_DIR")] = rel
	}
	return out
}

// Resolve traduit un sous-dossier de l'inventaire (« @PICTURES/2019 »,
// « @FIREFOX/x.default ») en chemin relatif au dossier personnel home.
func Resolve(home, sub string, env Env) (string, error) {
	first, rest, _ := strings.Cut(sub, "/")
	tok, ok := strings.CutPrefix(first, "@")
	if !ok {
		return clean(sub)
	}
	var base string
	switch {
	case IsFolder(tok):
		if rel, ok := UserDirs(home)[tok]; ok {
			base = rel
		} else {
			base = FolderName(tok, env.Lang)
		}
	case Browsers[tok].Deb != "":
		base = BrowserDir(tok, env)
	default:
		return "", i18n.Errorf("emplacement inconnu sur le nouvel ordinateur : %s", first)
	}
	if rest == "" {
		return clean(base)
	}
	return clean(path.Join(base, rest))
}

// BrowserDir renvoie le dossier des profils d'un navigateur, selon la façon
// dont il est installé sur la cible (Flatpak, Snap, sinon paquet).
func BrowserDir(tok string, env Env) string {
	b := Browsers[tok]
	switch {
	case b.Flatpak != "" && env.Flatpak != nil && env.Flatpak(b.Flatpak):
		return path.Join(".var/app", b.Flatpak, b.InApp)
	case b.Snap != "" && env.Snap != nil && env.Snap(b.Snap):
		return path.Join("snap", b.Snap, "common", b.InApp)
	}
	return b.Deb
}

func clean(rel string) (string, error) {
	rel = path.Clean(rel)
	if !filepath.IsLocal(rel) {
		return "", i18n.Errorf("chemin refusé : %s", rel)
	}
	return rel, nil
}

// UserDirsFile renvoie le contenu de ~/.config/user-dirs.dirs pour la
// langue lang, avec les dossiers usuels de cette langue.
func UserDirsFile(lang string) string {
	var b strings.Builder
	b.WriteString("# Écrit par Bernard (migration depuis Windows) ; modifiable avec xdg-user-dirs-update.\n")
	for _, k := range xdgKeys {
		fmt.Fprintf(&b, "XDG_%s_DIR=\"$HOME/%s\"\n", k, FolderName(k, lang))
	}
	return b.String()
}

// MozillaProfiles ajoute un profil à profiles.ini (Firefox, Thunderbird)
// s'il n'y figure pas encore. Le premier profil inscrit devient celui par
// défaut. Renvoie le nouveau contenu du fichier.
func MozillaProfiles(current, dir string) string {
	type section struct {
		name string
		keys [][2]string
	}
	var secs []*section
	var cur *section
	for _, l := range strings.Split(current, "\n") {
		l = strings.TrimSpace(l)
		switch {
		case l == "" || strings.HasPrefix(l, "#") || strings.HasPrefix(l, ";"):
		case strings.HasPrefix(l, "[") && strings.HasSuffix(l, "]"):
			cur = &section{name: l[1 : len(l)-1]}
			secs = append(secs, cur)
		case cur != nil:
			k, v, _ := strings.Cut(l, "=")
			cur.keys = append(cur.keys, [2]string{k, v})
		}
	}
	get := func(s *section, k string) string {
		for _, kv := range s.keys {
			if kv[0] == k {
				return kv[1]
			}
		}
		return ""
	}
	n, hasDefault, hasGeneral := 0, false, false
	for _, s := range secs {
		if s.name == "General" {
			hasGeneral = true
		}
		if strings.HasPrefix(s.name, "Profile") {
			if get(s, "Path") == dir {
				return current
			}
			n++
			hasDefault = hasDefault || get(s, "Default") == "1"
		}
	}
	if !hasGeneral {
		secs = append([]*section{{name: "General", keys: [][2]string{{"StartWithLastProfile", "1"}, {"Version", "2"}}}}, secs...)
	}
	name := dir
	if i := strings.Index(dir, "."); i >= 0 && i+1 < len(dir) {
		name = dir[i+1:]
	}
	p := &section{name: fmt.Sprintf("Profile%d", n), keys: [][2]string{{"Name", name}, {"IsRelative", "1"}, {"Path", dir}}}
	if !hasDefault {
		p.keys = append(p.keys, [2]string{"Default", "1"})
	}
	secs = append(secs, p)
	sort.SliceStable(secs, func(i, j int) bool { return secs[i].name == "General" && secs[j].name != "General" })
	var b strings.Builder
	for i, s := range secs {
		if i > 0 {
			b.WriteString("\n")
		}
		fmt.Fprintf(&b, "[%s]\n", s.name)
		for _, kv := range s.keys {
			fmt.Fprintf(&b, "%s=%s\n", kv[0], kv[1])
		}
	}
	return b.String()
}
