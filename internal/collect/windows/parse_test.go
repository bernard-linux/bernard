package windows

import (
	"strings"
	"testing"

	"github.com/bernard-linux/bernard/internal/settings"
)

func TestLinuxLogin(t *testing.T) {
	cases := map[string]string{
		"Arnaud François": "arnaud-francois",
		"ARNAUD":          "arnaud",
		"Hélène.Dupont":   "helene-dupont",
		"2024 user":       "u2024-user",
		"   ":             "u",
	}
	for in, want := range cases {
		if got := LinuxLogin(in); got != want {
			t.Errorf("%q : %q, attendu %q", in, got, want)
		}
	}
}

const regOut = "\r\n" + `HKEY_LOCAL_MACHINE\SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\VLC media player
    DisplayName    REG_SZ    VLC media player
    DisplayVersion    REG_SZ    3.0.20
    Publisher    REG_SZ    VideoLAN

HKEY_LOCAL_MACHINE\SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\{90160000-0011}
    DisplayName    REG_SZ    Composant caché
    SystemComponent    REG_DWORD    0x1

HKEY_LOCAL_MACHINE\SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\KB123
    DisplayName    REG_SZ    Mise à jour
    ParentKeyName    REG_SZ    OfficeXP

HKEY_LOCAL_MACHINE\SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\Empty
    NoRemove    REG_DWORD    0x1

HKEY_CURRENT_USER\Software\Microsoft\Windows\CurrentVersion\Uninstall\Spotify
    DisplayName    REG_SZ    Spotify
    DisplayIcon    REG_SZ    C:\Users\a\AppData\Roaming\Spotify\Spotify.exe
`

func TestUninstallApps(t *testing.T) {
	apps := UninstallApps(ParseRegQuery(regOut))
	if len(apps) != 2 || apps[0].Name != "Spotify" || apps[1].Name != "VLC media player" || apps[1].Version != "3.0.20" {
		t.Fatalf("%+v", apps)
	}
	if apps[1].SourceID != "windows:VLC media player" || apps[1].Origin != "windows" {
		t.Errorf("%+v", apps[1])
	}
}

func TestShellFolders(t *testing.T) {
	out := ParseRegQuery(`HKEY_CURRENT_USER\Software\Microsoft\Windows\CurrentVersion\Explorer\User Shell Folders
    Personal    REG_EXPAND_SZ    %USERPROFILE%\OneDrive\Documents
    My Pictures    REG_EXPAND_SZ    D:\Photos
`)
	f := ShellFolders(out, `C:\Users\Arnaud`)
	if f["Personal"] != `C:\Users\Arnaud\OneDrive\Documents` || f["My Pictures"] != `D:\Photos` {
		t.Errorf("%v", f)
	}
}

const wlanXML = `<?xml version="1.0"?>
<WLANProfile xmlns="http://www.microsoft.com/networking/WLAN/profile/v1">
	<name>Maison</name>
	<SSIDConfig><SSID><hex>4D6169736F6E</hex><name>Maison</name></SSID></SSIDConfig>
	<connectionType>ESS</connectionType>
	<MSM><security>
		<authEncryption><authentication>WPA2PSK</authentication><encryption>AES</encryption></authEncryption>
		<sharedKey><keyType>passPhrase</keyType><protected>false</protected><keyMaterial>secret123</keyMaterial></sharedKey>
	</security></MSM>
</WLANProfile>`

func TestWlanKeyfile(t *testing.T) {
	p, err := ParseWlan([]byte(wlanXML))
	if err != nil {
		t.Fatal(err)
	}
	kf, err := p.Keyfile()
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"id=Maison", "ssid=Maison", "key-mgmt=wpa-psk", "psk=secret123", "type=wifi"} {
		if !strings.Contains(kf, want) {
			t.Errorf("%s absent :\n%s", want, kf)
		}
	}
	// La connexion doit passer le contrôle de la cible.
	if _, id, _, err := settings.SanitizeWifi(kf, nil); err != nil || id != "Maison" {
		t.Errorf("refusée par la cible : %v (%s)", err, id)
	}
	// Mot de passe chiffré (agent sans droits administrateur).
	p.Protected = true
	if _, err := p.Keyfile(); err == nil {
		t.Error("mot de passe chiffré accepté")
	}
	p.Auth = "WPA2"
	if _, err := p.Keyfile(); err == nil {
		t.Error("réseau d'entreprise accepté")
	}
	if keyfileSSID("Café;x") != "67;97;102;195;169;59;120;" {
		t.Error(keyfileSSID("Café;x"))
	}
}

func TestParseProfilesINI(t *testing.T) {
	ini := "[Install308046B0AF4A39CB]\r\nDefault=Profiles/b.default-release\r\nLocked=1\r\n\r\n" +
		"[Profile1]\r\nName=default\r\nIsRelative=1\r\nPath=Profiles/a.default\r\nDefault=1\r\n\r\n" +
		"[Profile0]\r\nName=default-release\r\nIsRelative=1\r\nPath=Profiles/b.default-release\r\n\r\n" +
		"[Profile2]\r\nName=ext\r\nIsRelative=0\r\nPath=D:\\Profil\r\n"
	got := ParseProfilesINI(ini)
	if len(got) != 2 || got[0].Dir != "b.default-release" || !got[0].Default || got[1].Default {
		t.Fatalf("%+v", got)
	}
}
