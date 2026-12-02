# Migrer depuis un ordinateur sous Windows

Depuis la version 0.10, l'ancien ordinateur peut être sous **Windows 10 ou
11**. Le nouvel ordinateur, lui, est sous Linux (Zorin OS, Linux Mint,
Ubuntu, Debian) avec Bernard installé, comme d'habitude.

## Sur l'ancien ordinateur (Windows)

1. Téléchargez [`Bernard.exe`](https://github.com/bernard-linux/bernard/releases/latest/download/Bernard.exe)
   et double-cliquez dessus. Rien ne s'installe.
2. Si Windows affiche « Windows a protégé votre ordinateur », cliquez sur
   « Informations complémentaires », puis « Exécuter quand même » (Bernard
   n'est pas encore signé numériquement).
3. Acceptez la demande d'autorisation (« Voulez-vous autoriser cette
   application… ») : elle permet de lire **tous** les comptes de l'ordinateur
   et les mots de passe des réseaux Wi-Fi. Refusée, Bernard continue avec les
   fichiers du compte ouvert seulement.
4. L'assistant s'ouvre dans le navigateur. Choisissez « Directement au nouvel
   ordinateur » (Wi-Fi ou câble réseau) ou « Sur un disque externe ».

Fermer l'onglet n'arrête pas un envoi en cours ; relancer `Bernard.exe`
rouvre la page. Sans page ouverte ni envoi en cours, Bernard s'arrête seul
après trois minutes.

**Windows n'est pas modifié.** La seule exception : une règle provisoire du
pare-feu laisse le nouvel ordinateur se signaler sur le réseau ; elle est
retirée quand Bernard se ferme.

## Ce qui suit

| Sur Windows | Sur le nouvel ordinateur |
| --- | --- |
| Chaque compte (profil de `C:\Users`) | Un compte du même nom, sans accent ni espace (« Arnaud François » → `arnaud-francois`). Son mot de passe se choisit à l'écran. Un administrateur de Windows devient administrateur. |
| Bureau, Documents, Téléchargements, Images, Musique, Vidéos — même déplacés (OneDrive, `D:\Photos`) | Les dossiers équivalents, dans la langue du système (`Images`, `Vidéos`…) |
| Le reste du profil (dossiers que vous y avez créés, `.ssh`, `.gitconfig`…) | Le dossier personnel |
| OneDrive | Un dossier `OneDrive` (voir plus bas) |
| Dossiers publics (`C:\Users\Public`) | `Public` |
| Dossiers ajoutés à la racine de `C:` (`C:\Data`, `C:\xampp`…) | `Disque C/…` |
| Autres disques internes (`D:`…) | `Disque D`, sans les dossiers de Windows ni ce qui est déjà copié |
| Profils Firefox et Thunderbird | Repris entiers, mots de passe et courrier compris, là où le Firefox installé les cherche (paquet, Snap ou Flatpak) |
| Chrome, Edge, Brave | Les favoris |
| Réseaux Wi-Fi | Repris avec leur mot de passe (réseaux personnels) |
| Applications | L'équivalent Linux, d'après la base de correspondances (`mappings/windows.json`). Pour Microsoft Office : ONLYOFFICE par défaut, ou LibreOffice, au choix dans la liste |

## Ce qui ne peut pas suivre

- **Mots de passe enregistrés dans Chrome, Edge ou Brave** : Windows les
  chiffre pour cet ordinateur seulement. Exportez-les depuis le navigateur
  (Paramètres → Mots de passe → Exporter) puis importez le fichier sur le
  nouveau, ou activez la synchronisation de votre compte Google ou
  Microsoft. Le bilan le rappelle.
- **Fichiers OneDrive restés dans le nuage** (icône de nuage dans
  l'Explorateur) : ils ne sont pas sur l'ordinateur. Bernard ne les
  télécharge pas et les liste au bilan ; installez un client OneDrive sous
  Linux ou passez par onedrive.com.
- **Fichiers ouverts** pendant la copie (messagerie Outlook ouverte) :
  fermez les applications avant de lancer l'envoi. Les fichiers `.pst`
  d'Outlook sont copiés, mais Thunderbird ne les lit pas directement.
- **Programmes de Windows** sans équivalent (logiciels comptables comme BOB,
  logiciels métier) : montrés « À faire à la main ». Certains fonctionnent
  avec Wine ; d'autres demandent une machine virtuelle Windows.
- **Applications du Microsoft Store** et **jeux** : pas encore reconnus.
  Les jeux Steam se réinstallent depuis Steam (Proton fait tourner la
  plupart des jeux Windows).
- **Réseaux Wi-Fi d'entreprise** (certificat, identifiant) : à configurer
  à la main.
- Réglages de Windows (fond d'écran, menu Démarrer, imprimantes) : non
  repris.

## Pour les développeurs

- Commandes : `cmd/bernard-windows` (`Bernard.exe`, sous-système graphique)
  et `cmd/bernard-agent` (même agent en ligne de commande :
  `bernard-agent.exe inventory -o inventaire.json`). `make windows` les
  compile depuis Linux.
- Inventaire : `internal/collect/windows`. Un script PowerShell lit en une
  fois applications, comptes, administrateurs, disques et dossiers usuels
  (sortie JSON en UTF-8) ; `netsh wlan export profile key=clear` exporte le
  Wi-Fi. La construction de l'inventaire (`Build`) est indépendante de
  Windows et testée sous Linux sur une arborescence factice.
- Format : chaque jeu de données porte `sub`, sa place dans le dossier
  personnel de la cible (`@PICTURES`, `@FIREFOX/x.default-release`,
  `Disque D`), résolue sur la cible par `internal/homemap`.
- L'intégration continue compile et teste sur un vrai Windows de GitHub, et
  y lance un inventaire réel.
