package mappings

import "testing"

func TestWindows(t *testing.T) {
	if err := Err(); err != nil {
		t.Fatal(err)
	}
	cases := map[string]string{
		"Mozilla Firefox (x64 fr)":                         "org.mozilla.firefox",
		"VLC media player":                                 "org.videolan.VLC",
		"Microsoft Office Professionnel Plus 2019 - fr-fr": "org.libreoffice.LibreOffice",
		"Google Chrome":                                    "com.google.Chrome",
		"Microsoft Edge":                                   "com.microsoft.Edge",
	}
	for name, want := range cases {
		e := Windows(name)
		if e == nil || e.Flatpak != want {
			t.Errorf("%s : %+v, attendu %s", name, e, want)
		}
	}
	if e := Windows("Microsoft Edge WebView2 Runtime"); e == nil || !e.Windows {
		t.Errorf("WebView2 : %+v", e)
	}
	if e := Windows("Microsoft Visual C++ 2015-2022 Redistributable (x64) - 14.38.33130"); e == nil || !e.Windows {
		t.Errorf("VC++ : %+v", e)
	}
	if e := Windows("NVIDIA Graphics Driver 546.33"); e == nil || !e.Hardware {
		t.Errorf("NVIDIA : %+v", e)
	}
	if e := Windows("7-Zip 23.01 (x64)"); e == nil || e.Builtin == "" {
		t.Errorf("7-Zip : %+v", e)
	}
	if Windows("Logiciel comptable BOB 50") != nil {
		t.Error("BOB n'a pas d'équivalent")
	}
}
