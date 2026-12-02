package windows

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/bernard-linux/bernard/internal/i18n"
	"github.com/bernard-linux/bernard/internal/inventory"
	"github.com/bernard-linux/bernard/internal/settings"
	"github.com/bernard-linux/bernard/internal/source"
)

// SysInfo regroupe ce que PowerShell renvoie en une fois (voir Script).
type SysInfo struct {
	Apps []struct {
		PSChildName     string
		DisplayName     string
		DisplayVersion  string
		SystemComponent any
		ParentKeyName   string
		ReleaseType     string
	} `json:"apps"`
	OS struct {
		Caption string
		Version string
	} `json:"os"`
	Profiles []struct {
		LocalPath string
		SID       string
	} `json:"profiles"`
	Users []struct {
		Name     string
		FullName string
	} `json:"users"`
	// Admins : membres du groupe Administrateurs (« PC\Arnaud »).
	Admins []struct {
		Name string
	} `json:"admins"`
	Disks []struct {
		DeviceID           string
		VolumeName         string
		FileSystem         string
		Size               uint64
		FreeSpace          uint64
		VolumeSerialNumber string
	} `json:"disks"`
	Shell   map[string]string `json:"shell"`
	User    string            `json:"user"`
	Profile string            `json:"profile"`
	Admin   bool              `json:"admin"`
}

// Script est le script PowerShell qui lit, en une fois et en lecture seule,
// les applications installées, la version de Windows, les profils, les
// comptes, les disques et les dossiers usuels du compte courant. La sortie
// est en UTF-8 (les noms accentués restent lisibles).
const Script = `$ErrorActionPreference='SilentlyContinue'
[Console]::OutputEncoding=[Text.Encoding]::UTF8
$u='SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\*'
$apps=@(Get-ItemProperty "HKLM:\$u","HKLM:\SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall\*","HKCU:\$u" | Select-Object PSChildName,DisplayName,DisplayVersion,SystemComponent,ParentKeyName,ReleaseType)
$os=Get-CimInstance Win32_OperatingSystem | Select-Object Caption,Version
$prof=@(Get-CimInstance Win32_UserProfile | Where-Object { -not $_.Special } | Select-Object LocalPath,SID)
$lu=@(Get-LocalUser | Select-Object Name,FullName)
$adm=@(Get-LocalGroupMember -SID 'S-1-5-32-544' | Select-Object Name)
$disks=@(Get-CimInstance Win32_LogicalDisk -Filter 'DriveType=3' | Select-Object DeviceID,VolumeName,FileSystem,Size,FreeSpace,VolumeSerialNumber)
$sf=@{}
$k=Get-ItemProperty 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Explorer\Shell Folders'
foreach($n in 'Desktop','Personal','My Pictures','My Music','My Video','{374DE290-123F-4565-9164-39C4925E467B}'){ if($k.$n){ $sf[$n]=[string]$k.$n } }
$admin=([Security.Principal.WindowsPrincipal][Security.Principal.WindowsIdentity]::GetCurrent()).IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)
[pscustomobject]@{apps=$apps;os=$os;profiles=$prof;users=$lu;admins=$adm;disks=$disks;shell=$sf;user=$env:USERNAME;profile=$env:USERPROFILE;admin=$admin} | ConvertTo-Json -Depth 4 -Compress
`

// ParseSysInfo lit la sortie du script.
func ParseSysInfo(b []byte) (*SysInfo, error) {
	b = []byte(strings.TrimPrefix(strings.TrimSpace(string(b)), "\ufeff"))
	var si SysInfo
	if err := json.Unmarshal(b, &si); err != nil {
		return nil, i18n.Errorf("informations de Windows illisibles : %w", err)
	}
	return &si, nil
}

// apps convertit les applications lues par PowerShell.
func (si *SysInfo) apps() []inventory.App {
	var keys []RegKey
	for _, a := range si.Apps {
		sc := ""
		switch v := a.SystemComponent.(type) {
		case float64:
			sc = "0x" + strconv.FormatInt(int64(v), 16)
		case string:
			sc = v
		}
		keys = append(keys, RegKey{Path: `Uninstall\` + a.PSChildName, Values: map[string]string{
			"DisplayName": a.DisplayName, "DisplayVersion": a.DisplayVersion, "SystemComponent": sc,
			"ParentKeyName": a.ParentKeyName, "ReleaseType": a.ReleaseType,
		}})
	}
	return UninstallApps(keys)
}

// Options : ce que la partie propre à Windows a lu, et où.
type Options struct {
	AgentVersion string
	Hostname     string
	SkipData     bool
	Info         *SysInfo
	// UsersRoot : dossier des profils (C:\Users). SystemDrive : racine du
	// disque de Windows (C:\). Drives : racines des autres disques internes.
	UsersRoot   string
	SystemDrive string
	Drives      []string
	// Wifi : profils exportés (netsh) ; WifiErr : pourquoi ils manquent.
	Wifi    []WlanProfile
	WifiErr error
}

// Build construit l'inventaire et les réglages servis en administrateur.
func Build(opt Options) (*inventory.Inventory, settings.Extras) {
	si := opt.Info
	if si == nil {
		si = &SysInfo{}
	}
	inv := &inventory.Inventory{
		Schema:    inventory.Schema,
		CreatedAt: time.Now().UTC().Truncate(time.Second),
		Agent:     opt.AgentVersion,
		Source: inventory.Source{
			OS: "windows", Distro: "windows", Version: strings.TrimSpace(strings.TrimPrefix(si.OS.Caption, "Microsoft ")),
			Desktop: "windows", Hostname: opt.Hostname, Snapshot: "none",
		},
	}
	ex := settings.Extras{Desktop: "windows", Dconf: map[string]string{}, Crontabs: map[string]string{}}
	warn := func(s string) { inv.Warnings = append(inv.Warnings, s) }
	if opt.Info == nil {
		warn(i18n.T("informations de Windows non lues : applications et comptes incomplets"))
	}
	if !si.Admin {
		warn(i18n.T("Bernard ne tourne pas en administrateur : les autres comptes et les mots de passe Wi-Fi ne sont pas lus"))
	}
	inv.Apps = si.apps()
	for i := range inv.Apps {
		inv.Apps[i].ID = "a" + strconv.Itoa(i+1)
	}

	b := &builder{inv: inv, warn: warn, skipData: opt.SkipData, claimed: map[string]bool{}}
	current := b.users(opt.UsersRoot, si)
	if current != "" && !opt.SkipData {
		b.public(opt.UsersRoot, current)
		b.rootFolders(opt.SystemDrive, current)
		for _, d := range opt.Drives {
			b.drive(d, current)
		}
	}
	for _, d := range si.Disks {
		role := "data"
		if strings.EqualFold(strings.TrimRight(opt.SystemDrive, `\/`), d.DeviceID) {
			role = "system"
		}
		inv.Disks = append(inv.Disks, inventory.Disk{
			Device: d.DeviceID, Mount: d.DeviceID + `\`, FSType: strings.ToLower(d.FileSystem), Label: d.VolumeName,
			UUID: d.VolumeSerialNumber, Size: int64(d.Size), Used: int64(d.Size - min(d.FreeSpace, d.Size)), Role: role,
		})
	}

	// Wi-Fi.
	if opt.WifiErr != nil {
		warn(i18n.Tf("réseaux Wi-Fi non inventoriés : %v", opt.WifiErr))
	}
	for _, p := range opt.Wifi {
		inv.Network.Wifi = append(inv.Network.Wifi, p.Name)
		kf, err := p.Keyfile()
		if err != nil {
			ex.Warnings = append(ex.Warnings, err.Error())
			continue
		}
		ex.Wifi = append(ex.Wifi, settings.NMConnection{File: p.Name + ".nmconnection", Content: kf})
	}
	return inv, ex
}

type builder struct {
	inv      *inventory.Inventory
	warn     func(string)
	skipData bool
	// claimed : dossiers déjà copiés par un autre jeu de données (dossier
	// usuel redirigé vers D:\Photos, par exemple), à exclure ailleurs.
	claimed map[string]bool
}

func key(p string) string { return strings.ToLower(filepath.Clean(p)) }

// add mesure et ajoute un jeu de données (rien s'il est vide).
func (b *builder) add(user, kind, path, sub string, excludes, include []string) {
	if b.claimed[key(path)] && kind != "home" {
		return
	}
	excludes = append(append([]string{}, excludes...), b.claimedUnder(path)...)
	files, bytes := Measure(path, excludes, include)
	if files == 0 {
		return
	}
	b.claimed[key(path)] = true
	b.inv.DataSets = append(b.inv.DataSets, inventory.DataSet{
		ID: "d" + strconv.Itoa(len(b.inv.DataSets)+1), User: user, Kind: kind, Path: path, Sub: sub,
		Files: files, SizeBytes: bytes, Excluded: excludes, Include: include,
	})
}

// claimedUnder renvoie, en chemins relatifs, les dossiers déjà pris en
// charge qui se trouvent sous root.
func (b *builder) claimedUnder(root string) []string {
	var out []string
	prefix := key(root) + string(filepath.Separator)
	for _, d := range b.inv.DataSets {
		if k := key(d.Path); strings.HasPrefix(k, prefix) {
			out = append(out, filepath.ToSlash(d.Path[len(prefix):]))
		}
	}
	sort.Strings(out)
	return out
}

// users ajoute les comptes et leurs données. Renvoie l'identifiant du
// compte qui lance Bernard (propriétaire des autres disques), ou le premier.
func (b *builder) users(usersRoot string, si *SysInfo) string {
	var profiles []string
	for _, p := range si.Profiles {
		if usersRoot == "" || strings.HasPrefix(key(p.LocalPath), key(usersRoot)+string(filepath.Separator)) {
			profiles = append(profiles, p.LocalPath)
		}
	}
	if len(profiles) == 0 && usersRoot != "" {
		entries, _ := os.ReadDir(usersRoot)
		for _, e := range entries {
			if e.IsDir() {
				if _, err := os.Stat(filepath.Join(usersRoot, e.Name(), "NTUSER.DAT")); err == nil {
					profiles = append(profiles, filepath.Join(usersRoot, e.Name()))
				}
			}
		}
	}
	sort.Strings(profiles)
	logins := map[string]bool{}
	current, first := "", ""
	for _, prof := range profiles {
		base := filepath.Base(prof)
		if SystemProfiles[strings.ToLower(base)] {
			continue
		}
		if _, err := os.ReadDir(prof); err != nil {
			b.warn(i18n.Tf("profil %s illisible : relancez Bernard en administrateur pour le migrer", base))
			continue
		}
		login := LinuxLogin(base)
		for n := 2; logins[login]; n++ {
			login = fmt.Sprintf("%s-%d", LinuxLogin(base), n)
		}
		logins[login] = true
		u := inventory.User{ID: "u" + strconv.Itoa(len(b.inv.Users)+1), Login: login, Home: prof}
		for _, lu := range si.Users {
			if strings.EqualFold(lu.Name, base) {
				u.FullName = lu.FullName
			}
		}
		// Administrateur de Windows : administrateur du nouvel ordinateur.
		for _, a := range si.Admins {
			if _, name, _ := strings.Cut(a.Name, `\`); strings.EqualFold(name, base) || strings.EqualFold(a.Name, base) {
				u.Groups = []string{"sudo", "adm", "lpadmin"}
			}
		}
		b.inv.Users = append(b.inv.Users, u)
		if first == "" {
			first = u.ID
		}
		isCurrent := si.Profile != "" && key(si.Profile) == key(prof)
		if isCurrent {
			current = u.ID
		}
		if b.skipData {
			continue
		}
		var shell map[string]string
		if isCurrent {
			shell = si.Shell
		}
		b.profile(u, prof, shell)
	}
	if current == "" {
		current = first
	}
	return current
}

// profile ajoute les données d'un profil : dossiers usuels (redirigés
// compris), OneDrive, navigateurs, puis le reste du profil.
func (b *builder) profile(u inventory.User, prof string, shell map[string]string) {
	for _, f := range Folders {
		paths := []string{filepath.Join(prof, f.Name)}
		if p := shell[f.Reg]; p != "" && key(p) != key(paths[0]) {
			paths = append([]string{p}, paths...)
		}
		for _, od := range oneDrives(prof) {
			paths = append(paths, filepath.Join(od, f.Name))
		}
		for _, p := range paths {
			b.add(u.ID, "folder", p, f.Sub, CommonExcludes, nil)
		}
	}
	b.browsers(u, prof)
	for _, od := range oneDrives(prof) {
		b.add(u.ID, "onedrive", od, filepath.Base(od), CommonExcludes, nil)
	}
	b.add(u.ID, "home", prof, "", ProfileExcludes, nil)
}

// oneDrives renvoie les dossiers OneDrive d'un profil (personnel et
// professionnels « OneDrive - Société »).
func oneDrives(prof string) []string {
	entries, _ := os.ReadDir(prof)
	var out []string
	for _, e := range entries {
		if e.IsDir() && (e.Name() == "OneDrive" || strings.HasPrefix(e.Name(), "OneDrive - ")) {
			out = append(out, filepath.Join(prof, e.Name()))
		}
	}
	return out
}

// chromium : navigateurs dont seuls les favoris peuvent quitter Windows.
var chromium = []struct{ name, dir, tok string }{
	{"Google Chrome", `Google\Chrome\User Data`, "CHROME"},
	{"Microsoft Edge", `Microsoft\Edge\User Data`, "EDGE"},
	{"Brave", `BraveSoftware\Brave-Browser\User Data`, "BRAVE"},
	{"Chromium", `Chromium\User Data`, "CHROMIUM"},
}

func (b *builder) browsers(u inventory.User, prof string) {
	roaming := filepath.Join(prof, "AppData", "Roaming")
	for _, m := range []struct{ dir, tok string }{{`Mozilla\Firefox`, "FIREFOX"}, {"Thunderbird", "THUNDERBIRD"}} {
		base := filepath.Join(roaming, filepath.FromSlash(strings.ReplaceAll(m.dir, `\`, "/")))
		ini, err := os.ReadFile(filepath.Join(base, "profiles.ini"))
		if err != nil {
			continue
		}
		for _, p := range ParseProfilesINI(string(ini)) {
			b.add(u.ID, "browser", filepath.Join(base, "Profiles", p.Dir), "@"+m.tok+"/"+p.Dir, MozillaExcludes, nil)
		}
	}
	local := filepath.Join(prof, "AppData", "Local")
	for _, c := range chromium {
		data := filepath.Join(local, filepath.FromSlash(strings.ReplaceAll(c.dir, `\`, "/")))
		def := filepath.Join(data, "Default")
		if _, err := os.Stat(filepath.Join(def, "Bookmarks")); err != nil {
			continue
		}
		b.add(u.ID, "browser", def, "@"+c.tok+"/Default", nil, []string{"Bookmarks"})
		b.warn(i18n.Tf("%s (%s) : favoris repris. Les mots de passe enregistrés ne peuvent pas quitter Windows : exportez-les depuis %s (Mots de passe → Exporter), ou activez la synchronisation de votre compte.", c.name, u.Login, c.name))
	}
}

// public ajoute les dossiers publics de Windows (C:\Users\Public) au
// compte courant.
func (b *builder) public(usersRoot, user string) {
	if usersRoot == "" {
		return
	}
	pub := filepath.Join(usersRoot, "Public")
	for _, f := range Folders {
		if f.Name == "Downloads" {
			continue
		}
		b.add(user, "public", filepath.Join(pub, f.Name), "@PUBLICSHARE/"+f.Name, CommonExcludes, nil)
	}
}

// driveLetter renvoie la lettre d'un disque (« D » pour D:\). Pour un
// dossier qui n'est pas une racine (essais), la première lettre de son nom.
func driveLetter(root string) string {
	vol := filepath.VolumeName(root)
	name := filepath.Base(root)
	if vol != "" && strings.Trim(root[len(vol):], `\/`) == "" {
		name = vol
	}
	if name == "" || name == "." || name == string(filepath.Separator) {
		return "?"
	}
	return strings.ToUpper(name[:1])
}

// rootFolders ajoute les dossiers créés à la racine du disque de Windows
// (C:\Data, C:\xampp…), rangés dans « Disque C ».
func (b *builder) rootFolders(sysDrive, user string) {
	if sysDrive == "" {
		return
	}
	entries, err := os.ReadDir(sysDrive)
	if err != nil {
		return
	}
	disk := i18n.Tf("Disque %s", driveLetter(sysDrive))
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), "$") || source.Excluded(e.Name(), DriveExcludes) || excludedFold(e.Name(), DriveExcludes) {
			continue
		}
		b.add(user, "drive", filepath.Join(sysDrive, e.Name()), disk+"/"+e.Name(), CommonExcludes, nil)
	}
}

// drive ajoute un autre disque interne entier, rangé dans « Disque D ».
func (b *builder) drive(root, user string) {
	b.add(user, "drive", root, i18n.Tf("Disque %s", driveLetter(root)), DriveExcludes, nil)
}

func excludedFold(name string, list []string) bool {
	for _, p := range list {
		if strings.EqualFold(p, name) {
			return true
		}
	}
	return false
}

// Measure compte les fichiers et leur taille, comme ils seront envoyés.
func Measure(root string, excludes, include []string) (files, bytes int64) {
	source.WalkDataSet(root, excludes, include, func(e source.Entry) error {
		if e.Kind == source.KindFile {
			files++
			bytes += e.Size
		}
		return nil
	}, nil)
	return files, bytes
}
