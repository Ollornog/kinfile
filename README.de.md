# kinfile

*[English](README.md)*

`kinfile` führt ein Familienarchiv in schlichten Markdown-Dateien mit YAML-Frontmatter und macht daraus
einen geprüften, durchsuchbaren und teilbaren Stammbaum.

- Eine **Akte** je Person, Familie und Quelle; jede Quelle liegt einmal vor und wird per ID zitiert.
- `kinfile check` findet kaputte Daten, fehlende Belege und Widersprüche und schreibt einen Bericht.
- `kinfile build` erzeugt eine statische Website, die offline funktioniert (Doppelklick auf `index.html`):
  interaktiver Stammbaum, Personenseiten, Quellen mit Bildbetrachter, Zeitstrahl, Orte, offene Fragen.
- `kinfile build --public` erzeugt eine **geschwärzte** Ausgabe samt zip: Lebende und private Personen
  werden Platzhalter, private Stellen, private Ereignisse und gesperrte Quellen fallen weg.
- `kinfile gedcom` exportiert GEDCOM 5.5.1 für andere Genealogie-Programme.

Keine Datenbank, kein Server, kein Netz. Alles, was die Seite braucht, ist eingebettet; nichts wird von
Dritten nachgeladen.

## Bauen

```sh
go build -o kinfile ./cmd/kinfile      # oder: make build  (schreibt bin/kinfile)
make test lint                         # go test, gofmt, go vet
```

Abhängigkeiten: `gopkg.in/yaml.v3`, `github.com/yuin/goldmark`, Go-Standardbibliothek.

## Befehle

| Befehl | Wirkung |
|---|---|
| `kinfile check [ordner]` | Alles laden und prüfen, Bericht (`report_file`, Standard `FINDINGS.md`) in die Wurzel schreiben. Exit-Code 1 bei Fehlern. |
| `kinfile build [ordner] [--public]` | HTML nach `<output>/<output_internal>/` bzw. `<output>/<output_public>/` (+ `.zip`). |
| `kinfile gedcom [ordner] [--public]` | `<output>/kinfile.ged` bzw. `<output>/kinfile-public.ged`. |
| `kinfile seal [ordner] [--force] [--dry-run]` | `original/SHA256SUMS` je Quelle schreiben. Neue Dateien kommen dazu; geänderte oder fehlende werden gemeldet und nur mit `--force` neu versiegelt. |
| `kinfile fix-names [ordner] [--dry-run]` | Ordner und Dateien auf `<ID>_<slug>` umbenennen. |
| `kinfile new person\|family\|source [ordner]` | Nächste freie ID mit Gerüst anlegen. |

`ordner` ist ohne Angabe das aktuelle Verzeichnis. Schalter dürfen davor oder danach stehen.

## Aufbau der Ablage

Die Feldnamen sind englisch, die Ordnernamen frei wählbar (`kinfile.yaml`). Beispiel für ein deutsches Archiv:

```yaml
title: Familienarchiv
lang: de                 # en | de (Oberfläche, Bericht, Datumsformat)
root_person: P0016
report_file: MELDUNGEN.md
output_internal: intern
output_public: oeffentlich
dirs: {people: personen, families: familien, sources: quellen, research: recherche,
       context: kontext, output: ausgabe, archive: archiv}
lint:
  forbidden_chars: ["–", "—"]
```

Personenfotos liegen in `fotos/` oder `photos/`, abgeleitete Dateien einer Quelle in `ausschnitt/` oder
`excerpts/`, Originale in `original/`.

Elternbeziehungen tragen wie Ereignisse `sources`, `status` und `note`; ohne Quelle erscheinen sie in den
Meldungen. Status: `confirmed` (belegt), `probable` (wahrscheinlich: Quellen passen zusammen, keine sagt es
ausdrücklich), `reported` (erzählt), `hypothesis`, `uncertain` (ungeklärt).

Das vollständige Datenschema (Person, Familie, Quelle, Ereignisarten, Datumsformen, Status, Textverweise
`[P0016]`, `[Q0101: S. 4]`, Markierungen `[H]` und `[?]`, private Blöcke `<!-- private -->` … `<!-- /private -->`)
steht in der [englischen README](README.md#archive-layout).

Datumsformen: `1893-01-01`, `1893-01`, `1893`, `1918~` (ca.), `..1945` (vor), `1945..` (nach),
`1918/1919` (eins von beiden), `1930..1932` (zwischen). Ein Bereichsende darf ungefähr sein: `2020~..` (nach ca. 2020).
Ordnernamen tragen nur genaue, ungefähre und Entweder-oder-Jahre; offene oder begrenzte Bereiche ergeben `x`. Angezeigt bei `lang: de` als „26.03.1965“,
„ca. 1918“, „vor 1945“, „1918 oder 1919“, „zwischen 1930 und 1932“.

## Prüfungen

| Stufe | Meldungen |
|---|---|
| ❌ Fehler | Frontmatter nicht lesbar, ID fehlt oder doppelt, unbekannte Verweise (Frontmatter und Text), fehlende Akte, geänderte oder fehlende versiegelte Originale, unbekannter Ereignistyp, ungültiges Datum oder ungültiger Wert |
| ⚠️ Beleg fehlt | Pflichtereignis fehlt (Geburt; Tod bei `living: false`; Heirat bei `type: marriage`), Ereignis oder Elternverweis ohne Quelle, Pflichtereignis ohne Datum oder Ort |
| ℹ️ Hinweis | widersprüchliche Pflichtereignisse ohne `preferred`, veralteter Ordnername, Quelle ohne Datei und URL, Person ohne jede Beziehung, Quelle nennt eine Person, deren Ereignisse sie nicht zitieren, verbotene Zeichen, unversiegelte Originale |

Der Bericht ist nach Stufe, dann nach Person, Familie und Quelle gruppiert und verlinkt die Dateien. Er
enthält keinen Zeitstempel und kann daher versioniert werden.

## Öffentliche Ausgabe

Alles Öffentliche entsteht aus einer einzigen geschwärzten Kopie des Archivs; HTML, eingebettetes JSON,
GEDCOM und zip folgen denselben Regeln:

- Personen mit `living` ungleich `false` und Personen mit `private: true` werden zu „Lebende Person“ bzw.
  „Private Person“: Verwandtschaft bleibt, Namen, Daten, Texte, Fotos und die Akte entfallen;
- private Ereignisse, Familien und Quellen sowie `<!-- private -->`-Blöcke entfallen;
- Quellen mit `rights.share: false` entfallen samt Dateien; Verweise lauten „nicht öffentliche Quelle“;
- Recherche-Seiten und Seiten mit `private: true` entfallen;
- eine Familie erscheint, wenn mindestens ein Partner sichtbar ist; ihre Ereignisse nur, wenn alle es sind;
- Fotoquellen, die eine geschwärzte Person zeigen, verlieren ihre Dateien;
- volle Namen geschwärzter Personen im Fließtext werden zusätzlich ersetzt, auch in den Angaben der Quellen
  (Titel, Autor, Archiv, Signatur, Zitat); genaue Tagesdaten ihrer Ereignisse im Fließtext (`1940-07-11`,
  `11.07.1940`) werden zu `[…]`;
- Dateien werden unter neutralen Namen (`files/<ID>/…`) kopiert, Ordnernamen erscheinen nie.

Ein Test baut das mitgelieferte, frei erfundene Archiv (`testdata/archive`) öffentlich und durchsucht jede
Ausgabedatei samt zip-Inhalt nach Namen, Geburtsdaten und Texten der lebenden und privaten Testpersonen.

## Grenzen

- Erwähnt der Fließtext eine lebende Person nur mit Vor- oder Rufnamen, erkennt `kinfile` das nicht;
  dafür `[P…]`-Verweise oder private Blöcke nutzen.
- Der Stammbaum zeichnet je Person ein Elternpaar (leiblich, sonst das erste); weitere Eltern stehen in der
  Akte und in der Seitenleiste.
- GEDCOM kennt kein „oder“-Datum; `1918/1919` wird als `BET 1918 AND 1919` exportiert.

## Lizenz

MIT, siehe [LICENSE](LICENSE). Kontakt: mail@ollornog.de
