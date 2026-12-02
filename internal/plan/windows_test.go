package plan

import (
	"testing"

	"github.com/bernard-linux/bernard/internal/inventory"
)

func TestPlanWindowsApps(t *testing.T) {
	inv := &inventory.Inventory{
		Schema: inventory.Schema,
		Source: inventory.Source{OS: "windows", Desktop: "windows"},
		Users:  []inventory.User{{ID: "u1", Login: "arnaud", Home: `C:\Users\Arnaud`}},
		Apps: []inventory.App{
			{ID: "a1", Name: "VLC media player", Origin: inventory.OriginWindows},
			{ID: "a2", Name: "Microsoft Word 2019", Origin: inventory.OriginWindows},
			{ID: "a3", Name: "Microsoft Excel 2019", Origin: inventory.OriginWindows},
			{ID: "a4", Name: "7-Zip 23.01 (x64)", Origin: inventory.OriginWindows},
			{ID: "a5", Name: "NVIDIA Graphics Driver 546.33", Origin: inventory.OriginWindows},
			{ID: "a6", Name: "Microsoft Visual C++ 2015-2022 Redistributable (x64)", Origin: inventory.OriginWindows},
			{ID: "a7", Name: "BOB 50", Origin: inventory.OriginWindows},
			{ID: "a8", Name: "Git", Origin: inventory.OriginWindows},
		},
		DataSets: []inventory.DataSet{
			{ID: "d1", User: "u1", Kind: "folder", Path: `C:\Users\Arnaud\Documents`, Sub: "@DOCUMENTS", Files: 3, SizeBytes: 100},
		},
		Network: inventory.Network{Wifi: []string{"Maison"}},
	}
	tg := mintTarget()
	tg.AptAvailable = func(n string) bool { return n == "git" }
	tg.AptInstalled["libreoffice-core"] = true
	p, err := Build(inv, tg)
	if err != nil {
		t.Fatal(err)
	}
	m := byFrom(p)
	check := func(id, op, reason string) {
		t.Helper()
		if a := m[id]; a.Op != op || a.Reason != reason {
			t.Errorf("%s : %s/%s, attendu %s/%s", id, a.Op, a.Reason, op, reason)
		}
	}
	check("a1", OpInstall, "")
	check("a2", OpInstall, "")
	check("a3", OpSkip, ReasonDuplicate)
	check("a4", OpSkip, ReasonBuiltin)
	check("a5", OpSkip, ReasonHardware)
	check("a6", OpSkip, ReasonWindowsOnly)
	check("a7", OpReview, ReasonNoEquivalent)
	check("a8", OpInstall, "")
	if w := m["a2"]; w.Fidelity != FidelitySubstitute || w.Package != "org.onlyoffice.desktopeditors" || len(w.Alternatives) != 2 {
		t.Errorf("Word → ONLYOFFICE par défaut, LibreOffice au choix : %+v", w)
	}
	// LibreOffice choisi, déjà installé en paquet sur la cible : rien à faire.
	w := m["a2"]
	if !w.Choose("org.libreoffice.LibreOffice") || w.Op != OpSkip || w.Reason != ReasonAlreadyInstalled {
		t.Errorf("LibreOffice déjà présent : %+v", w)
	}
	if w.Choose("org.inconnu.App") {
		t.Error("équivalent hors liste accepté")
	}
	for _, a := range p.Actions {
		if a.Op == OpSettings || a.Op == OpKeyboard {
			t.Errorf("réglages du bureau proposés pour Windows : %+v", a)
		}
		if a.Op == OpCreateUser && a.Password != "ask" {
			t.Errorf("mot de passe à choisir attendu : %+v", a)
		}
	}
}
