package apply

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bernard-linux/bernard/internal/collect/windows"
	"github.com/bernard-linux/bernard/internal/engine"
	"github.com/bernard-linux/bernard/internal/homemap"
	"github.com/bernard-linux/bernard/internal/inventory"
	"github.com/bernard-linux/bernard/internal/remote"
	"github.com/bernard-linux/bernard/internal/session"
)

func put(t *testing.T, path, content string) {
	t.Helper()
	os.MkdirAll(filepath.Dir(path), 0o755)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// serve lance un agent sur l'inventaire et renvoie un client appairé.
func serve(t *testing.T, inv *inventory.Inventory) *remote.Client {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	pairer, _ := session.NewPairer("nouveau-pc")
	cfg, _ := session.ServerConfig()
	type result struct {
		c   *session.Conn
		err error
	}
	accepted := make(chan result, 1)
	go func() {
		raw, err := ln.Accept()
		if err != nil {
			accepted <- result{nil, err}
			return
		}
		c, err := pairer.Accept(context.Background(), raw, cfg)
		accepted <- result{c, err}
	}()
	go func() {
		c, err := session.Dial(context.Background(), ln.Addr().String(), pairer.Code(), "pc-windows")
		if err != nil {
			return
		}
		defer c.Close()
		(&remote.Server{Inv: inv}).Serve(context.Background(), c)
	}()
	r := <-accepted
	if r.err != nil {
		t.Fatalf("appairage : %v", r.err)
	}
	return &remote.Client{RW: r.c}
}

// TestWindowsLayout : les données d'un PC sous Windows arrivent là où un
// bureau Linux en français les attend.
func TestWindowsLayout(t *testing.T) {
	root := t.TempDir()
	users := filepath.Join(root, "C", "Users")
	prof := filepath.Join(users, "Arnaud")
	put(t, filepath.Join(prof, "NTUSER.DAT"), "registre")
	put(t, filepath.Join(prof, "Documents", "lettre.odt"), "lettre")
	put(t, filepath.Join(prof, "Pictures", "chat.jpg"), "miaou")
	put(t, filepath.Join(prof, "Downloads", "setup.exe"), "exe")
	put(t, filepath.Join(prof, "Projets", "index.php"), "<?php")
	put(t, filepath.Join(prof, "AppData", "Local", "x.db"), "interne")
	ff := filepath.Join(prof, "AppData", "Roaming", "Mozilla", "Firefox")
	put(t, filepath.Join(ff, "profiles.ini"), "[Profile0]\r\nName=default-release\r\nIsRelative=1\r\nPath=Profiles/ab.default-release\r\nDefault=1\r\n")
	put(t, filepath.Join(ff, "Profiles", "ab.default-release", "logins.json"), "{}")
	put(t, filepath.Join(ff, "Profiles", "ab.default-release", "parent.lock"), "")
	put(t, filepath.Join(prof, "AppData", "Local", "Google", "Chrome", "User Data", "Default", "Bookmarks"), "{\"roots\":{}}")
	put(t, filepath.Join(prof, "AppData", "Local", "Google", "Chrome", "User Data", "Default", "Login Data"), "chiffré")
	d := filepath.Join(root, "D")
	put(t, filepath.Join(d, "Archives", "vieux.zip"), "zip")

	si := &windows.SysInfo{Profile: prof, Admin: true}
	si.Profiles = append(si.Profiles, struct {
		LocalPath string
		SID       string
	}{prof, "S-1"})
	inv, _ := windows.Build(windows.Options{Info: si, UsersRoot: users, SystemDrive: filepath.Join(root, "C"), Drives: []string{d}})
	if err := inv.Validate(); err != nil {
		t.Fatal(err)
	}

	cli := serve(t, inv)
	defer cli.Close()
	got, err := cli.Inventory(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	j, st, err := engine.Begin(filepath.Join(t.TempDir(), "j.jsonl"), got.Identity())
	if err != nil {
		t.Fatal(err)
	}
	defer j.Close()
	r := &engine.Receiver{Src: cli, Journal: j, State: st}
	home := filepath.Join(t.TempDir(), "arnaud")
	os.Mkdir(home, 0o755)
	env := homemap.Env{Lang: "fr"}
	if err := windowsUserDirs(home, env, nil); err != nil {
		t.Fatal(err)
	}
	for _, ds := range got.DataSets {
		dst := home
		if ds.Sub != "" {
			if dst, err = subDest(r, home, ds, env, nil); err != nil {
				t.Fatalf("%s : %v", ds.Sub, err)
			}
		}
		if _, err := r.CopyDataSetAs(context.Background(), ds, dst, nil); err != nil {
			t.Fatalf("%s : %v", ds.Path, err)
		}
		if err := afterSub(dst, ds, nil); err != nil {
			t.Fatal(err)
		}
	}
	for _, want := range []string{
		"Documents/lettre.odt", "Images/chat.jpg", "Téléchargements/setup.exe", "Projets/index.php",
		".mozilla/firefox/ab.default-release/logins.json", ".mozilla/firefox/profiles.ini",
		".config/google-chrome/Default/Bookmarks", "Disque D/Archives/vieux.zip", ".config/user-dirs.dirs",
	} {
		if _, err := os.Stat(filepath.Join(home, want)); err != nil {
			t.Errorf("absent : %s", want)
		}
	}
	for _, never := range []string{"AppData", "NTUSER.DAT", ".mozilla/firefox/ab.default-release/parent.lock",
		".config/google-chrome/Default/Login Data", "Pictures", "Documents/Documents"} {
		if _, err := os.Stat(filepath.Join(home, never)); err == nil {
			t.Errorf("copié à tort : %s", never)
		}
	}
	ini, _ := os.ReadFile(filepath.Join(home, ".mozilla/firefox/profiles.ini"))
	if !strings.Contains(string(ini), "Path=ab.default-release") || !strings.Contains(string(ini), "Default=1") {
		t.Errorf("profiles.ini :\n%s", ini)
	}
}
