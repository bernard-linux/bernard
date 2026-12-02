//go:build windows

package windows

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/bernard-linux/bernard/internal/i18n"
	"github.com/bernard-linux/bernard/internal/inventory"
	"github.com/bernard-linux/bernard/internal/settings"
)

// createNoWindow évite qu'une fenêtre de console s'ouvre à chaque commande.
const createNoWindow = 0x08000000

func command(ctx context.Context, name string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
	return cmd
}

// Collect fait l'inventaire de cet ordinateur sous Windows (lecture seule).
// Les réglages servis en administrateur (Wi-Fi avec mot de passe) sont
// renvoyés à part.
func Collect(ctx context.Context, agentVersion string, skipData bool) (*inventory.Inventory, settings.Extras, error) {
	opt := Options{AgentVersion: agentVersion, SkipData: skipData}
	opt.Hostname, _ = os.Hostname()

	pctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	out, err := command(pctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-Command", Script).Output()
	if err == nil {
		opt.Info, err = ParseSysInfo(out)
	}
	if err != nil && ctx.Err() != nil {
		return nil, settings.Extras{}, ctx.Err()
	}

	sysDrive := os.Getenv("SystemDrive")
	if sysDrive == "" {
		sysDrive = "C:"
	}
	opt.SystemDrive = sysDrive + `\`
	opt.UsersRoot = filepath.Join(opt.SystemDrive, "Users")
	if opt.Info != nil {
		for _, d := range opt.Info.Disks {
			if !strings.EqualFold(d.DeviceID, sysDrive) {
				opt.Drives = append(opt.Drives, d.DeviceID+`\`)
			}
		}
	}
	opt.Wifi, opt.WifiErr = exportWifi(ctx)
	inv, ex := Build(opt)
	return inv, ex, nil
}

// exportWifi exporte les profils Wi-Fi (mots de passe en clair si Bernard
// tourne en administrateur) dans un dossier temporaire, aussitôt effacé.
func exportWifi(ctx context.Context) ([]WlanProfile, error) {
	dir, err := os.MkdirTemp("", "bernard-wifi-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	wctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	if out, err := command(wctx, "netsh.exe", "wlan", "export", "profile", "folder="+dir, "key=clear").CombinedOutput(); err != nil {
		// Pas de carte Wi-Fi, ou service WLAN arrêté : rien à reprendre.
		if len(strings.TrimSpace(string(out))) > 0 && strings.Contains(strings.ToLower(string(out)), "wlansvc") {
			return nil, nil
		}
		return nil, i18n.Errorf("netsh : %w", err)
	}
	files, _ := filepath.Glob(filepath.Join(dir, "*.xml"))
	var out []WlanProfile
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		if p, err := ParseWlan(b); err == nil && p.Name != "" {
			out = append(out, p)
		}
	}
	return out, nil
}

// IsAdmin indique que Bernard tourne en administrateur (« net session »
// n'est permis qu'à un administrateur).
func IsAdmin() bool {
	return command(context.Background(), "net.exe", "session").Run() == nil
}
