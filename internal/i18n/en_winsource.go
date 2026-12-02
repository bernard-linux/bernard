package i18n

// Migration depuis Windows : agent, inventaire, placement sur la cible.
func init() {
	add(map[string]string{
		"Disque %s":                               "Drive %s",
		"choix inconnu pour %s : %s":              "unknown choice for %s: %s",
		"Ancien ordinateur":                       "Old computer",
		"informations de Windows illisibles : %w": "unreadable Windows information: %w",
		"informations de Windows non lues : applications et comptes incomplets":                                   "Windows information not read: apps and accounts incomplete",
		"profil %s illisible : relancez Bernard en administrateur pour le migrer":                                 "profile %s unreadable: restart Bernard as administrator to migrate it",
		"Bernard ne tourne pas en administrateur : les autres comptes et les mots de passe Wi-Fi ne sont pas lus": "Bernard is not running as administrator: other accounts and Wi-Fi passwords are not read",
		"fichier resté dans le nuage (OneDrive) : non téléchargé sur l'ancien ordinateur":                         "file still in the cloud (OneDrive): not downloaded on the old computer",
		"%s existe déjà et n'est pas un fichier":                                                                  "%s already exists and is not a file",
		"profil Wi-Fi incomplet": "incomplete Wi-Fi profile",
		"Wi-Fi « %s » : mot de passe non lu (lancez Bernard en administrateur)": "Wi-Fi “%s”: password not read (run Bernard as administrator)",
		"Wi-Fi « %s » (%s) : réseau d'entreprise, à configurer à la main":       "Wi-Fi “%s” (%s): enterprise network, to set up by hand",
		"Bernard ne peut pas démarrer : %v":                                     "Bernard cannot start: %v",
		"dossiers usuels de %s : %w":                                            "standard folders of %s: %w",
		"profil de « %s » : %w":                                                 "profile of “%s”: %w",
		"emplacement de « %s » : %w":                                            "location of “%s”: %w",
		"%s : fichier spécial impossible sous Windows":                          "%s: special file impossible on Windows",
		"cet ordinateur ne peut qu'envoyer ses données : installez Linux sur le nouvel ordinateur et ouvrez-y Bernard": "this computer can only send its data: install Linux on the new computer and open Bernard there",
		"emplacement inconnu sur le nouvel ordinateur : %s":                                                            "unknown location on the new computer: %s",
		"chemin refusé : %s": "path refused: %s",
		"netsh : %w":         "netsh: %w",
		"%s (%s) : favoris repris. Les mots de passe enregistrés ne peuvent pas quitter Windows : exportez-les depuis %s (Mots de passe → Exporter), ou activez la synchronisation de votre compte.": "%s (%s): bookmarks carried over. Saved passwords cannot leave Windows: export them from %s (Passwords → Export), or turn on your account's sync.",
	})
}
