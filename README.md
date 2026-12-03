# transpane

Une fenêtre transparente, toujours au premier plan, que l'on pose sur
n'importe quel texte à l'écran (sous-titres, image, application) pour le
traduire avec DeepL en un clic.

**État : en construction.** Les briques OCR et DeepL sont prêtes ;
l'interface (Wails) arrive.

## Prérequis

- [Tesseract](https://github.com/tesseract-ocr/tesseract) avec les langues
  que vous lisez (par exemple `tesseract-ocr-deu` sous Debian/Ubuntu).
  Sous Windows : l'installeur d'UB Mannheim.
- Une clé d'API [DeepL](https://www.deepl.com/pro-api) (l'offre Free suffit).
- Linux : session X11 avec compositeur activé (sous Xfce : Gestionnaire de
  fenêtres (peaufinage) → Compositeur).

## Configuration

transpane a son propre fichier, distinct de celui de deepl-cli :

- Linux : `~/.config/transpane/config.json`
- Windows : `%AppData%\transpane\config.json`

## Essayer la chaîne OCR + traduction sans interface

```sh
go run ./cmd/transpane-cli -image capture.png -lang deu
go run ./cmd/transpane-cli -image capture.png -translate -target FR
```
