<p align="center"><img src="../docs/kinfile.png" width="250" height="250" alt="kinfile-Logo"></p>
<h1 align="center">kinfile</h1>

<p align="center"><a href="../README.md">English</a> · <b>Deutsch</b></p>

`kinfile` führt ein Familienarchiv in schlichten Markdown-Dateien mit YAML-Frontmatter und macht daraus
einen geprüften, durchsuchbaren und teilbaren Stammbaum.

- Eine **Akte** je Person, Familie und Quelle; jede Quelle liegt einmal vor und wird per ID zitiert.
- `kinfile check` findet kaputte Daten, fehlende Belege und Widersprüche und schreibt einen Bericht.
- `kinfile build` erzeugt eine statische Website, die offline funktioniert (Doppelklick auf `index.html`):
  interaktiver Stammbaum (Eltern, Kinder und Geschwister jeder Person einzeln, alles auf einmal oder nur der Hauptbaum
  auf- und zuklappbar; jeder Partner steht neben der Person, Kinder und Halbgeschwister stehen unter dem Paar, von dem
  sie abstammen),
  Personenseiten, Quellen mit Bildbetrachter, Zeitstrahl, Orte, offene Fragen.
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
| `kinfile check [ordner] [--full]` | Alles laden und prüfen, Bericht (`report_file`, Standard `FINDINGS.md`) in die Wurzel schreiben. Exit-Code 1 bei Fehlern. `--full` liest jedes versiegelte Original, statt dem Prüfsummen-Zwischenspeicher zu vertrauen. |
| `kinfile build [ordner] [--public]` | HTML nach `<output>/<output_internal>/` bzw. `<output>/<output_public>/` (+ `.zip`). Die interne Ausgabe kopiert verlinkte Dateien von außerhalb des Archivs und aus Ordnern, die sie nicht rendert (etwa Recherche), nach `linked/` (siehe Verlinkte Dateien). |
| `kinfile gedcom [ordner] [--public]` | `<output>/kinfile.ged` bzw. `<output>/kinfile-public.ged`. |
| `kinfile seal [ordner] [--force] [--dry-run] [--full]` | `original/SHA256SUMS` je Quelle schreiben. Neue Dateien kommen dazu; geänderte oder fehlende werden gemeldet und nur mit `--force` neu versiegelt. `--full` liest jedes Original, statt dem Prüfsummen-Zwischenspeicher zu vertrauen. |
| `kinfile fix-names [ordner] [--dry-run]` | Ordner und Dateien auf `<ID>_<slug>` umbenennen. |
| `kinfile new person\|family\|source [ordner]` | Nächste freie ID mit Gerüst anlegen. |

`ordner` ist ohne Angabe das aktuelle Verzeichnis. Schalter dürfen davor oder danach stehen.

## Aufbau der Ablage

```
kinfile.yaml                      Einstellungen
personen/P0016_<slug>/index.md    Personenakte (+ fotos/ oder photos/)
familien/F0010_<slug>.md          Paar: Partner, Heirat, Trennung, Geschichte
quellen/Q0101_<jahr>_<titel>/     index.md, original/ (unveränderte Dateien + SHA256SUMS), ausschnitt/ oder excerpts/
recherche/  kontext/              freie Markdown-Seiten (gerendert; Recherche nur intern)
ausgabe/                          erzeugt
```

Die Feldnamen sind englisch, die Ordnernamen frei wählbar (`kinfile.yaml`). Beispiel für ein deutsches Archiv:

```yaml
title: Familienarchiv
lang: de                 # en | de (Oberfläche, Bericht, Datumsformat)
root_person: P0016       # Anfang des Stammbaums
report_file: MELDUNGEN.md
output_internal: intern
output_public: oeffentlich
dirs: {people: personen, families: familien, sources: quellen, research: recherche,
       context: kontext, output: ausgabe, archive: archiv}
lint:
  forbidden_chars: ["–", "—"]
places:                  # Ortsverzeichnis für die Kartenseite, siehe „Karte“
  Kleinweiler: {lat: 49.12, lon: 8.05}
```

### Person

```yaml
---
id: P0003
name: {given: Friedrich August, call: Fritz, surname: Brömmel, birth_surname: , aka: []}
                         # birth_surname wird, wenn gesetzt, angezeigt und sortiert (Ehename: surname)
sex: m                   # m | f | u
living: false            # false | true | unknown (alles außer false gilt als lebend)
private: false
familysearch: ABCD-123
parents:                 # jeder Verweis braucht eine Quelle, wie ein Ereignis
  - id: P0007
    sources: ["Q0102: Nr. 12"]
    status: confirmed
  - id: P0100
    type: adoptive         # biological (Vorgabe) | social | adoptive | foster | step
    sources: [Q0010]
    status: probable
    note: Zog sie ab 1912 auf; eine förmliche Adoption ist nicht belegt.
events:
  - type: birth
    date: 1891-04-12
    place: Talheim
    sources: ["Q0001: Nr. 17"]
---
## Life / ## Hypotheses / ## Open questions / ## Research / ## Notes
```

Ereignisarten: `birth baptism confirmation death burial residence occupation education military religion
emigration immigration other` (Personen), `engagement marriage separation divorce` (Familien).
Ereignisfelder: `type date place value sources status note preferred private label`.

Datumsformen: `1893-01-01`, `1893-01`, `1893`, `1918~` (ca.), `..1945` (vor), `1945..` (nach),
`1918/1919` (eins von beiden), `1930..1932` (zwischen). Ein Bereichsende darf ungefähr sein: `2020~..` (nach ca. 2020).
Ordnernamen tragen nur genaue, ungefähre und Entweder-oder-Jahre; offene oder begrenzte Bereiche ergeben `x`. Angezeigt bei `lang: de` als „26.03.1965“,
„ca. 1918“, „vor 1945“, „1918 oder 1919“, „zwischen 1930 und 1932“.

Status: `confirmed` (belegt: eine Quelle sagt es), `probable` (wahrscheinlich: Quellen passen zusammen, keine sagt es
ausdrücklich), `reported` (erzählt, sekundär), `hypothesis`, `uncertain` (ungeklärt); fehlt er, wird er aus den Quellen
abgeleitet. Dieselben Felder gelten für Elternverweise; ohne Quelle erscheinen sie in den Meldungen als fehlender Beleg.
Widersprüchliche Angaben sind getrennte Ereignisse; eines bekommt `preferred: true`.

`names` (im Kopf von Person, Familie, Quelle oder Seite) ordnet einen bloßen Vornamen in den Texten dieses
Datensatzes einer Person zu, für Namen, die mehrere tragen: `names: {Klaus: P0049, Helga: P0071}`. Der Wert `"-"` heißt: niemand aus
dem Archiv (ein Archivar, eine Straße, ein Heiliger). Das Wort bleibt dann so stehen, auch in der öffentlichen
Ausgabe; nur nehmen, wo das unbedenklich ist: `names: {Martin: "-"}`.

Textverweise: `[P0016]`, `[F0010]`, `[Q0101]`, `[Q0101: S. 4]`; Markierungen `[H]` (Hypothese) und `[?]` (offen).
Private Passagen: `<!-- private -->` … `<!-- /private -->`.

Personenfotos liegen in `fotos/` oder `photos/`, abgeleitete Dateien einer Quelle in `ausschnitt/` oder
`excerpts/`, Originale in `original/`.

### Familie und Quelle

```yaml
---
id: F0010
partners: [P0003, P0004]
type: marriage           # marriage | partnership | unknown
events: [{type: marriage, date: 1919-05-17, place: Talheim, sources: [Q0002]}]
---
```

```yaml
---
id: Q0101
title: Heiratsurkunde Talheim Nr. 512/1884
kind: civil-record       # civil-record church-record directory archive-file military newspaper gravestone
                         # photo letter message oral manuscript index book website tree
date: 1884-06-24
author:                  # optional, wird als GEDCOM AUTH exportiert
repository: Staatsarchiv
call_number: Standesamtsregister 1884, Bd. 3
citation: "…"
urls: ["https://…"]
quality: {source: original, information: primary}
people: [P0007, P0008]
rights: {share: true, note: ""}   # share: false = nie in der öffentlichen Ausgabe
private: false
received: 2026-12-15
---
```

## Karte

`map.html` (Navigationspunkt „Karte“) zeichnet die Orte aller Ereignisse auf eine Grundkarte. Wie der Stammbaum
nutzt die Kartenseite das ganze Fenster; die Navigation öffnet der Knopf „Menü“ in einer schmalen Kopfleiste, sie
schließt mit Escape oder einem Klick daneben. Die Karte zeigt je Ort eine Markierung (Form und Farbe nennen die
häufigste Ereignisart, die Zahl zählt die Ereignisse), einen Filter nach Ereignisart und Jahresspanne und ein
Feld, das beim Anklicken die Personen und Ereignisse des Ortes mit Links auf ihre Seiten auflistet.

Jedes Ereignis mit Ort ist eine Station der Karte, gleich welcher Art (Geburt, Taufe, Wohnort, Beruf, Ausbildung,
Militär, Aus- und Einwanderung, Religion, Tod, Bestattung, Familienereignisse, Sonstiges); der Filter gruppiert
sie. **Abspielen** lässt das Jahr vom frühesten bis zum spätesten Ereignis laufen: Eine Markierung erscheint, wenn
ihr erstes Ereignis erreicht ist, und bleibt; das jüngste Jahrzehnt ist umringt, neue Ereignisse springen einmal
auf; das Jahr steht groß in der Ecke, der Regler spult, drei Tempi. Ereignisse ohne Jahr erscheinen am Ende oder
nach „Stopp“. Nichts startet von selbst; bei `prefers-reduced-motion` springt Abspielen von Ereignisjahr zu
Ereignisjahr ohne Effekte. **Wege zeigen** (Vorgabe aus) zeichnet für jeden Umzug einer Person einen Pfeil:
aufeinanderfolgende datierte Ereignisse an verschiedenen Orten, nach Datum sortiert, ein Aufenthalt am selben Ort
zählt einmal; ein Familienereignis (Heirat) zählt für beide Partner. Die Wege aller sind gestrichelt mit offener
Spitze, der Weg der im Personenfeld (oder mit dem Knopf „Weg“ im Ortsfeld) gewählten Person durchgezogen, dicker,
mit gefüllter Spitze, nichts hängt an der Farbe. Beim Abspielen erscheint ein Pfeil, wenn sein Umzug erreicht ist.
Die öffentliche Ausgabe listet und zeichnet nur sichtbare Personen.

Die Kopfleiste der Karte ist eine kompakte Zeile: Menü, Titel, Abspielen/Pause mit Jahresregler und Jahr, Zoom und
Einpassen, ein Knopf „Filter“ mit der Zahl der aktiven Filtergruppen (Ereignisarten, Jahre, Wege) und ein
„i“-Knopf mit den Hinweisen (Orte ohne Koordinaten, Orte außerhalb des Ausschnitts). Ereignisarten, Jahre, Tempo,
Wege mit Personensuche und „Alle Orte zeigen“ stehen im Filterbereich, der sich über der Karte öffnet, ohne sie zu
verschieben; er ist zunächst zu, der Zustand wird im Browser gemerkt, Escape schließt ihn (und die Hinweise). Sind
Wege an, zeigt ein Chip „Weg: <Name> ✕“ in der Leiste das auch bei geschlossenem Bereich und schaltet sie aus.
Bereich und Hinweise sind `<details>`-Elemente und gehen per Tastatur und Touch; auf dem Handy bricht der
Regler in eine zweite Zeile um.

kinfile bringt keine Koordinaten mit. Die Archivbetreuung führt ein Ortsverzeichnis unter `places:` in
`kinfile.yaml`: Schlüssel ist der Ort, wie er in den Ereignissen steht, `lat` und `lon` sind Dezimalgrad,
`aliases` weitere Schreibweisen desselben Ortes. Namen werden ohne Groß-/Kleinschreibung, Akzente und
Satzzeichen verglichen (`Köln` = `koeln`).

```yaml
places:
  Köln: {lat: 50.9375, lon: 6.9603, aliases: [Cöln, Colonia]}
  Neustadt am Fluss: {lat: 49.35, lon: 8.14}
```

Ein Ort ohne Eintrag wird nicht gezeichnet; die Seite sagt, wie viele Orte fehlen, und sobald das Archiv ein
Ortsverzeichnis hat, meldet `kinfile check` jeden davon als Hinweis (nie als Fehler). Die Karte zeichnet das
Seitenskript aus einem mitgelieferten Umriss Europas und einer groben Weltkarte (`internal/render/html/assets/mapbase.js`, erzeugt mit
`scripts/build_mapbase.py` aus Natural Earth, gemeinfrei, vereinfacht):
keine Kacheln, keine Anfragen, sie läuft auch von `file://`. Verschieben und Zoomen per Ziehen, Mausrad,
Zwei-Finger-Geste, Tasten und Knöpfe. Die erste Ansicht passt auf den Hauptteil der Orte, einzelne ferne Orte schrumpfen sie nicht; ein Hinweis und der Knopf „Alle Orte zeigen“ führen zu ihnen. Die öffentliche Ausgabe baut die Karte aus der geschwärzten Kopie; Orte, die
nur in Ereignissen verborgener Personen vorkommen, werden weder gezeichnet noch aufgelistet.

## Prüfungen

| Stufe | Meldungen |
|---|---|
| ❌ Fehler | Frontmatter nicht lesbar, ID fehlt oder doppelt, unbekannte Verweise (Frontmatter und Text), fehlende Akte, geänderte oder fehlende versiegelte Originale, unbekannter Ereignistyp, ungültiges Datum oder ungültiger Wert |
| ⚠️ Beleg fehlt | Pflichtereignis fehlt (Geburt; Tod bei `living: false`; Heirat bei `type: marriage`), Ereignis oder Elternverweis ohne Quelle, Pflichtereignis ohne Datum oder Ort |
| ℹ️ Hinweis | Ort in einem Ereignis ohne Koordinaten unter `places:` (nur wenn das Archiv ein Ortsverzeichnis führt), widersprüchliche Pflichtereignisse ohne `preferred`, veralteter Ordnername, Quelle ohne Datei und URL, Person ohne jede Beziehung, Quelle nennt eine Person, deren Ereignisse sie nicht zitieren, verbotene Zeichen, unversiegelte Originale, öffentlicher Text nennt eine geschwärzte Person mit einem Vornamen, den auch eine sichtbare Person trägt, Verweis auf einen Ordner, eine fehlende Datei oder einen symbolischen Link, den die interne Ausgabe kopieren würde (nicht kopiert, siehe Verlinkte Dateien) |

Der Bericht ist nach Stufe, dann nach Person, Familie und Quelle gruppiert und verlinkt die Dateien. Er
enthält keinen Zeitstempel und kann daher versioniert werden.

**Prüfsummen-Zwischenspeicher.** `check`, `build` und `seal` vergleichen jedes versiegelte Original mit
`original/SHA256SUMS`. Damit langsamer Speicher (ein Netz- oder FUSE-Laufwerk) nicht bei jedem Lauf ganz gelesen
wird, liegen die Prüfsummen mit Größe und Änderungszeit (mtime) jeder Datei in `.kinfile-hashcache.json` in der
Wurzel des Archivs: Ein Original mit unveränderter Größe und mtime wird nicht erneut gelesen, verglichen wird seine
gespeicherte Prüfsumme. Das findet Bearbeitungen, ersetzte Scans und von einer Synchronisierung überschriebene
Dateien, weil sie Größe oder mtime ändern. Es findet **keine** Änderung, die beides gleich lässt, etwa einen
stillen Fehler auf dem Datenträger oder eine Bearbeitung, deren mtime zurückgesetzt wurde. `kinfile check --full`
und `kinfile seal --full` lesen und prüfen jedes Original und erneuern den Zwischenspeicher; einen davon ab und zu
laufen lassen und immer, bevor man sich auf das Siegel verlässt, etwa vor dem Kopieren des Archivs. Eine Datei, die
weniger als zwei Sekunden vor dem Lesen geschrieben wurde, kommt nicht in den Zwischenspeicher, weil grobe
Zeitstempel ein zweites Schreiben verbergen könnten. Die Inode-Nummer gehört nicht zum Schlüssel, weil Netz- und
FUSE-Laufwerke nach dem erneuten Einhängen neue Nummern vergeben können. `check` und `seal` geben aus, wie viele
Originale sie gelesen und wie viele sie aus dem Zwischenspeicher genommen haben. Den Zwischenspeicher zu löschen
ist gefahrlos: Der nächste Lauf liest einmal alles.

## Verlinkte Dateien

Eine Akte oder Seite darf auf ein Original verweisen, das in einem Ordner neben dem Archiv liegt, statt eine Kopie
darin zu halten, etwa `[Brief 1923](../../../briefe/1923-brief.pdf)` (relativ zur Markdown-Datei, wie jeder Verweis).
Die **interne Ausgabe** kopiert jede solche Datei nach `linked/<hash>/<dateiname>` in ihren Ordner und verweist auf
die Kopie, damit der Ordner in sich vollständig ist: Er öffnet sich offline per Doppelklick und lässt sich ohne die
Nachbarordner auf einen Webserver legen. `<hash>` sind die ersten 12 Hex-Stellen der SHA-256 des Verweisziels relativ
zur Archivwurzel; zwei gleichnamige Dateien stoßen so nicht zusammen, und der Originalname bleibt lesbar.

Dasselbe gilt für eine Datei **innerhalb** des Archivs, die die Ausgabe nicht selbst zeigt, typisch ein Transkript,
ein Brief oder ein PDF im Recherche-Ordner (`dirs.research`): Gerendert werden dort nur die Markdown-Seiten, ein
Verweis von einer Seite auf das daneben liegende `transkript.txt` führte also ins Leere, sobald nur die Ausgabe
hochgeladen wird. Die interne Ausgabe kopiert auch eine solche Datei nach `linked/`.

- Kopiert werden relative Verweise auf **reguläre Dateien** außerhalb der Archivwurzel, und innerhalb auf jede Datei,
  die keine Markdown-Datei ist (das sind Seiten) und nicht im **Quellen**-Ordner (`dirs.sources`) oder im
  Ausgabe-Ordner liegt.
- **Originale von Quellen werden nie kopiert**: Sie sind groß und werden neben der Ausgabe bereitgestellt. Ein Verweis
  auf eine Datei im Quellen-Ordner zeigt weiter ins Archiv (relativ zum Ausgabe-Ordner, wie die Quellenseiten und
  Personenfotos). URLs (`https:`, `mailto:` …) und absolute Pfade bleiben, wie sie sind.
- Ein Verweis auf einen **Ordner**, eine **fehlende** Datei oder einen **symbolischen Link** (oder eine andere
  Sonderdatei) wird nicht kopiert und bleibt wie geschrieben; `kinfile check` meldet jeden davon als Hinweis, nie als
  Fehler. Auf einen symbolischen Link geprüft wird nur der letzte Teil des Pfads: Ordner auf dem Weg, auch die
  Archivwurzel und der Nachbarordner, dürfen symbolische Links sein. Zum Veröffentlichen die echte Datei verlinken.
  Ein Ordner wird nie kopiert und es entsteht kein Verzeichnislisting, auch nicht für einen Ordner im Archiv wie den
  Recherche-Ordner.
- Eine Kopie wird nur neu geschrieben, wenn sich Größe oder Änderungszeit des Originals geändert haben oder die Kopie
  fehlt; Kopien, die kein Verweis mehr braucht, werden gelöscht. kinfile fasst in der Ausgabe nur `linked/` an und
  außerhalb der Ausgabe nichts. Ein Original, das weniger als zwei Sekunden vor dem Bauen geschrieben wurde, wird
  beim nächsten Mal erneut kopiert (grobe Zeitstempel). Der Build gibt aus, wie viele Dateien er kopiert, behalten
  und entfernt hat.
- Die Nachbarordner müssen dort vorhanden sein, wo gebaut wird: neben das Archiv an dieselbe relative Stelle kopieren
  oder einhängen, sonst bleiben die Verweise wie geschrieben und führen ins Leere.
- Die **öffentliche Ausgabe kopiert nie** verlinkte Dateien: Verweise nach außerhalb des Archivs und in den
  Recherche-Ordner werden zurückgehalten wie jede Datei, die sie nicht veröffentlicht (der Leck-Test prüft Inhalt,
  Ordner- und Dateinamen einer verlinkten Datei neben dem Archiv und einer im Recherche-Ordner, in HTML, GEDCOM und
  zip). Das öffentliche GEDCOM hält sie genauso zurück (siehe Öffentliche Ausgabe).

## Öffentliche Ausgabe

Alles Öffentliche entsteht aus einer einzigen geschwärzten Kopie des Archivs; HTML, eingebettetes JSON,
GEDCOM und zip folgen denselben Regeln:

- Personen mit `living` ungleich `false` und Personen mit `private: true` werden zu „Lebende Person“ bzw.
  „Private Person“: Verwandtschaft bleibt, Namen, Daten, Texte, Fotos und die Akte entfallen;
- private Ereignisse, Familien und Quellen sowie `<!-- private -->`-Blöcke entfallen;
- Quellen mit `rights.share: false` entfallen samt Dateien; Verweise lauten „nicht öffentliche Quelle“;
- Recherche-Seiten und Seiten mit `private: true` entfallen;
- eine Familie erscheint, wenn mindestens ein Partner sichtbar ist; ihre Ereignisse nur, wenn alle es sind;
- der Stammbaum zeichnet zwei Eltern eines gemeinsamen Kindes ohne Familienakte als Paar unbekannter Art, aber
  nicht, wenn ihre Familie zurückgehalten wird oder beide geschwärzt sind;
- Fotoquellen, die eine geschwärzte Person zeigen, verlieren ihre Dateien;
- volle Namen geschwärzter Personen im Fließtext werden zusätzlich ersetzt, auch in den Angaben der Quellen
  (Titel, Autor, Archiv, Signatur, Zitat); genaue Tagesdaten ihrer Ereignisse im Fließtext (`1940-07-11`,
  `11.07.1940`) werden zu `[…]`;
- einzelne Vornamen, Rufnamen und einwortige Aliasse geschwärzter Personen werden ebenfalls ersetzt (ganze
  Wörter, Groß- und Kleinschreibung zählt, auch `Brittas`/`Jim's`; der Bindestrich bindet, `Klaus-Dieter` bleibt).
  Trägt eine sichtbare Person denselben Namen, bleibt er stehen, weil die Ersetzung sie mit träfe;
  geklärt wird je Erwähnung: Ein Name direkt vor einem Verweis (`Helga [P0071]`) gehört zu diesem Verweis (und
  verschwindet, wenn die Person geschwärzt ist), ein Name neben einem weiteren Namen der sichtbaren Person
  (`Klaus Brunthaler`) meint sie, und das Feld `names` eines Datensatzes (`names: {Klaus: P0049, Helga: P0071}`)
  sagt, wen bloße Erwähnungen dort meinen. `kinfile check` meldet jeden Datensatz mit einer ungeklärten Erwähnung;
- Dateien werden unter neutralen Namen (`files/<ID>/…`) kopiert, Ordnernamen erscheinen nie;
- Verweise, deren Ziel die Ausgabe nicht veröffentlicht, werden zurückgehalten: ein Ziel außerhalb des Archivs, eine
  Markdown-Datei ohne öffentliche Seite, eine Datei, die sie nicht kopiert, ein absoluter Pfad oder eine
  `file:`-URL. Eine einzige Entscheidung gilt für HTML und GEDCOM. Das HTML behält den Linktext und führt ins Leere;
  das GEDCOM, das die Texte als Markdown trägt, behält den Text und schreibt `[nicht öffentlich]` statt des Pfads,
  für Inline-Links und Bilder, Referenzdefinitionen, `href`/`src` in rohem HTML, Quellen-URLs und als Text
  geschriebene Pfade, die mit `./` oder `../` beginnen (auch in Ereignisnotizen und Zitaten; das HTML hält diese
  ebenfalls zurück). Veröffentlichte Ziele zeigen auf ihre Kopie in der öffentlichen Ausgabe. Ein als Text
  geschriebener Pfad ohne `./` oder `../` lässt sich nicht von Fließtext unterscheiden und bleibt stehen.

Ein Test baut das mitgelieferte, frei erfundene Archiv (`testdata/archive`) öffentlich und durchsucht jede
Ausgabedatei samt zip-Inhalt und öffentlichem GEDCOM nach Namen, Geburtsdaten und Texten der lebenden und privaten
Testpersonen sowie nach Ordner- und Dateinamen einer verlinkten Datei neben dem Archiv.

## Grenzen

- Teilen sich eine lebende und eine sichtbare Person einen Vornamen, wird er nicht ersetzt; `kinfile check`
  meldet die Stellen, dann `[P…]`-Verweise oder private Blöcke nutzen. Spitznamen außerhalb von `aka` kennt
  `kinfile` nicht.
- Der Stammbaum zeichnet je Person ein Elternpaar (leiblich, sonst das erste); weitere Eltern stehen in der
  Akte und in der Seitenleiste. Geschwister findet er nur über dieses Paar, das Kind eines Stief- oder sozialen
  Elternteils ist dort kein Geschwister. Partner stehen neben der Person (Ehe ⚭, Partnerschaft ⚯, unbekannte Art
  oder ohne Familienakte ?) in der Reihenfolge, in der die Paare begannen (Verlobungs- oder Heiratsdatum, sonst das
  älteste Kind), abwechselnd rechts und links; einen Partner hinter einem anderen erreicht eine Linie über dem
  näheren Partner. Kinder hängen als Block je Paar unter diesem Paar. Eine Elternverbindung mit
  `status: hypothesis` ist gepunktet, nur auf ihrem eigenen Stück der Linie; der „?“-Knopf erklärt die Zeichen.
- GEDCOM kennt kein „oder“-Datum; `1918/1919` wird als `BET 1918 AND 1919` exportiert.
- Ohne `--full` wird ein geändertes Original nur gefunden, wenn sich Größe oder Änderungszeit geändert haben (siehe
  Prüfungen).
- `build --public` kopiert jedes freigegebene Original in seinen Ordner und liest die Kopien für das Zip noch einmal;
  auf langsamem Speicher ist das der langsamste Schritt eines Builds.

## Lizenz

MIT, siehe [LICENSE](../LICENSE). Die mitgelieferte Grundkarte stammt aus Natural Earth (gemeinfrei). Kontakt: mail@ollornog.de
