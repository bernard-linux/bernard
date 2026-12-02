//go:build windows

package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"github.com/bernard-linux/bernard/internal/agent"
	"github.com/bernard-linux/bernard/internal/i18n"
	"github.com/bernard-linux/bernard/internal/ui"
	"github.com/bernard-linux/bernard/internal/version"
)

const (
	createNoWindow = 0x08000000
	firewallRule   = "Bernard (migration vers Linux)"
	// idleQuit : sans page ouverte ni opération en cours pendant ce délai,
	// Bernard s'arrête (onglet fermé).
	idleQuit = 3 * time.Minute
)

var (
	kernel32     = syscall.NewLazyDLL("kernel32.dll")
	shell32      = syscall.NewLazyDLL("shell32.dll")
	user32       = syscall.NewLazyDLL("user32.dll")
	localeName   = kernel32.NewProc("GetUserDefaultLocaleName")
	shellExecute = shell32.NewProc("ShellExecuteW")
	messageBox   = user32.NewProc("MessageBoxW")
)

func main() {
	i18n.Set(userLang())
	args := os.Args[1:]
	if len(args) > 0 && args[0] == "version" {
		fmt.Println(version.Version)
		return
	}
	elevated := len(args) > 0 && args[0] == "--elevated"

	// Bernard déjà ouvert (onglet fermé par erreur) : on rouvre sa page.
	if url := runningURL(); url != "" {
		openBrowser(url)
		return
	}
	// Droits administrateur : demandés une fois. Refusés, Bernard continue
	// avec les fichiers du compte courant seulement.
	if !elevated && !agent.Admin() && relaunchAsAdmin() {
		return
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if agent.Admin() {
		allowDiscovery()
		defer removeFirewallRule()
	}

	ctrl := ui.NewController()
	srv, err := ui.NewServer(ctrl)
	if err != nil {
		alert(i18n.Tf("Bernard ne peut pas démarrer : %v", err))
		os.Exit(1)
	}
	go srv.Serve()
	saveURL(srv.URL())
	defer clearURL()
	openBrowser(srv.URL())

	idleSince := time.Now()
	tick := time.NewTicker(10 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
		case <-ctrl.Quit():
		case <-tick.C:
			if srv.Clients() > 0 || ctrl.Snapshot().Busy {
				idleSince = time.Now()
			}
			if time.Since(idleSince) < idleQuit {
				continue
			}
		}
		break
	}
	ctrl.Stop()
	srv.Shutdown()
}

func hidden(name string, args ...string) *exec.Cmd {
	cmd := exec.Command(name, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
	return cmd
}

// userLang renvoie la langue de la session Windows (« fr-BE »).
func userLang() string {
	buf := make([]uint16, 85)
	if r, _, _ := localeName.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf))); r == 0 {
		return "en"
	}
	return syscall.UTF16ToString(buf)
}

// relaunchAsAdmin relance Bernard en administrateur (fenêtre de Windows
// « Voulez-vous autoriser… »). Renvoie vrai si la nouvelle instance a
// démarré.
func relaunchAsAdmin() bool {
	exe, err := os.Executable()
	if err != nil {
		return false
	}
	verb, _ := syscall.UTF16PtrFromString("runas")
	file, _ := syscall.UTF16PtrFromString(exe)
	params, _ := syscall.UTF16PtrFromString("--elevated")
	r, _, _ := shellExecute.Call(0, uintptr(unsafe.Pointer(verb)), uintptr(unsafe.Pointer(file)), uintptr(unsafe.Pointer(params)), 0, 1)
	return r > 32
}

// allowDiscovery ouvre le pare-feu à Bernard le temps de la migration : le
// nouvel ordinateur se signale par une balise sur le réseau local.
func allowDiscovery() {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	removeFirewallRule()
	hidden("netsh.exe", "advfirewall", "firewall", "add", "rule", "name="+firewallRule, "dir=in", "action=allow",
		"program="+exe, "enable=yes", "profile=any").Run()
}

func removeFirewallRule() {
	hidden("netsh.exe", "advfirewall", "firewall", "delete", "rule", "name="+firewallRule).Run()
}

func openBrowser(url string) {
	hidden("rundll32.exe", "url.dll,FileProtocolHandler", url).Start()
}

func alert(msg string) {
	title, _ := syscall.UTF16PtrFromString("Bernard")
	text, _ := syscall.UTF16PtrFromString(msg)
	messageBox.Call(0, uintptr(unsafe.Pointer(text)), uintptr(unsafe.Pointer(title)), 0x10)
}

// urlFile garde l'adresse de la page (jeton compris) pour la rouvrir si
// l'utilisateur relance Bernard. Le dossier n'est lisible que par lui.
func urlFile() string {
	dir, err := os.UserCacheDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "Bernard", "ui.url")
}

func saveURL(url string) {
	if f := urlFile(); f != "" {
		os.MkdirAll(filepath.Dir(f), 0o700)
		os.WriteFile(f, []byte(url), 0o600)
	}
}

func clearURL() {
	if f := urlFile(); f != "" {
		os.Remove(f)
	}
}

// runningURL renvoie l'adresse d'un Bernard déjà ouvert qui répond encore.
func runningURL() string {
	f := urlFile()
	if f == "" {
		return ""
	}
	b, err := os.ReadFile(f)
	if err != nil {
		return ""
	}
	url := strings.TrimSpace(string(b))
	if !strings.HasPrefix(url, "http://127.0.0.1:") {
		return ""
	}
	cl := http.Client{Timeout: 2 * time.Second}
	resp, err := cl.Get(strings.SplitN(url, "?", 2)[0])
	if err != nil {
		os.Remove(f)
		return ""
	}
	resp.Body.Close()
	return url
}
