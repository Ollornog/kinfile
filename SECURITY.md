# Security Policy

<b>English</b> · <a href="i18n/SECURITY.de.md">Deutsch</a>
<br /><br />

## Reporting a vulnerability

Please report security problems **privately**, not as a public issue.

- Preferred: GitHub's [private vulnerability reporting](https://github.com/Ollornog/kinfile/security/advisories/new)
- Alternatively by e-mail: mail@ollornog.de

Please include what you did, what you expected and what happened instead, plus the version or commit you
tested.

## What you can expect

- **An acknowledgement within 14 days.** This project is maintained by one person in their spare time.
- An assessment of the report and, if confirmed, a fix or a documented mitigation.
- Credit in the release notes, unless you prefer otherwise.

## Supported versions

While the project is below 1.0, only the latest release receives fixes.

## Scope

kinfile works on family archives that hold personal data. Reports about these are especially welcome:

- Data of living or private persons, private passages, private events or locked sources appearing in the public
  edition (`build --public`, `gedcom --public`, the zip).
- Anything the generated site loads from outside, or a way to make it run foreign code.
- A crafted archive that makes kinfile write or read outside the archive or output folder.

<br /><br />
<p align="right"><img src="docs/kinfile.png" alt="kinfile" width="60" height="60"></p>
