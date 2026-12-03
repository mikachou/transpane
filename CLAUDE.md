# transpane — notes pour Claude

Ce fichier résume les décisions prises avec l'auteur (mikachou) pendant la
conception, dans une conversation sur claude.ai que tu ne peux pas lire.
Suis-le ; en cas de doute, demande plutôt que de deviner.

## Le besoin

Une petite application de bureau pour traduire du texte affiché à l'écran
(sous-titres de vidéo, image, application sans copier-coller).

- Une **fenêtre transparente** dont on ne voit que la **bordure** et la
  **barre de titre**. On la place au-dessus du texte à traduire.
- On la **déplace** à la souris par la barre de titre, on la **redimensionne**
  par les bords et les coins.
- Elle reste **toujours au premier plan**, mais on peut la **réduire dans la
  barre des tâches** (le « panel » sous Xfce) pour la masquer.
- Barre de titre, de gauche à droite : poignée de déplacement, titre
  « Capture & Traduction », pastille des langues (« DE → FR », ouvre les
  réglages), bouton **réglages** (roue dentée), bouton **Traduire** (icône de
  cadre de capture avec des lignes de texte, + libellé), séparateur,
  réduire, fermer.
- **Traduire** : capture de la zone transparente (sans la barre de titre ni
  les bordures) → OCR → appel DeepL → affichage du résultat.
- **Résultat** : par défaut un panneau sombre accroché sous la fenêtre, avec
  « Allemand (détecté) → Français », les temps OCR/DeepL, le texte reconnu en
  petit, la traduction en grand, boutons copier et masquer.
- **Réglages** (fenêtre ou panneau modal) :
  - DeepL : clé d'API (+ bouton Tester qui affiche l'usage du mois), langue
    source (détection auto par défaut), langue cible, formalité (par défaut /
    plus formel / moins formel, seulement si la langue cible le permet),
    glossaire, serveur (auto selon la clé / free / pro) ;
  - OCR : langue de l'OCR (suivre la langue source par défaut),
    prétraitement (sous-titres / auto / aucun) ;
  - Fenêtre : mode d'affichage du résultat (panneau sous la zone, info-bulle,
    par-dessus le texte), toujours au premier plan, copier dans le
    presse-papiers, retraduire si le texte change, icône de notification,
    raccourci clavier de « Traduire » (Ctrl+Maj+T par défaut).

Maquette (privée, visible par l'auteur seulement) :
https://claude.ai/artifact/77hcmrQfgrTMfLzEQWc9py — trois écrans : fenêtre au
repos, après capture, réglages. Thème sombre, accent bleu `#5B9DFF`, police
Inter, bordure de 2 px, coins de 8 px.

## Décisions techniques

- **Langage : Go.** Un seul binaire par système.
- **Interface : Wails v3** (Go + HTML/CSS dans la WebView du système).
  Fenêtre sans cadre, fond transparent, toujours au premier plan. Vérifie la
  version courante et la doc v3 avant d'écrire l'interface : les noms
  d'options (`Frameless`, `AlwaysOnTop`, fond transparent, translucidité
  Linux, `--wails-draggable`) sont à confirmer, ne les invente pas.
  Interface en HTML/CSS/JS simple (pas de framework) sauf besoin réel.
- **Systèmes :** Linux d'abord (Xfce, **X11**, xfwm4 avec compositeur
  activé), Windows 10/11 ensuite. **Wayland hors périmètre.** macOS non visé.
- **OCR : Tesseract appelé en ligne de commande** (pas de cgo / gosseract).
  Déjà fait dans `internal/ocr`.
- **DeepL :** `internal/deepl`, adapté de
  https://github.com/mikachou/deepl-cli (dépôt de l'auteur, **lecture
  seule : n'y écris jamais**).
- **Configuration : propre à transpane.** `internal/config`, fichier JSON
  dans `os.UserConfigDir()/transpane/config.json`, mode 0600. **Ne jamais
  lire ni écrire la configuration de deepl-cli** (l'auteur ne veut pas
  qu'elles soient partagées).
- Wails utilise cgo : la version Windows se compile sous Windows (ou en CI),
  pas par compilation croisée depuis Linux.

## Ce qui existe déjà

| Chemin | Rôle | État |
|---|---|---|
| `internal/deepl` | client DeepL : `Translate`, `Languages`, `Usage`, `Glossaries`, erreurs typées (clé, quota, 429) | testé (httptest) |
| `internal/ocr` | `Preprocess` (niveaux de gris, agrandissement, mode sous-titres qui ne garde que le texte blanc), `Run` (tesseract en TSV), `FilterWords` (écarte les mots/lignes peu sûrs), `CleanText` (lignes → paragraphe, césures), `TesseractLang` (code DeepL → pack Tesseract), `FindTesseract` (PATH puis dossiers Windows) | testé, y compris avec le vrai Tesseract |
| `internal/config` | `Load`/`Save`/`Default`/`Path` | testé |
| `cmd/transpane-cli` | outil de dev : OCR (+ traduction) d'un fichier image, sans interface | — |

Réglages OCR validés sur une vraie capture de sous-titres YouTube : mode
`subtitles`, `--psm 6`, seuils de confiance 35 (mot) / 50 (ligne moyenne).
Même avec une zone large et chargée (ciel, voiture, herbe), le texte sort
propre.

## Étapes

1. **Prototype de fenêtre (le plus risqué, à faire en premier)** : fenêtre
   Wails sans cadre, intérieur transparent, toujours au premier plan,
   déplaçable par la barre de titre, redimensionnable, réductible dans le
   panel. Un bouton qui capture la zone intérieure et l'enregistre en PNG.
   L'auteur le teste sur son Xfce, puis sous Windows. Ne passe pas à la
   suite tant que ça ne marche pas chez lui.
2. **`internal/capture`** : capture d'un rectangle de l'écran (X11 +
   Windows), par exemple avec `github.com/kbinani/screenshot`.
   - Convertis les coordonnées de la fenêtre (pixels logiques) en pixels
     physiques si l'écran est mis à l'échelle (HiDPI) ; gère plusieurs
     écrans.
   - Capture seulement l'intérieur : sans barre de titre ni bordures.
   - Si la fenêtre elle-même apparaît dans la capture (selon compositeur),
     masque-la ~80 ms le temps de capturer.
3. **Chaîne complète** : bouton Traduire → capture → `ocr.Recognize` →
   `deepl.Translate` → panneau de résultat. Tout en goroutine, avec un état
   « en cours » sur le bouton et des erreurs lisibles (clé absente,
   Tesseract introuvable, quota DeepL…).
4. **Réglages** : listes de langues remplies par `Languages` (formalité
   grisée si `SupportsFormality` est faux), bouton Tester (`Usage`),
   glossaires (`Glossaries`, exigent une langue source explicite), langues
   Tesseract installées (`ocr.Languages`). Enregistrer la position et la
   taille de la fenêtre.
5. **Confort** : raccourci clavier global (X11 + Windows), icône de
   notification, copie dans le presse-papiers, autres modes d'affichage.
6. **Paquets** : binaire Linux (+ éventuellement .deb / AppImage), binaire
   Windows. CI GitHub Actions si utile.

Idée à proposer plus tard, pas à faire sans accord : rendre l'intérieur de
la fenêtre « traversable » par la souris (forme d'entrée X11 / région de
fenêtre Windows) pour pouvoir cliquer sur la vidéo en dessous.

## Commandes

```sh
go test ./...                       # tests (le test Tesseract est ignoré si deu n'est pas installé)
go vet ./... && GOOS=windows go vet ./...
go run ./cmd/transpane-cli -image capture.png -crop x,y,w,h -lang deu -save-pre /tmp/pre.png
go run ./cmd/transpane-cli -image capture.png -translate -target FR   # clé dans la config transpane
```

## Conventions

- Code, commentaires et messages de commit en anglais ; interface en
  français.
- Pas de secret dans le dépôt (la clé DeepL vit dans la config utilisateur).
- Garde `internal/*` sans dépendance à Wails : l'interface appelle ces
  paquets, pas l'inverse.
- Ajoute des tests pour toute logique hors interface.
- Points de vigilance : compositeur xfwm4 désactivé → intérieur noir ;
  Tesseract absent du PATH sous Windows (installeur UB Mannheim, chemin
  réglable) ; clés DeepL Free terminées par `:fx`.
