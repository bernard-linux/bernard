// Package windows fait l'inventaire d'un ordinateur sous Windows (la source)
// : comptes, dossiers personnels, profils des navigateurs, autres disques,
// applications installées et réseaux Wi-Fi. Lecture seule.
//
// Ce fichier regroupe ce qui ne dépend pas de Windows (analyse des sorties
// de « reg query », des profils Wi-Fi exportés…), testé sous Linux.
package windows

import (
	"crypto/sha1"
	"encoding/hex"
	"encoding/xml"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/bernard-linux/bernard/internal/i18n"
	"github.com/bernard-linux/bernard/internal/inventory"
)

// Folder est un dossier usuel de Windows et son équivalent sous Linux.
type Folder struct {
	Name string // nom du dossier dans le profil Windows
	Reg  string // nom de la valeur dans « User Shell Folders »
	Sub  string // emplacement sur la cible
}

// Folders : dossiers usuels copiés chacun dans son équivalent Linux.
var Folders = []Folder{
	{"Desktop", "Desktop", "@DESKTOP"},
	{"Documents", "Personal", "@DOCUMENTS"},
	{"Downloads", "{374DE290-123F-4565-9164-39C4925E467B}", "@DOWNLOAD"},
	{"Pictures", "My Pictures", "@PICTURES"},
	{"Music", "My Music", "@MUSIC"},
	{"Videos", "My Video", "@VIDEOS"},
}

// ProfileExcludes : ce qui, à la racine d'un profil Windows, ne se migre
// pas (réglages internes de Windows, anciens raccourcis de compatibilité,
// dossiers usuels copiés à part).
var ProfileExcludes = []string{
	"AppData", "Application Data", "Cookies", "Local Settings", "My Documents", "NetHood", "PrintHood",
	"Recent", "SendTo", "Start Menu", "Templates", "Links", "Searches", "3D Objects", "Contacts",
	"Menu Démarrer", "Modèles", "Mes documents", "Voisinage réseau", "Voisinage d'impression", "Récent", "SendTo",
	"IntelGraphicsProfiles", "MicrosoftEdgeBackups", "OneDrive", "OneDrive - *",
	"NTUSER.DAT*", "ntuser.*", "desktop.ini", "Thumbs.db", "$RECYCLE.BIN",
	"Desktop", "Documents", "Downloads", "Pictures", "Music", "Videos",
}

// CommonExcludes : fichiers techniques de Windows, partout.
// Les anciens raccourcis de compatibilité (« My Music » dans Documents…)
// sont des jonctions vers d'autres dossiers, copiés par ailleurs.
var CommonExcludes = []string{"desktop.ini", "Thumbs.db", "$RECYCLE.BIN", "System Volume Information", "~$*",
	"My Music", "My Pictures", "My Videos", "Ma musique", "Mes images", "Mes vidéos"}

// MozillaExcludes : dans un profil Firefox ou Thunderbird, ce qui est propre
// à Windows ou se refait seul. Sans compatibility.ini ni extensions.json,
// le navigateur réexamine ses extensions au premier lancement sous Linux.
var MozillaExcludes = []string{
	"parent.lock", "lock", ".parentlock", "compatibility.ini", "extensions.json", "addonStartup.json.lz4",
	"startupCache", "cache2", "shader-cache", "jumpListCache", "minidumps", "crashes",
	"datareporting", "saved-telemetry-pings", "storage/default/*/cache",
}

// DriveExcludes : à la racine d'un disque, ce qui appartient à Windows.
var DriveExcludes = []string{
	"$RECYCLE.BIN", "$Recycle.Bin", "System Volume Information", "pagefile.sys", "swapfile.sys", "hiberfil.sys",
	"DumpStack.log*", "Recovery", "$WinREAgent", "$SysReset", "$Windows.~BT", "$Windows.~WS", "Config.Msi",
	"Windows", "Program Files", "Program Files (x86)", "ProgramData", "Users", "Documents and Settings",
	"PerfLogs", "MSOCache", "ESD", "OneDriveTemp", "Intel", "AMD", "NVIDIA", "Drivers", "SteamLibrary",
	"bootmgr", "BOOTNXT", "Boot", "EFI",
}

// SystemProfiles : profils qui ne sont pas des personnes.
var SystemProfiles = map[string]bool{
	"default": true, "default user": true, "public": true, "all users": true,
	"wdagutilityaccount": true, "defaultuser0": true, "defaultapppool": true,
}

var translit = strings.NewReplacer(
	"à", "a", "á", "a", "â", "a", "ä", "a", "ã", "a", "å", "a", "æ", "ae",
	"ç", "c", "è", "e", "é", "e", "ê", "e", "ë", "e", "ì", "i", "í", "i", "î", "i", "ï", "i",
	"ñ", "n", "ò", "o", "ó", "o", "ô", "o", "ö", "o", "õ", "o", "ø", "o", "œ", "oe",
	"ù", "u", "ú", "u", "û", "u", "ü", "u", "ý", "y", "ÿ", "y", "ß", "ss",
)

// LinuxLogin transforme un nom de compte Windows en identifiant Linux
// valide (minuscules, sans accent ni espace) : « Arnaud François » →
// « arnaud-francois ».
func LinuxLogin(name string) string {
	s := translit.Replace(strings.ToLower(strings.TrimSpace(name)))
	var b strings.Builder
	dash := false
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '_':
			b.WriteRune(r)
			dash = false
		case !dash && b.Len() > 0:
			b.WriteByte('-')
			dash = true
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" || out[0] >= '0' && out[0] <= '9' {
		out = "u" + out
	}
	if len(out) > 32 {
		out = strings.TrimRight(out[:32], "-")
	}
	return out
}

// RegKey est une clé lue par « reg query … /s » et ses valeurs.
type RegKey struct {
	Path   string
	Values map[string]string
}

// ParseRegQuery analyse la sortie de « reg query <clé> /s ». Les noms de
// types (REG_SZ…) ne sont pas traduits par Windows, ce qui rend l'analyse
// indépendante de la langue.
func ParseRegQuery(out string) []RegKey {
	var keys []RegKey
	var cur *RegKey
	for _, line := range strings.Split(strings.ReplaceAll(out, "\r", ""), "\n") {
		if strings.HasPrefix(line, "HKEY_") {
			keys = append(keys, RegKey{Path: strings.TrimSpace(line), Values: map[string]string{}})
			cur = &keys[len(keys)-1]
			continue
		}
		if cur == nil || !strings.HasPrefix(line, "    ") {
			continue
		}
		t := strings.TrimSpace(line)
		for _, typ := range []string{"REG_SZ", "REG_EXPAND_SZ", "REG_DWORD", "REG_QWORD", "REG_MULTI_SZ", "REG_BINARY"} {
			i := strings.Index(t, "    "+typ)
			if i < 0 {
				continue
			}
			name := strings.TrimSpace(t[:i])
			val := strings.TrimSpace(t[i+4+len(typ):])
			cur.Values[name] = val
			break
		}
	}
	return keys
}

// UninstallApps extrait les applications des clés « Uninstall » : celles
// qui ont un nom affiché, sans les composants système ni les mises à jour.
func UninstallApps(keys []RegKey) []inventory.App {
	seen := map[string]bool{}
	var apps []inventory.App
	for _, k := range keys {
		v := k.Values
		name := strings.TrimSpace(v["DisplayName"])
		if name == "" || v["SystemComponent"] == "0x1" || v["ParentKeyName"] != "" ||
			v["ReleaseType"] == "Update" || v["ReleaseType"] == "Hotfix" || v["ReleaseType"] == "Security Update" {
			continue
		}
		if seen[strings.ToLower(name)] {
			continue
		}
		seen[strings.ToLower(name)] = true
		id := k.Path
		if i := strings.LastIndex(id, `\`); i >= 0 {
			id = id[i+1:]
		}
		apps = append(apps, inventory.App{
			SourceID: "windows:" + id, Name: name, Version: v["DisplayVersion"], Origin: inventory.OriginWindows,
		})
	}
	sort.Slice(apps, func(i, j int) bool { return strings.ToLower(apps[i].Name) < strings.ToLower(apps[j].Name) })
	return apps
}

// ShellFolders lit « User Shell Folders » : nom de valeur → chemin, avec
// %USERPROFILE% remplacé par le dossier du profil.
func ShellFolders(keys []RegKey, profile string) map[string]string {
	out := map[string]string{}
	for _, k := range keys {
		for name, val := range k.Values {
			val = replaceFold(val, "%USERPROFILE%", profile)
			out[name] = val
		}
	}
	return out
}

func replaceFold(s, old, new string) string {
	i := strings.Index(strings.ToUpper(s), strings.ToUpper(old))
	if i < 0 {
		return s
	}
	return s[:i] + new + s[i+len(old):]
}

// WlanProfile est un profil Wi-Fi exporté par « netsh wlan export profile ».
type WlanProfile struct {
	Name string `xml:"name"`
	SSID struct {
		Hex  string `xml:"hex"`
		Name string `xml:"name"`
	} `xml:"SSIDConfig>SSID"`
	Auth        string `xml:"MSM>security>authEncryption>authentication"`
	Protected   bool   `xml:"MSM>security>sharedKey>protected"`
	KeyMaterial string `xml:"MSM>security>sharedKey>keyMaterial"`
}

// ParseWlan lit un profil Wi-Fi exporté.
func ParseWlan(b []byte) (WlanProfile, error) {
	var p WlanProfile
	err := xml.Unmarshal(b, &p)
	return p, err
}

// Keyfile traduit un profil Wi-Fi de Windows en connexion NetworkManager.
// Renvoie une erreur pour les réseaux d'entreprise (certificats) et quand le
// mot de passe n'a pas pu être lu en clair (agent sans droits
// administrateur).
func (p WlanProfile) Keyfile() (string, error) {
	ssid := p.SSID.Name
	if p.SSID.Hex != "" {
		if b, err := hex.DecodeString(p.SSID.Hex); err == nil {
			ssid = string(b)
		}
	}
	if p.Name == "" || ssid == "" {
		return "", i18n.Errorf("profil Wi-Fi incomplet")
	}
	var keyMgmt string
	switch strings.ToUpper(p.Auth) {
	case "OPEN":
	case "WPA2PSK", "WPAPSK":
		keyMgmt = "wpa-psk"
	case "WPA3SAE":
		keyMgmt = "sae"
	default:
		return "", i18n.Errorf("Wi-Fi « %s » (%s) : réseau d'entreprise, à configurer à la main", p.Name, p.Auth)
	}
	if keyMgmt != "" && (p.Protected || p.KeyMaterial == "") {
		return "", i18n.Errorf("Wi-Fi « %s » : mot de passe non lu (lancez Bernard en administrateur)", p.Name)
	}
	sum := sha1.Sum([]byte("bernard-wifi:" + p.Name))
	u := hex.EncodeToString(sum[:16])
	uuid := u[:8] + "-" + u[8:12] + "-5" + u[13:16] + "-" + u[16:20] + "-" + u[20:32]
	var b strings.Builder
	fmt.Fprintf(&b, "[connection]\nid=%s\nuuid=%s\ntype=wifi\n\n[wifi]\nmode=infrastructure\nssid=%s\n\n", oneLine(p.Name), uuid, keyfileSSID(ssid))
	if keyMgmt != "" {
		fmt.Fprintf(&b, "[wifi-security]\nkey-mgmt=%s\npsk=%s\n\n", keyMgmt, oneLine(p.KeyMaterial))
	}
	b.WriteString("[ipv4]\nmethod=auto\n\n[ipv6]\naddr-gen-mode=default\nmethod=auto\n")
	return b.String(), nil
}

func oneLine(s string) string { return strings.NewReplacer("\n", "", "\r", "").Replace(s) }

// keyfileSSID écrit le nom du réseau tel quel s'il est simple, sinon sous
// forme d'octets (« 72;195;169;… »), comme le fait NetworkManager.
func keyfileSSID(ssid string) string {
	simple := true
	for _, r := range ssid {
		if r < 0x20 || r > 0x7e || r == ';' || r == '\\' {
			simple = false
		}
	}
	if simple && strings.TrimSpace(ssid) == ssid {
		return ssid
	}
	parts := make([]string, 0, len(ssid))
	for _, c := range []byte(ssid) {
		parts = append(parts, strconv.Itoa(int(c)))
	}
	return strings.Join(parts, ";") + ";"
}

// MozillaProfile est un profil déclaré dans profiles.ini (Firefox,
// Thunderbird).
type MozillaProfile struct {
	Dir     string // nom du dossier dans « Profiles »
	Default bool
}

// ParseProfilesINI lit les profils relatifs déclarés, celui par défaut en
// premier (il le restera sur la cible).
func ParseProfilesINI(content string) []MozillaProfile {
	var out []MozillaProfile
	var cur *MozillaProfile
	installDefault := map[string]bool{}
	section := ""
	flush := func() {
		if cur != nil && cur.Dir != "" {
			out = append(out, *cur)
		}
		cur = nil
	}
	for _, l := range strings.Split(strings.ReplaceAll(content, "\r", ""), "\n") {
		l = strings.TrimSpace(l)
		if strings.HasPrefix(l, "[") && strings.HasSuffix(l, "]") {
			flush()
			section = l[1 : len(l)-1]
			if strings.HasPrefix(section, "Profile") {
				cur = &MozillaProfile{}
			}
			continue
		}
		k, v, _ := strings.Cut(l, "=")
		switch {
		case strings.HasPrefix(section, "Install") && k == "Default":
			installDefault[strings.TrimPrefix(v, "Profiles/")] = true
		case cur == nil:
		case k == "Path":
			if dir, ok := strings.CutPrefix(strings.ReplaceAll(v, `\`, "/"), "Profiles/"); ok && !strings.Contains(dir, "/") {
				cur.Dir = dir
			}
		case k == "Default" && v == "1":
			cur.Default = true
		}
	}
	flush()
	// Le profil d'une installation (Firefox récent) prime sur l'ancien
	// marqueur « Default=1 ».
	rank := func(p MozillaProfile) int {
		switch {
		case installDefault[p.Dir]:
			return 2
		case p.Default:
			return 1
		}
		return 0
	}
	sort.SliceStable(out, func(i, j int) bool { return rank(out[i]) > rank(out[j]) })
	for i := range out {
		out[i].Default = i == 0 && rank(out[i]) > 0
	}
	return out
}
