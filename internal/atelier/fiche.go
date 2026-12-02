package atelier

import (
	"bytes"
	"fmt"
	"html/template"
	"strings"
	"time"

	"github.com/bernard-linux/bernard/internal/i18n"
)

// FicheOptions personnalise la fiche remise à l'acheteur.
type FicheOptions struct {
	Seller string `json:"seller,omitempty"` // nom et contact du vendeur
	Notes  string `json:"notes,omitempty"`  // remarques (rayures, touche usée…)
	Owner  string `json:"owner,omitempty"`  // compte préparé pour l'acheteur
	// Preview : aperçu dans l'assistant, sans bouton d'impression (c'est
	// l'assistant qui imprime).
	Preview bool `json:"-"`
}

// FicheName est le nom du fichier de la fiche dans la langue en cours.
func FicheName() string {
	if i18n.Lang() == i18n.EN {
		return "Getting started (Bernard).html"
	}
	return "Prise en main (Bernard).html"
}

// Human écrit une taille en Go/To (base 1000, comme les fabricants).
func Human(b int64) string {
	switch {
	case b >= 1e12:
		return i18n.Tf("%.1f To", float64(b)/1e12)
	case b >= 1e9:
		return i18n.Tf("%.0f Go", float64(b)/1e9)
	}
	return i18n.Tf("%.0f Mo", float64(b)/1e6)
}

// ram arrondit la mémoire vive à la barrette (Gio, base 1024).
func ram(b int64) string {
	gib := float64(b) / (1 << 30)
	return i18n.Tf("%.0f Go", gib+0.4)
}

type kv struct{ K, V string }

// Fiche produit la fiche de prise en main (page HTML imprimable).
func Fiche(r Report, o FicheOptions) []byte {
	var specs []kv
	if r.CPU != "" {
		cpu := r.CPU
		if r.Cores > 0 {
			cpu += " " + i18n.Tf("(%d fils d'exécution)", r.Cores)
		}
		specs = append(specs, kv{i18n.T("Processeur"), cpu})
	}
	if r.RAM > 0 {
		specs = append(specs, kv{i18n.T("Mémoire vive"), ram(r.RAM)})
	}
	for _, d := range r.Disks {
		kind := i18n.T("disque dur")
		if d.SSD {
			kind = i18n.T("SSD (rapide)")
		}
		specs = append(specs, kv{i18n.T("Stockage"), Human(d.Size) + ", " + kind})
	}
	if len(r.GPUs) > 0 {
		var g []string
		for _, x := range r.GPUs {
			g = append(g, map[string]string{"nvidia": "NVIDIA", "amd": "AMD", "intel": "Intel"}[x])
		}
		specs = append(specs, kv{i18n.T("Carte graphique"), strings.Join(g, " + ")})
	}
	if r.OS != "" {
		specs = append(specs, kv{i18n.T("Système"), r.OS})
	}

	var state []kv
	for _, b := range r.Batteries {
		var v string
		switch b.State() {
		case "good":
			v = i18n.Tf("%d %% de sa capacité d'origine : en bon état.", b.Percent)
		case "worn":
			v = i18n.Tf("%d %% de sa capacité d'origine : usée, l'autonomie est réduite.", b.Percent)
		default:
			v = i18n.Tf("%d %% de sa capacité d'origine : à remplacer, l'ordinateur doit rester branché.", b.Percent)
		}
		state = append(state, kv{i18n.T("Batterie"), v})
	}
	for _, d := range r.Disks {
		switch d.Health {
		case "ok":
			state = append(state, kv{i18n.T("Disque"), i18n.T("contrôle de santé réussi.")})
		case "bad":
			state = append(state, kv{i18n.T("Disque"), i18n.T("le contrôle de santé signale un problème : sauvegardez vos fichiers régulièrement.")})
		}
	}
	if o.Notes != "" {
		state = append(state, kv{i18n.T("Remarques"), o.Notes})
	}

	login := i18n.T("le compte préparé pour vous")
	if o.Owner != "" {
		login = i18n.Tf("le compte « %s »", o.Owner)
	}
	steps := []string{
		i18n.Tf("Allumez l'ordinateur et connectez-vous avec %s. Le mot de passe provisoire vous est remis par le vendeur ; l'ordinateur vous demande aussitôt d'en choisir un nouveau, que vous seul connaîtrez.", login),
		i18n.T("Wi-Fi : cliquez sur l'icône du réseau, en haut ou en bas à droite de l'écran, choisissez votre réseau et saisissez son mot de passe."),
		i18n.T("Mises à jour : elles sont proposées automatiquement. Acceptez-les : elles sont gratuites et gardent l'ordinateur sûr."),
		i18n.T("Autres logiciels : ouvrez l'application « Logiciels » ; tout y est gratuit."),
		i18n.T("Vos documents Word, Excel et PowerPoint s'ouvrent et se modifient avec LibreOffice, déjà installé."),
		i18n.T("Imprimante : branchez-la ou connectez-la au même Wi-Fi ; la plupart sont reconnues seules."),
	}
	data := struct {
		Lang, Title, Model, Seller string
		Preview                    bool
		Specs, State               []kv
		Steps, Apps                []string
		L                          map[string]string
	}{
		Lang: i18n.Lang(), Title: i18n.T("Votre ordinateur"), Model: strings.TrimSpace(r.Vendor + " " + r.Model),
		Seller: o.Seller, Preview: o.Preview,
		Specs: specs, State: state, Steps: steps, Apps: r.Apps,
		L: map[string]string{
			"specs": i18n.T("Caractéristiques"), "state": i18n.T("État"), "steps": i18n.T("Premiers pas"), "apps": i18n.T("Logiciels installés"),
			"why": i18n.T("Pourquoi Linux ?"), "help": i18n.T("Besoin d'aide ?"), "print": i18n.T("Imprimer"),
			"whyText":  i18n.T("Cet ordinateur fonctionne sous Linux : un système gratuit, sûr et mis à jour, sans abonnement ni licence. Il donne une seconde vie à un matériel que Windows 11 refuse, avec tout ce qu'il faut pour Internet, le courrier, les documents, les photos et la musique."),
			"prepared": i18n.Tf("Fiche préparée le %s.", time.Now().Format("02/01/2006")),
		},
	}
	var buf bytes.Buffer
	if err := ficheTmpl.Execute(&buf, data); err != nil {
		return []byte(fmt.Sprintf("<p>%s</p>", template.HTMLEscapeString(err.Error())))
	}
	return buf.Bytes()
}

var ficheTmpl = template.Must(template.New("fiche").Parse(`<!doctype html>
<html lang="{{.Lang}}"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{.Title}}{{if .Model}} — {{.Model}}{{end}}</title>
<style>
:root{--ink:#1d2433;--muted:#5b6475;--line:#dfe3ea;--accent:#2f6f5e}
body{font:15px/1.55 system-ui,-apple-system,"Segoe UI",Cantarell,sans-serif;color:var(--ink);max-width:48rem;margin:2rem auto;padding:0 1rem}
h1{font-size:1.7rem;margin:0}h2{font-size:1.1rem;margin:1.6rem 0 .5rem;border-bottom:1px solid var(--line);padding-bottom:.25rem;color:var(--accent)}
.meta{color:var(--muted)}table{border-collapse:collapse;width:100%}td{padding:.3rem .5rem;border-bottom:1px solid var(--line);vertical-align:top}
td:first-child{width:11rem;color:var(--muted)}ol li{margin:.35rem 0}.apps{columns:2;padding-left:1.2rem}
.print{float:right;font:inherit;padding:.4rem .9rem;border:1px solid var(--line);border-radius:6px;background:#f5f7fa;cursor:pointer}
@media print{.print{display:none}body{margin:0;max-width:none}h2{break-after:avoid}}
</style></head><body>
{{if not .Preview}}<button class="print" onclick="window.print()">{{.L.print}}</button>{{end}}
<h1>{{.Title}}</h1>
{{if .Model}}<p class="meta">{{.Model}}</p>{{end}}
{{if .Specs}}<h2>{{.L.specs}}</h2><table>{{range .Specs}}<tr><td>{{.K}}</td><td>{{.V}}</td></tr>{{end}}</table>{{end}}
{{if .State}}<h2>{{.L.state}}</h2><table>{{range .State}}<tr><td>{{.K}}</td><td>{{.V}}</td></tr>{{end}}</table>{{end}}
<h2>{{.L.steps}}</h2><ol>{{range .Steps}}<li>{{.}}</li>{{end}}</ol>
{{if .Apps}}<h2>{{.L.apps}}</h2><ul class="apps">{{range .Apps}}<li>{{.}}</li>{{end}}</ul>{{end}}
<h2>{{.L.why}}</h2><p>{{.L.whyText}}</p>
{{if .Seller}}<h2>{{.L.help}}</h2><p>{{.Seller}}</p>{{end}}
<p class="meta">{{.L.prepared}}</p>
</body></html>
`))
