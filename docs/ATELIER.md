# Mode atelier (expert)

Pour qui remet à neuf de vieux ordinateurs sous Linux et les revend ou les
donne. Sur l'ordinateur à préparer : Bernard → lien « Mode atelier (expert) »
en bas de l'écran d'accueil.

> Mode expert : il modifie cet ordinateur. Les comptes supprimés et les
> réseaux Wi-Fi oubliés ne se récupèrent pas.

## Bilan de l'ordinateur

Fabricant et modèle, système, processeur, mémoire, disques internes (SSD ou
disque dur, et leur santé si `smartctl` est installé), et **usure réelle de
la batterie** : capacité actuelle par rapport à celle d'origine.

| Batterie | Qualification |
| --- | --- |
| 70 % et plus | bonne |
| 40 à 69 % | usée : autonomie réduite |
| moins de 40 % | à remplacer : l'ordinateur doit rester branché |

## Préparation

Tout est facultatif :

- **Mises à jour** du système et des applications Flatpak.
- **Nettoyage** : paquets inutiles, caches d'apt, journaux, rapports
  d'erreur.
- **Compte du futur propriétaire**, administrateur, avec un mot de passe
  provisoire que l'acheteur devra changer à sa première connexion.
- **Comptes de préparation supprimés au prochain démarrage**, avec leurs
  fichiers (compte connecté à vos comptes Google, Steam…). Un administrateur
  doit toujours rester : celui du futur propriétaire, ou un compte gardé.
- **Réseaux Wi-Fi de l'atelier oubliés.**

## Fiche pour l'acheteur

Une page imprimable (ou à enregistrer en PDF), rangée dans vos Documents
(« Prise en main (Bernard).html ») : caractéristiques, état réel de la
batterie et du disque, vos remarques (rayures, touche usée…), premiers pas
sous Linux (connexion, Wi-Fi, mises à jour, logiciels, documents Office,
imprimante), liste des logiciels installés, et votre contact. Le bouton
« Aperçu de la fiche » la montre avant toute action.

## Pour les développeurs

`internal/atelier` : `Diagnose` (lecture seule de `/sys`, `/proc`,
`/etc`), `Check` et `Prepare` (actions, avec un exécuteur remplaçable dans
les tests), `Fiche` (page HTML).
