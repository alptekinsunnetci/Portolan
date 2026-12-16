<p align="center">
  <img src="docs/images/icon.png" width="128" height="128" alt="Portolan-Symbol">
</p>

<h1 align="center">Portolan</h1>

<p align="center"><strong>SFTP · FTP · FTPS · SSH · RDP</strong></p>

<p align="center">
  <a href="https://github.com/alptekinsunnetci/Portolan/releases/latest"><img alt="Neueste Version" src="https://img.shields.io/github/v/release/alptekinsunnetci/Portolan?label=release&color=1f5c9e"></a>
  <a href="https://github.com/alptekinsunnetci/Portolan/actions/workflows/build.yml"><img alt="Build" src="https://github.com/alptekinsunnetci/Portolan/actions/workflows/build.yml/badge.svg?branch=main"></a>
  <img alt="macOS 13 oder neuer" src="https://img.shields.io/badge/macOS-13%2B-0a1836?logo=apple&logoColor=white">
  <img alt="Apple silicon und Intel" src="https://img.shields.io/badge/Apple%20silicon%20%2B%20Intel-universal-2c77c4">
  <a href="LICENSE"><img alt="Lizenz" src="https://img.shields.io/badge/license-Apache%202.0%20%2B%20Commons%20Clause-555555"></a>
</p>

<p align="center">
  <a href="README.md">English</a> · <a href="README.tr.md">Türkçe</a> · <strong>Deutsch</strong> · <a href="README.ru.md">Русский</a> · <a href="README.az.md">Azərbaycanca</a>
</p>

Ein nativer macOS-Client für **SFTP, FTP und FTPS**, mit **SSH-Terminal** und **Remotedesktop (RDP)**. Er hält mehrere Server gleichzeitig geöffnet, jeden mit eigener Übertragungswarteschlange. Außerdem bietet er einen integrierten Editor für Textdateien auf dem Server, eine automatische Ordnersynchronisierung und Ordner, die gespeicherte Verbindungen übersichtlich halten.

Der Name kommt von den Portolankarten, mit denen Seefahrer im Mittelalter ihren Weg von Hafen zu Hafen fanden; von ihnen stammt auch die Kompassrose im Symbol. Früher hieß die App macSFTPClient; siehe [Umstieg von macSFTPClient](#umstieg-von-macsftpclient).

![Hauptfenster](docs/images/main-de.png)

Version **1.3** · macOS 13 Ventura oder neuer · Apple silicon und Intel (Universal-App) · SwiftUI-App mit einem Netzwerkkern in Go, ohne weitere Laufzeitumgebung, die installiert werden müsste

Die Windows-Ausgabe ist [netio.winSftpClient](https://github.com/alptekinsunnetci/winSftpClient).

## Funktionen

- **Protokolle**

  | Protokoll | Standardport | Hinweise |
  | --- | --- | --- |
  | SFTP | 22 | Über SSH. Kennwort oder privater OpenSSH-Schlüssel (mit oder ohne Passphrase). |
  | FTP | 21 | Unverschlüsselt: Kennwort und Dateien werden im Klartext über das Netzwerk übertragen. |
  | FTPS, explizit (AUTH TLS) | 21 | Beginnt unverschlüsselt und wechselt dann zu TLS. |
  | FTPS, implizit | 990 | TLS von Anfang an. |
  | SSH (Terminal) | 22 | Nur ein Terminal, keine Dateiübertragung. Kennwort oder privater OpenSSH-Schlüssel. |
  | Remotedesktop (RDP) | 3389 | Ein Windows-Desktop im Sitzungsfenster. TLS und Authentifizierung auf Netzwerkebene (NLA); Text der Zwischenablage in beide Richtungen. |

- **Mehrere Sitzungen gleichzeitig.** Jede Verbindung ist eine Sitzung in der Seitenleiste, mit eigener Übertragungswarteschlange, eigenen Synchronisierungsregeln und eigenem Protokoll. Derselbe Server kann mehrmals geöffnet sein.
- **Dateimanager mit zwei Bereichen.** Links ist dieser Mac, rechts der Server. Sie können umbenennen, löschen, Ordner erstellen, Pfade kopieren und lokale Elemente im Finder zeigen. Unter SFTP ist außerdem `chmod` möglich. Lokale Elemente, die Sie löschen, kommen in den Papierkorb.
- **Drag & Drop.** Ziehen Sie Dateien aus dem Finder oder aus dem linken Bereich in den Serverbereich, um sie hochzuladen. Ziehen Sie Dateien vom Server in den linken Bereich, um sie herunterzuladen.
- **Übertragungswarteschlange.** Dateien und Ordner hoch- und herunterladen, mit Fortschritt, Geschwindigkeit und Restzeit. Aufträge lassen sich abbrechen oder wiederholen. Bevor etwas überschrieben wird, können Sie überschreiben, überspringen oder nur die Dateien senden, deren Größe abweicht; das ist praktisch, um eine abgebrochene Ordnerübertragung fortzusetzen. Änderungszeiten bleiben erhalten.
- **Remote-Editor.** Jede Textdatei auf dem Server bearbeiten und zurückspeichern: `.php`, `.asp`, `.aspx`, `.py`, `.go`, `.txt`, `.json`, `.xml`, `.conf` und andere. Codierung und Zeilenenden bleiben erhalten. Siehe [Remote-Editor](#remote-editor).
- **Automatische Ordnersynchronisierung.** Änderungen in einem Ordner auf diesem Mac werden an einen Ordner auf dem Server gesendet. Siehe [Automatische Ordnersynchronisierung](#automatische-ordnersynchronisierung).
- **SSH-Terminal.** Ein integriertes Terminal: Öffnen Sie eine SSH-Verbindung, die nur ein Terminal ist, oder öffnen Sie in einer SFTP-Verbindung Terminals über die Schaltfläche **Terminal**, die deren Anmeldung mitbenutzt. Siehe [SSH-Terminal](#ssh-terminal).
- **Remotedesktop.** Verbinden Sie sich per RDP mit Windows-Computern und -Servern. Der Desktop passt sich dem Fenster an, ⌘ wirkt wie Strg, und auf einer Seite kopierter Text lässt sich auf der anderen einsetzen. Siehe [Remotedesktop](#remotedesktop).
- **Ordner für gespeicherte Verbindungen.** Ordnen Sie gespeicherte Verbindungen nach Kunde oder Projekt in Ordner und Unterordner ein, und verschieben Sie sie per Drag & Drop. Siehe [Ordner](#ordner).
- **Updates aus der App.** *Nach Updates suchen…* im Menü „Portolan“ zeigt die Neuerungen und installiert die neue Version, nachdem sie überprüft wurde; Portolan sucht außerdem einmal am Tag von selbst. Siehe [Aktualisieren](#aktualisieren).
- **Automatische Wiederverbindung.** Bricht eine Verbindung ab, versucht die App es nach 2 s erneut und verdoppelt die Wartezeit jedes Mal, bis höchstens 1 min. Nach einem falschen Kennwort oder einem abgelehnten Schlüssel gibt es keinen neuen Versuch.
- **Serverüberprüfung.** SSH-Hostschlüssel und nicht vertrauenswürdige FTPS-Zertifikate werden bei der ersten Verwendung bestätigt. Ändern sie sich später, erscheint eine Warnung, und standardmäßig ist „Ablehnen“ ausgewählt.
- **Kennwörter im Schlüsselbund.** Gespeicherte Kennwörter und Passphrasen liegen im macOS-Schlüsselbund, nie in den Dateien der App. Ein optionales Hauptkennwort verschlüsselt die gesamte Verbindungsliste. Siehe [Sicherheit](#sicherheit).
- **Fünf Sprachen.** Türkçe, English, Deutsch, Русский und Azərbaycanca. Die App folgt Ihrer macOS-Sprache; *Einstellungen > Allgemein > Sprache* ändert sie nur für diese App.

## Screenshots

| Remote-Editor (UTF-8-Datei mit türkischem Text) | Automatische Ordnersynchronisierung |
| --- | --- |
| ![Editor](docs/images/editor.png) | ![Synchronisierung](docs/images/sync.png) |
| **Verbindungseinstellungen** | **Abfrage des Hauptkennworts** |
| ![Verbindung](docs/images/connection.png) | ![Entsperren](docs/images/unlock.png) |
| **Softwareupdate** | **Über Portolan** |
| ![Softwareupdate](docs/images/update.png) | ![Über Portolan](docs/images/about.png) |

**SSH-Terminal**: eine SSH-Verbindung mit ihrem Terminal

![SSH-Terminal](docs/images/terminal.png)

Hauptfenster in anderen Sprachen: [English](docs/images/main-en.png) · [Türkçe](docs/images/main-tr.png) · [Русский](docs/images/main-ru.png) · [Azərbaycanca](docs/images/main-az.png)

## Installation

### Mit Homebrew

```bash
brew install --cask alptekinsunnetci/tap/portolan
```

Homebrew prüft den Download anhand seiner SHA-256-Prüfsumme, und der Cask entfernt das Quarantäne-Attribut. Deshalb startet die App ohne die unten beschriebene Gatekeeper-Warnung. Später:

```bash
brew upgrade --cask portolan                 # aktualisieren
brew uninstall --cask portolan               # entfernen, Einstellungen bleiben
brew uninstall --zap --cask portolan         # auch Verbindungen und Einstellungen löschen
```

Gespeicherte Kennwörter bleiben nach dem Entfernen der App im Schlüsselbund. Löschen Sie sie vorher mit *Einstellungen > Sicherheit > Gespeicherte Kennwörter aus dem Schlüsselbund löschen…*.

### Aus dem Disk-Image (dmg)

1. Laden Sie `Portolan-<Version>.dmg` unter [Releases](https://github.com/alptekinsunnetci/Portolan/releases/latest) herunter, öffnen Sie die Datei, und ziehen Sie **Portolan** in den Ordner **Programme**.
2. Die App ist weder mit einer Apple Developer ID signiert noch notarisiert. Deshalb verweigert macOS den ersten Start einer heruntergeladenen Kopie mit dem Hinweis, dass die App nicht überprüft werden kann. Schließen Sie den Hinweis, ohne die App in den Papierkorb zu legen, und dann:
   - öffnen Sie **Systemeinstellungen > Datenschutz & Sicherheit**, scrollen Sie nach unten zur Meldung über Portolan, klicken Sie auf **Dennoch öffnen**, und bestätigen Sie mit Ihrem Kennwort; oder
   - nur unter macOS 13 und 14: Klicken Sie im Finder bei gedrückter Ctrl-Taste auf die App, wählen Sie **Öffnen** und dann noch einmal **Öffnen**; oder
   - im Terminal: `xattr -dr com.apple.quarantine /Applications/Portolan.app`

   Das ist nur einmal nötig. Eine Kopie, die Sie selbst [kompilieren](#kompilieren), startet ohne diesen Schritt.

### Aktualisieren

Ab Version 1.3 aktualisiert sich Portolan selbst. **Portolan > Nach Updates suchen…** (oder die Schaltfläche in *Einstellungen > Allgemein*) fragt GitHub nach der neuesten Version und zeigt ihre Versionshinweise. **Aktualisieren** dann:

1. lädt das Disk-Image herunter und vergleicht es mit der SHA-256-Prüfsumme, die mit der Version veröffentlicht wurde (`SHA256SUMS.txt`), und mit der, die GitHub beim Hochladen der Datei berechnet hat;
2. kopiert die App aus dem Image und prüft ihre Bundle-ID, ihre Version und ihre Codesignatur;
3. stellt vor dem Beenden die üblichen Fragen (laufende Übertragungen, ungesicherte Dateien), setzt die neue App an die Stelle der alten und öffnet sie wieder.

Kann Ihr Benutzerkonto nicht in den Ordner schreiben, in dem Portolan liegt, fragt macOS nach dem Kennwort eines Administrators. Solange Portolan geöffnet ist, sucht es außerdem einmal am Tag von selbst und zeigt das Fenster, wenn es eine neue Version gibt; *Einstellungen > Allgemein > Automatisch nach Updates suchen* schaltet das ab. GitHub erhält dabei nur Ihre IP-Adresse und die Version von Portolan. Mit Homebrew installiert funktioniert `brew upgrade --cask portolan` wie bisher.

### Umstieg von macSFTPClient

Portolan ist der neue Name von macSFTPClient. Beim ersten Start übernimmt die App, was die alte hinterlassen hat: Verbindungen und Einstellungen (der Ordner `~/Library/Application Support/macSFTPClient` wird nach `…/Portolan` verschoben), die Voreinstellungen und die im Schlüsselbund gespeicherten Kennwörter. Jedes Kennwort wird übernommen, wenn es zum ersten Mal gebraucht wird; macOS fragt dabei eventuell einmal, ob Portolan es verwenden darf. Eine verschlüsselte Verbindungsliste öffnet sich mit demselben Hauptkennwort. Löschen Sie danach die alte macSFTPClient.app: Nach dem Umzug würde sie mit einer leeren Liste starten.

Mit Homebrew entfernen Sie den alten Cask ohne `--zap`, damit die Einstellungen bleiben, und installieren dann den neuen:

```bash
brew uninstall --cask macsftpclient
brew install --cask alptekinsunnetci/tap/portolan
```

## Erste Schritte

1. Klicken Sie auf **Neue Verbindung…** (⌘N). Wählen Sie das Protokoll, und geben Sie dann Server, Benutzer und Kennwort (oder Schlüssel) ein.
2. Doppelklicken Sie in der Seitenleiste auf eine gespeicherte Verbindung (oder drücken Sie ⌘O), um eine Sitzung zu öffnen.
3. Wählen Sie auf einer der beiden Seiten Dateien aus, und klicken Sie auf **Hochladen** oder **Herunterladen**, ziehen Sie sie auf die andere Seite, oder doppelklicken Sie darauf. Ein Doppelklick auf eine Textdatei auf dem Server öffnet sie im Editor.

| Taste | Aktion |
| --- | --- |
| Doppelklick / ⌘↓ | Ordner öffnen oder Auswahl auf die andere Seite übertragen |
| ⌘⌫ | Löschen (lokale Elemente kommen in den Papierkorb) |
| ⌘R | Aktualisieren |
| ⇧⌘. | Ausgeblendete Dateien auf diesem Mac anzeigen |
| ⌘N | Neue Verbindung |
| ⇧⌘N | Neuer Ordner für gespeicherte Verbindungen |
| ⌘O | Ausgewählte gespeicherte Verbindung öffnen |
| ⇧⌘W | Sitzung schließen |
| ⌘T | Neues Terminal für die ausgewählte Sitzung |
| ⌘, | Einstellungen |

## Remote-Editor

Doppelklicken Sie im Serverbereich auf eine Textdatei, oder klicken Sie mit der rechten Maustaste darauf und wählen **Bearbeiten**. Die Datei öffnet sich in einem eigenen Fenster, sodass Sie mehrere Dateien gleichzeitig bearbeiten können.

- **Die Codierung wird erkannt und beibehalten.** Unterstützt werden: UTF-8 (mit oder ohne BOM), UTF-16 LE/BE, Windows-1254 und ISO-8859-9 (Türkisch), Windows-1252, ISO-8859-1, ISO-8859-15 und Mac OS Roman (Westeuropäisch), Windows-1251, KOI8-R und CP866 (Kyrillisch), Windows-1250 und Windows-1257. Dateien, die kein gültiges UTF-8 sind, werden mit der herkömmlichen Codepage der App-Sprache gelesen (Windows-1254 für Türkisch und Aserbaidschanisch, Windows-1251 für Russisch, sonst Windows-1252). Die Datei wird in derselben Codierung gespeichert, sodass `ç ğ ı İ ö ş ü` und alle anderen Zeichen unverändert bleiben.
- **Zeilenenden werden beibehalten.** LF, CRLF und das alte Mac-CR werden unterstützt. Gemischte Zeilenenden werden gemeldet.
- **Menüs „Codierung“ und „Zeilenende“.** Wenn Sie eine andere Codierung wählen, wird die Datei entweder damit neu geöffnet (falls die Codierung falsch erkannt wurde) oder beim Speichern konvertiert, zum Beispiel von Windows-1254 nach UTF-8. Das Menü „Zeilenende“ konvertiert zwischen LF, CRLF und CR.
- **Schutzmaßnahmen.**
  - Gibt es ein Zeichen in der gewählten Codierung nicht (etwa `ə` in Windows-1254), wird das Speichern abgebrochen. Zeile und Spalte werden angezeigt, und das Speichern als UTF-8 wird angeboten.
  - Wurde die Datei auf dem Server geändert, nachdem Sie sie geöffnet haben, werden Sie vor dem Überschreiben gefragt.
  - Lässt sich eine Datei nicht Byte für Byte decodieren und wieder codieren, warnt der Editor.
  - Binärdateien und Dateien über 10 MB werden nicht geöffnet.
  - Wenn Sie ein Fenster schließen oder die App beenden, während es ungesicherte Änderungen gibt, wird zuerst nachgefragt.
- **Speichern an Ort und Stelle.** Die Datei wird direkt überschrieben, sodass Berechtigungen und Besitzer auf dem Server gleich bleiben. Schlägt das Speichern fehl, bleibt Ihr Text im Fenster, und Sie können es erneut versuchen.
- **Reiner Text.** Intelligente Anführungszeichen, intelligente Gedankenstriche, Textersetzung und Rechtschreibkorrektur sind ausgeschaltet, sodass Code genau so gespeichert wird, wie er eingegeben wurde.
- **Tastenkombinationen.** ⌘S Speichern · ⌘F Suchen · ⌥⌘F Suchen und Ersetzen · ⌘G Weitersuchen · ⌘Z Widerrufen.

## Automatische Ordnersynchronisierung

Öffnen Sie in einer Sitzung unten den Tab **Synchronisierung**, und klicken Sie auf **Regel hinzufügen…**.

- **Lokaler Ordner**: der Ordner, der überwacht wird.
- **Serverordner**: das Ziel der Änderungen. Er wird erstellt, falls er fehlt.
- **Vollständige Spiegelung** (optional): Lokal gelöschte oder umbenannte Elemente werden auch auf dem Server gelöscht oder umbenannt.
- **Ausschlüsse**: Namensmuster, durch `;` getrennt, zum Beispiel `*.tmp; .git; node_modules`. Passt ein Ordner, wird sein gesamter Inhalt übersprungen. `.DS_Store` und gängige temporäre Dateien werden standardmäßig übersprungen.
- **Beim Öffnen dieser Verbindung automatisch starten**: Die Regel startet, sobald die Verbindung geöffnet wird.

Beim Start vergleicht eine Regel zuerst die beiden Ordner und sendet, was auf dem Server fehlt oder abweicht. Danach überwacht sie den lokalen Ordner, indem sie ihn etwa einmal pro Sekunde scannt; sehr große Ordner werden seltener gescannt, mindestens aber alle 30 Sekunden. Eine Änderung wird etwa eine Sekunde, nachdem sie bemerkt wurde, gesendet. Eine Datei, die sich ständig ändert, wird mindestens alle 10 Sekunden gesendet.

- Die Synchronisierung erfolgt **in eine Richtung**, von diesem Mac zum Server.
- Ohne vollständige Spiegelung wird auf dem Server nie etwas gelöscht.
- Bricht die Verbindung ab, werden die Änderungen gesammelt. Nach dem erneuten Verbinden werden die Ordner noch einmal verglichen, sodass nichts verloren geht. **Jetzt synchronisieren** vergleicht sie bei Bedarf.
- Ist der lokale Ordner scheinbar leer, der Serverordner aber nicht, wird nichts gelöscht. Das schützt den Server, wenn zum Beispiel ein externes Laufwerk ausgeworfen wurde. Eine vollständige Spiegelung kann nicht auf `/` oder den Basisordner zielen.

## SSH-Terminal

- **Zwei Wege.** Eine Verbindung vom Typ *SSH — Terminal (Befehlszeile)* zeigt gleich nach dem Verbinden ein Terminal statt der Dateibereiche. Bei einer SFTP-Verbindung öffnet die Schaltfläche **Terminal** in der Symbolleiste (oder *Ablage > Neues Terminal*, ⌘T) ein Terminalfenster über dieselbe SSH-Verbindung, ohne erneute Anmeldung. Eine SSH-Verbindung kann mehrere Terminals als Tabs haben.
- **Das Terminal** ist [SwiftTerm](https://github.com/migueldeicaza/SwiftTerm), ein xterm-kompatibles Terminal: Farben, UTF-8-Text, Auswahl mit der Maus, 10.000 Zeilen Verlauf und Vollbildprogramme wie `nano`, `vim` und `htop`. Der Server erfährt jede neue Fenstergröße. Die Wahltaste tippt auf türkischen und deutschen Tastaturen Zeichen wie `@`, `[`, `|`, `{` und `}`; sie dient nicht als Meta-Taste.
- **Wenn die Shell endet**, nennt das Terminal den Grund: `exit`, den Exit-Code oder eine getrennte Verbindung. Die Return-Taste (oder **Shell neu starten**) öffnet eine neue Shell. Nach einem Verbindungsabbruch startet das Terminal einer SSH-Verbindung eine neue Shell, sobald die Sitzung wieder verbunden ist; das Terminalfenster einer SFTP-Verbindung bietet **Erneut verbinden** an.
- **Schließen.** Wird ein Terminalfenster oder -tab geschlossen, endet seine Shell. Wird die Sitzung geschlossen, schließen sich nach einer Rückfrage auch ihre Terminals.

## Remotedesktop

1. Klicken Sie auf **Neue Verbindung…**, wählen Sie **RDP — Windows-Remotedesktop**, und geben Sie Namen oder Adresse des Computers, Benutzer und Kennwort ein. Für ein Domänenkonto schreiben Sie den Benutzer als `DOMÄNE\benutzer`.
2. Optionale Einstellungen:
   - **Bildschirmauflösung**: *Fenstergröße* (die Größe des Fensters beim Verbinden; Standard) oder eine feste Größe wie 1920 × 1080.
   - **Tastaturlayout (Windows)**: standardmäßig dasselbe wie die aktuelle Eingabequelle des Mac. Tasten werden nach ihrer Position gesendet, und Windows macht daraus Zeichen; das Layout in Windows sollte deshalb zu dem passen, mit dem Sie tippen.
   - **Schnelle Grafik**: 16-Bit-Farbe und klassische Bitmaps für langsame Verbindungen. Ohne diese Option kommt das Bild in voller Farbe über die RDP-8-Grafikpipeline (RemoteFX).
3. Beim ersten Mal wird das Zertifikat des Computers wie bei FTPS zur Bestätigung angezeigt; Windows-Computer haben meist ein selbstsigniertes.

![Einstellungen einer Remotedesktopverbindung](docs/images/connection-rdp.png)

In der Sitzung:

- Der Desktop wird an das Fenster angepasst. Wenn Sie die Fenstergröße geändert haben, verbindet **An Fenster anpassen** neu mit der neuen Größe; Windows behält Ihre Sitzung und die offenen Programme.
- ⌘ wirkt wie Strg: ⌘C, ⌘V, ⌘X, ⌘A, ⌘Z, ⌘S usw. tun, was Strg in Windows tut. ⌘ allein öffnet das Startmenü. ⌘Q, ⌘H und ⌘, bleiben beim Mac. Die Leiste über dem Desktop hat die Schaltflächen **Startmenü** und **Ctrl+Alt+Del**.
- Auf dem Mac kopierter Text lässt sich in Windows einsetzen und umgekehrt.
- Bricht die Verbindung ab, verbindet die App wie bei den anderen Protokollen neu. Hat Windows die Sitzung beendet (abgemeldet, ein anderer Benutzer hat sich angemeldet, Leerlaufzeit überschritten), wird der Grund angezeigt und nicht neu verbunden.

## Ordner

Gespeicherte Verbindungen lassen sich in Ordner einordnen, Ordner in Unterordner: nach Kunde, Projekt oder Umgebung.

- Neuer Ordner: ⇧⌘N, die Ordner-Schaltfläche neben *Gespeicherte Verbindungen* in der Seitenleiste oder *Neuer Ordner…* in den Verbindungseinstellungen.
- Ziehen Sie Verbindungen und Ordner auf einen Ordner, um sie dorthin zu verschieben, oder auf *Gespeicherte Verbindungen* für die oberste Ebene. Per Rechtsklick geht es auch mit **In Ordner verschieben**, auch für mehrere ausgewählte Verbindungen.
- Per Rechtsklick auf einen Ordner können Sie ihn umbenennen, löschen oder darin einen Unterordner oder eine neue Verbindung anlegen. Das Löschen eines Ordners löscht keine Verbindung: Sein Inhalt rückt eine Ebene nach oben.
- Das Suchfeld findet Verbindungen in allen Ordnern. Zugeklappte Ordner bleiben beim nächsten Start zugeklappt.
- Mit einem Hauptkennwort werden auch die Ordnernamen zusammen mit der übrigen Liste verschlüsselt.

## Sicherheit

Die Einstellungen liegen in `~/Library/Application Support/Portolan` (*Einstellungen > Allgemein*).

| Was | Wie es geschützt ist |
| --- | --- |
| Der Ordner | Nur Ihr macOS-Benutzerkonto kann ihn öffnen (Modus `0700`; Dateien `0600`). |
| Gespeicherte Kennwörter und Passphrasen | Im **macOS-Schlüsselbund** aufbewahrt (Dienst `net.sunnetci.Portolan`), nie in den Dateien der App. Sie werden nur gespeichert, wenn Sie das Kontrollkästchen aktivieren; andernfalls werden Sie jedes Mal gefragt, und nichts wird gespeichert. |
| Verbindungsliste (`sessions.json`) mit Servern, Benutzern und Ordnern | Standardmäßig lesbares JSON. Mit einem **Hauptkennwort** (*Einstellungen > Sicherheit*) wird die gesamte Datei mit **AES-256-GCM** verschlüsselt; den Schlüssel leitet **Argon2id** aus dem Kennwort ab. Die App fragt bei jedem Start nach dem Kennwort. |
| Vertrauenswürdige SSH-Schlüssel und FTPS-Zertifikate (`known_hosts`, `known_certs`) | Hostnamen werden **als Hash** gespeichert, wie es OpenSSH mit `HashKnownHosts` tut. |

*Einstellungen > Sicherheit > Gespeicherte Kennwörter aus dem Schlüsselbund löschen…* entfernt alle gespeicherten Kennwörter in einem Schritt.

Verbleibende Risiken: Schadsoftware, die unter Ihrem eigenen Benutzerkonto läuft, kann möglicherweise lesen, was Sie lesen können, oder Ihre Tastatureingaben aufzeichnen. Einfaches FTP sendet das Kennwort unverschlüsselt; verwenden Sie besser SFTP oder FTPS. Ein vergessenes Hauptkennwort lässt sich nicht wiederherstellen. Die App kann die verschlüsselte Datei beiseitelegen und mit einer leeren Liste starten.

## Kompilieren

Erfordert macOS 13 oder neuer, Xcode 16 oder neuer (oder dessen Command Line Tools: `xcode-select --install`) und Go 1.26 oder neuer. Der erste Build lädt das Paket SwiftTerm mit dem Swift Package Manager herunter.

```sh
bash scripts/build.sh              # build/Portolan.app und build/Portolan-<Version>.dmg
bash scripts/build.sh --universal  # Apple silicon + Intel
bash scripts/run-dev.sh            # Debug-Build, aus dem Terminal gestartet, damit sein Protokoll sichtbar ist
```

Das Skript kompiliert den Go-Kern als statische Bibliothek (`libmsccore.a`), erzeugt die Übersetzungen, kompiliert das Swift-Paket in `app/`, stellt das App-Bundle zusammen, signiert es ad hoc und erstellt das Disk-Image. `bash scripts/build.sh --help` listet die Optionen auf. GitHub Actions erstellt bei jedem Push das universelle Disk-Image (`.github/workflows/build.yml`).

Die Go-Tests starten echte SSH/SFTP- und FTP/FTPS-Server im selben Prozess. Sie laufen auf jeder Plattform:

```sh
go test ./...
```

Die Remotedesktop-Tests können sich auch mit einem echten Windows-Computer verbinden: Setzen Sie `RDP_LIVE_ADDR` (zum Beispiel `192.168.1.10:3389`), `RDP_LIVE_USER` und `RDP_LIVE_PASSWORD`. Ohne sie werden diese Tests übersprungen.

Um die App ohne Server auszuprobieren, starten Sie den Demo-Server. Verbinden Sie sich dann mit `127.0.0.1`, Port `2222`, Benutzer `demo`, Kennwort `demo`:

```sh
go run ./tools/demoserver -root /tmp/demo -local ~/Sites -populate
```

Der Demo-Server beantwortet auch Terminals, mit einer kleinen simulierten Shell (`help` listet ihre Befehle auf).

### Projektstruktur

```text
app/                       SwiftUI-App (Swift-Paket)
  Sources/Portolan/        Fenster und Ansichten, Terminal, Remotedesktop-Ansicht, Editor, Schlüsselbund, Client des Kerns
  Sources/CCore/           C-Header des Go-Kerns
core/bridge/               JSON-API zwischen App und Kern (api.go ist der Vertrag)
core/cbridge/              C-Einstiegspunkte, kompiliert als libmsccore.a
core/remote/               SFTP-/FTP-/FTPS-Dateisysteme, SSH-Shell, RDP-Sitzung, Prüfung von Hostschlüsseln und Zertifikaten
core/rdp/                  RDP-Clientprotokoll (TLS, NLA, Bitmaps, RemoteFX-Grafikpipeline, Zwischenablage)
core/transfer/             Übertragungsaufträge und Warteschlange
core/syncer/               automatische Ordnersynchronisierung
core/textenc/              Codierungen und Zeilenenden für den Editor
core/config/               gespeicherte Verbindungen, ihre Ordner und Hauptkennwort
core/i18n/                 Übersetzungen der Meldungen des Kerns
core/update/               findet, lädt, prüft und installiert neue Versionen der App
resources/                 Info.plist, App-Symbol, Übersetzungen der App (i18n/*.json)
scripts/                   build.sh, run-dev.sh
tools/                     genstrings (Übersetzungen), mkicns (Symbol), notices (Lizenzen von Drittanbietern), demoserver
docs/                      Architekturnotizen, Screenshots
```

Wie die Teile zusammenspielen, beschreibt [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md).

### Übersetzungen

Der türkische Text ist der Schlüssel der Meldung, wie bei gettext.

- **App-Texte** (Swift, `L("…")`) werden in `resources/i18n/<Sprache>.json` übersetzt. `go run ./tools/genstrings missing -lang de` listet die fehlenden deutschen Texte als JSON auf; `go run ./tools/genstrings check` prüft jede Sprache auf fehlende oder unbenutzte Einträge und auf abweichende Platzhalter `%@`/`%ld`. Der Build führt dieselbe Prüfung aus.
- **Meldungen des Kerns** (Go) werden in `core/i18n/catalog_<Sprache>.go` übersetzt; `go test ./core/i18n` prüft sie.

## Einschränkungen

- PuTTY-Schlüssel (`.ppk`) werden nicht direkt gelesen. Konvertieren Sie sie in PuTTYgen mit *Conversions > Export OpenSSH key*.
- Unter FTP und FTPS können Berechtigungen weder geändert noch angezeigt werden.
- FTP verwendet nur den passiven Modus. Datenverbindungen gehen an die Adresse, mit der Sie sich verbunden haben, nicht an die vom Server angekündigte; das vermeidet NAT-Probleme.
- Die Synchronisierung erkennt Änderungen, indem sie den Ordner scannt. Bei sehr großen Ordnern kann es daher bis zu 30 Sekunden dauern, bis eine Änderung bemerkt wird.
- Remotedesktop bietet keinen Ton, keine freigegebenen Laufwerke oder Drucker, keine mehreren Monitore und kein RD-Gateway, und der Mauszeiger übernimmt nicht die Form des Windows-Zeigers. NLA verwendet nur NTLM; Domänen, die NTLM abschalten, lehnen die Anmeldung ab. Server, die nur die alte RDP-Sicherheit ohne TLS anbieten, werden nicht unterstützt.
- Die App ist nicht notarisiert und nicht im Mac App Store erhältlich; siehe [Installation](#installation).

## Lizenz

Portolan steht unter der [Apache License 2.0 mit der Commons Clause](LICENSE).

- Sie dürfen das Programm kostenlos nutzen, kopieren und ändern, auch innerhalb eines Unternehmens.
- Das Recht zum Verkauf ist nicht enthalten. Wer die Software selbst oder ein kostenpflichtiges Produkt bzw. eine kostenpflichtige Dienstleistung verkaufen möchte, deren Wert ganz oder überwiegend auf ihr beruht (einschließlich bezahltem Hosting oder Support), benötigt eine gesonderte Genehmigung des Autors. Kontakt: <https://alptekin.sunnetci.net>

Verbindlich ist der Lizenztext; diese Zusammenfassung dient nur der Orientierung. Vom Programm verwendete Bibliotheken Dritter unterliegen ihren eigenen Lizenzen.

Ihre Lizenztexte liegen der App bei: unter **Portolan > Über Portolan > Lizenzen**, neben der Lizenz von Portolan selbst, und in `Portolan.app/Contents/Resources/Acknowledgements.txt`.

---

© 2026 Alptekin Sünnetci · <https://alptekin.sunnetci.net>
