# Meldungen: Familienarchiv Brömmel (Testdaten)

Erzeugt von `kinfile check`. Nicht von Hand ändern; die Dateien korrigieren und neu prüfen.

**Zusammenfassung:** ❌ Fehler: 3 · ⚠️ Beleg fehlt: 8 · ℹ️ Hinweis: 12

## ❌ Fehler (3)

### Personen

#### [P0008 Sturmfels, Wiebke](<personen/P0008_sturmfels-wiebke_1972-/index.md>)

- ❌ Ungültiger Wert "maybe" für parents.status (erlaubt: confirmed, probable, reported, hypothesis, uncertain)
- ❌ Unbekannter Verweis Q0099 in parents P0006

#### [P0009 Brömmel, Ottilie](<personen/P0009_broemmel-ottilie_1908-x/index.md>)

- ❌ Unbekannter Verweis P0099 im Text (Zeile 21)

## ⚠️ Beleg fehlt (8)

### Personen

#### [P0005 Brömmel, Klaus-Dieter](<personen/P0005_broemmel-klaus-dieter_1940-2010/index.md>)

- ⚠️ Elternbeziehung zu Heinrich Brömmel (P0003) ohne Quelle
- ⚠️ Elternbeziehung zu Gertrud Zinnober (P0004) ohne Quelle

#### [P0007 Brömmel, Jasper](<personen/P0007_broemmel-jasper_1968-/index.md>)

- ⚠️ Elternbeziehung zu Klaus-Dieter Brömmel (P0005) ohne Quelle
- ⚠️ Elternbeziehung zu Hannelore Morgenroth (P0006) ohne Quelle

#### [P0009 Brömmel, Ottilie](<personen/P0009_broemmel-ottilie_1908-x/index.md>)

- ⚠️ Elternbeziehung zu Friedrich Wilhelm Brömmel (P0001) ohne Quelle
- ⚠️ Elternbeziehung zu Auguste Quastenberg (P0002) ohne Quelle
- ⚠️ Taufe 20.09.1908 ohne Quelle
- ⚠️ Pflichtereignis fehlt: Tod

## ℹ️ Hinweis (12)

### Personen

#### [P0001 Brömmel, Friedrich Wilhelm](<personen/P0001_broemmel-friedrich-wilhelm_1880-1950/index.md>)

- ℹ️ Verweis auf einen Ordner wird nicht in die interne Ausgabe kopiert: ../../../nachbarordner/briefe/

#### [P0002 Quastenberg, Auguste](<personen/P0002_quastenberg-auguste_1885-x/index.md>)

- ℹ️ Verbotenes Zeichen U+2013 in Zeile 22

#### [P0004 Zinnober, Gertrud](<personen/P0004_zinnober-gertrud_1910-1999/index.md>)

- ℹ️ Name "P0004_zinnober-gertrud_1910-1999", erwartet "P0004_zinnober-gertrud_1910-1990" (kinfile fix-names)

#### [P0010 Trautwein, Emil](<personen/P0010_trautwein-emil_1890-1944/index.md>)

- ℹ️ Person ohne Eltern, Partner und Kinder

### Quellen

#### [Q0001 Geburtsregister Kleinweiler Nr. 17/1906 (Heinrich Brömmel)](<quellen/Q0001_1906_geburtsregister-kleinweiler-17/index.md>)

- ℹ️ Nennt P0001 unter people, aber kein Ereignis dieser Person zitiert die Quelle
- ℹ️ Nennt P0002 unter people, aber kein Ereignis dieser Person zitiert die Quelle

#### [Q0003 Stammbuch der Familie Brömmel](<quellen/Q0003_1950_stammbuch-broemmel/index.md>)

- ℹ️ Originale nicht versiegelt (keine SHA256SUMS; kinfile seal)

#### [Q0004 Turnverein Kleinweiler 1912 GESPERRTE-QUELLE-TITEL](<quellen/Q0004_1912_turnverein-foto/index.md>)

- ℹ️ Nennt P0001 unter people, aber kein Ereignis dieser Person zitiert die Quelle

#### [Q0005 Verlobungsfoto 1994](<quellen/Q0005_1994_hochzeitsfoto/index.md>)

- ℹ️ Nennt P0005 unter people, aber kein Ereignis dieser Person zitiert die Quelle

#### [Q0007 Sammlung von Sterbeanzeigen](<quellen/Q0007_x_sterbeanzeigen-sammlung/index.md>)

- ℹ️ Quelle hat weder Dateien noch URLs

### Sonstiges

#### [kinfile.yaml](<kinfile.yaml>)

- ℹ️ Ort "Oberheide" (2 Ereignisse) hat keine Koordinaten unter places: in kinfile.yaml und wird nicht auf der Karte gezeichnet

#### [kontext/orte.md](<kontext/orte.md>)

- ℹ️ Verweis auf einen Ordner wird nicht in die interne Ausgabe kopiert: ../recherche/
