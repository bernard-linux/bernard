package atelier

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bernard-linux/bernard/internal/sysexec"
	"github.com/bernard-linux/bernard/internal/system"
)

func put(t *testing.T, root, rel, content string) {
	t.Helper()
	p := filepath.Join(root, rel)
	os.MkdirAll(filepath.Dir(p), 0o755)
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// fakeMachine reproduit un vieux portable : batterie usée, disque dur,
// compte de préparation, Wi-Fi de l'atelier.
func fakeMachine(t *testing.T) string {
	root := t.TempDir()
	put(t, root, "sys/class/dmi/id/sys_vendor", "ASUSTeK COMPUTER INC.\n")
	put(t, root, "sys/class/dmi/id/product_name", "N76VB\n")
	put(t, root, "etc/os-release", "PRETTY_NAME=\"Zorin OS 18\"\nID=zorin\n")
	put(t, root, "proc/cpuinfo", "processor\t: 0\nmodel name\t: Intel(R) Core(TM) i7-3630QM CPU @ 2.40GHz\nprocessor\t: 1\nmodel name\t: Intel(R) Core(TM) i7-3630QM CPU @ 2.40GHz\n")
	put(t, root, "proc/meminfo", "MemTotal:        8045232 kB\n")
	put(t, root, "sys/block/sda/size", "500118192\n")
	put(t, root, "sys/block/sda/removable", "0\n")
	put(t, root, "sys/block/sda/queue/rotational", "0\n")
	put(t, root, "sys/block/sda/device/model", "Samsung SSD 860\n")
	put(t, root, "sys/block/loop0/size", "1000\n")
	put(t, root, "sys/class/power_supply/BAT0/type", "Battery\n")
	put(t, root, "sys/class/power_supply/BAT0/energy_full", "8950000\n")
	put(t, root, "sys/class/power_supply/BAT0/energy_full_design", "50000000\n")
	put(t, root, "sys/class/power_supply/AC/type", "Mains\n")
	put(t, root, "etc/passwd", "root:x:0:0::/root:/bin/bash\nprobook:x:1000:1000:Atelier:/home/probook:/bin/bash\n")
	put(t, root, "etc/group", "sudo:x:27:probook\n")
	put(t, root, "etc/NetworkManager/system-connections/Atelier.nmconnection",
		"[connection]\nid=Atelier\nuuid=0b5e2b6a-1111-4c1c-9d6a-123456789abc\ntype=wifi\n\n[wifi]\nssid=Atelier\n")
	put(t, root, "usr/share/applications/firefox.desktop", "[Desktop Entry]\nName=Firefox\nName[fr]=Navigateur Firefox\nType=Application\n")
	put(t, root, "usr/share/applications/libreoffice-writer.desktop", "[Desktop Entry]\nName=LibreOffice Writer\nType=Application\n")
	put(t, root, "usr/share/applications/gnome-network-panel.desktop", "[Desktop Entry]\nName=Réseau\nType=Application\nCategories=GNOME;Settings;\n")
	put(t, root, "usr/share/applications/cache.desktop", "[Desktop Entry]\nName=Caché\nType=Application\nNoDisplay=true\n")
	old := system.Root
	system.Root = root
	t.Cleanup(func() { system.Root = old })
	return root
}

func TestDiagnoseAndFiche(t *testing.T) {
	root := fakeMachine(t)
	run := func(ctx context.Context, name string, args ...string) (string, error) {
		return "SMART overall-health self-assessment test result: PASSED\n", nil
	}
	r := Diagnose(context.Background(), root, run)
	if r.Model != "N76VB" || r.OS != "Zorin OS 18" || r.Cores != 2 || !strings.Contains(r.CPU, "i7-3630QM") {
		t.Errorf("machine : %+v", r)
	}
	if len(r.Disks) != 1 || !r.Disks[0].SSD || r.Disks[0].Health != "ok" || r.Disks[0].Size != 500118192*512 {
		t.Errorf("disques : %+v", r.Disks)
	}
	if len(r.Batteries) != 1 || r.Batteries[0].Percent != 17 || r.Batteries[0].State() != "replace" {
		t.Errorf("batterie : %+v", r.Batteries)
	}
	if len(r.Accounts) != 1 || !r.Accounts[0].Admin || len(r.Wifi) != 1 {
		t.Errorf("comptes / Wi-Fi : %+v / %v", r.Accounts, r.Wifi)
	}
	if strings.Join(r.Apps, ",") != "LibreOffice Writer,Navigateur Firefox" {
		t.Errorf("applications : %v", r.Apps)
	}
	html := string(Fiche(r, FicheOptions{Seller: "Arnaud, 0470 00 00 00", Notes: "Petite rayure sur le capot.", Owner: "utilisateur"}))
	for _, want := range []string{"N76VB", "17 % de sa capacit", "à remplacer", "8 Go", "256 Go, SSD", "Petite rayure",
		"compte « utilisateur »", "LibreOffice Writer", "Arnaud, 0470"} {
		if !strings.Contains(html, want) {
			t.Errorf("fiche : « %s » absent", want)
		}
	}
}

func TestCheck(t *testing.T) {
	accs := []system.Account{{Login: "probook", Admin: true}, {Login: "invite"}}
	if err := Check(Options{Remove: []string{"probook"}}, accs); err == nil {
		t.Error("dernier administrateur supprimé sans compte de remplacement")
	}
	if err := Check(Options{Remove: []string{"probook"}, Owner: &Owner{Login: "utilisateur", Password: "1234"}}, accs); err != nil {
		t.Error(err)
	}
	if err := Check(Options{Remove: []string{"inconnu"}}, accs); err == nil {
		t.Error("compte inconnu accepté")
	}
	if err := Check(Options{Owner: &Owner{Login: "x", Password: "1"}}, accs); err == nil {
		t.Error("mot de passe trop court accepté")
	}
}

func TestPrepare(t *testing.T) {
	root := fakeMachine(t)
	var cmds []string
	exec := func(ctx context.Context, c sysexec.Cmd) (string, error) {
		cmds = append(cmds, c.Name+" "+strings.Join(c.Args, " "))
		if c.Name == "getent" {
			return "", os.ErrNotExist
		}
		return "", nil
	}
	p := &Preparer{Sys: &system.System{Exec: exec}, Exec: exec, Bernard: "/usr/bin/bernard", Root: root}
	res := p.Prepare(context.Background(), Options{Update: true, ForgetWifi: true, Owner: &Owner{Login: "utilisateur", Password: "1234"}})
	if len(res.Failed) != 0 {
		t.Fatalf("échecs : %v", res.Failed)
	}
	all := strings.Join(cmds, "\n")
	for _, want := range []string{"apt-get update", "full-upgrade", "useradd", "passwd --expire -- utilisateur",
		"nmcli connection delete uuid 0b5e2b6a-1111-4c1c-9d6a-123456789abc"} {
		if !strings.Contains(all, want) {
			t.Errorf("commande absente : %s\n%s", want, all)
		}
	}
}
