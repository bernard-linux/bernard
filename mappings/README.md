# Base de correspondances

`windows.json` associe une application installée sous Windows (nom affiché
dans « Applications et fonctionnalités », expression régulière sans casse) à
ce que Bernard fait sur le nouvel ordinateur :

| Champ | Effet |
| --- | --- |
| `flatpak` | installe cette application Flathub |
| `apt` | installe ce paquet de la distribution |
| `substitute` | avec `flatpak` : ce n'est pas la même application, mais son équivalent (affiché « Remplacée par … ») |
| `builtin` | Linux fournit déjà l'équivalent (nom affiché), rien à installer |
| `choices` | plusieurs équivalents Flathub au choix (`flatpak`, `name`, et `apt` : paquet qui le fournit déjà) ; le premier est proposé par défaut, l'utilisateur change dans la liste des applications |
| `windows` | composant propre à Windows (antivirus, bibliothèques), écarté |
| `hardware` | pilote ou outil d'un fabricant, écarté |

La première ligne qui correspond l'emporte : placez les cas particuliers
avant les cas généraux. Une application absente de la table est montrée
« À faire à la main ». `go test ./mappings` vérifie la table.

La table provisoire Snap → Flatpak vit encore dans `internal/plan/snapmap.go`.
