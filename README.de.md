# Printix Relay (LPD → Printix Cloud Print)

> **🌐 Language / Sprache:** [English](README.md) | **Deutsch**

![Printix Relay](./printix_relay_header.svg)

**Printix Relay** ermöglicht es, lokale Anwendungen und Systeme (z.B. ERP, Warenwirtschaft, REST-APIs) über das **LPR/LPD-Protokoll** (Port 515) an die **Printix Cloud Print API** anzubinden – ohne direkte API-Integration.

Das Tool stellt einen lokalen LPD-Server bereit und leitet eingehende Druckjobs automatisch an Printix weiter. Ideal für Windows-Umgebungen, in denen "Dummy-Drucker" über LPR konfiguriert werden sollen.

## Download

**➡️ [Aktuelle Version herunterladen (Releases)](https://github.com/pitwch/relay-printix/releases)**

Lade die passende Binary für dein System:

- **Windows**: `printix-relay_vX.Y.Z_windows_amd64.exe`
- **Linux**: `printix-relay_vX.Y.Z_linux_amd64`
- **macOS**: `printix-relay_vX.Y.Z_darwin_arm64` (Apple Silicon) oder `darwin_amd64` (Intel)

## Voraussetzungen

### Printix API Credentials

Du benötigst:

- **Client ID** und **Client Secret** (OAuth2 Client Credentials)
- **Tenant ID**
- **Printer ID** und **Queue ID** (für jeden Zieldrucker)

### Windows: LPR Port Monitor aktivieren

Aktiviere in **Windows Features**:

- **LPR Port Monitor** (Systemsteuerung → Programme → Windows-Features)

> **Hinweis:** "LPD Print Service" ist **nicht** notwendig, da `printix-relay` selbst den LPD-Server bereitstellt.

## Installation & Konfiguration

### 1. Binary platzieren

Lege die heruntergeladene `printix-relay.exe` (Windows) bzw. das Binary in einen Ordner deiner Wahl, z.B.:

```text
C:\Tools\PrintixRelay\printix-relay.exe
```

### 2. Konfigurationsdatei erstellen

Erstelle im **gleichen Ordner** eine Datei `.env` (ohne Anführungszeichen):

Du kannst als Startpunkt die mitgelieferte Beispielkonfiguration verwenden:

```powershell
Copy-Item .env.example .env
```

**Basis-Konfiguration (ein Drucker):**

```ini
PRINTIX_CLIENT_ID=xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx
PRINTIX_CLIENT_SECRET=xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx
PRINTIX_TENANT_ID=xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx
PRINTIX_PRINTER_ID=xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx
PRINTIX_QUEUE_ID=xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx
```

> **Hinweis:** Die `.env` wird zuerst im **aktuellen Verzeichnis**, dann im **EXE-Ordner** gesucht.

### 3. Erweitert: Mehrere Drucker (Queue-Routing)

Mit **einem** Dienst kannst du mehrere Printix-Drucker ansteuern. Das Routing erfolgt über den **LPD-Queue-Namen**.

**Beispiel `.env` mit Multi-Queue:**

```ini
PRINTIX_CLIENT_ID=xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx
PRINTIX_CLIENT_SECRET=xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx
PRINTIX_TENANT_ID=xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx

# Fallback (wenn Queue nicht in Map gefunden)
PRINTIX_PRINTER_ID=default-printer-id
PRINTIX_QUEUE_ID=default-queue-id

# Queue-Mapping (JSON, eine Zeile)
PRINTIX_QUEUE_MAP_JSON={"buchhaltung":{"printer_id":"printer-id-1","queue_id":"queue-id-1","submit":{"color":true,"media_size":"A4"}},"lager":{"printer_id":"printer-id-2","queue_id":"queue-id-2","submit":{"media_size":"A6","copies":2,"duplex":"LONG_EDGE"}}}

# Optional: Globale Submit-Defaults
PRINTIX_SUBMIT_DEFAULT_JSON={"color":false,"duplex":"NONE","page_orientation":"AUTO","copies":1,"media_size":"A4","scaling":"NOSCALE"}
```

**Queue-Normalisierung:**

- Leerzeichen werden getrimmt und zu einem Leerzeichen zusammengezogen
- Alles wird in Kleinbuchstaben umgewandelt
- Beispiel: `" Buchhaltung  "` → `"buchhaltung"`

**Submit-Optionen pro Queue:**

Unter `submit` kannst du beliebige Felder aus der [Printix Submit API](https://printix.github.io/#_submit_example_version_1_1) setzen:

- `color` (boolean)
- `media_size` (z.B. `"A4"`, `"A6"`, `"LETTER"`)
- `duplex` (`"NONE"`, `"LONG_EDGE"`, `"SHORT_EDGE"`)
- `page_orientation` (`"AUTO"`, `"PORTRAIT"`, `"LANDSCAPE"`)
- `copies` (Anzahl)
- `scaling` (`"NOSCALE"`, `"FIT"`, ...)
- und weitere

## Nutzung

### Manueller Start (Test)

> **Wichtig:** Port `515` benötigt **Administrator-Rechte**.

```powershell
# PowerShell als Administrator
cd C:\Tools\PrintixRelay
.\printix-relay.exe
```

**Erwartete Logs beim Start:**

```text
ENV: loaded .env
CFG: tenant_id="..." printer_id="..." queue_id="..."
RELAY: listening on 0.0.0.0:515
Printix Relay aktiv auf Port 515...
```

### Windows-Drucker einrichten (LPR → Printix)

So legst du einen "Dummy-Drucker" an, der über LPR an `printix-relay` sendet:

1. **Systemsteuerung** → **Geräte und Drucker** → **Drucker hinzufügen**
2. **"Der gesuchte Drucker ist nicht aufgeführt"**
3. **"Lokalen Drucker ... hinzufügen"**
4. **"Neuen Port erstellen"** → Typ: **LPR Port**
5. **LPR-Port konfigurieren:**
   - **Server/Adresse:** `127.0.0.1`
   - **Warteschlange:** z.B. `buchhaltung` (muss zu deiner `.env` passen)
6. **Treiber wählen:** z.B. "Generic / MS Publisher Color Printer" oder einen PostScript-Treiber
7. **Druckername:** z.B. "Printix Buchhaltung"

**Für Multi-Queue Setup:**

- Lege **mehrere Drucker** an (z.B. "Printix Buchhaltung", "Printix Lager")
- Verwende jeweils unterschiedliche **Warteschlangen** (`buchhaltung`, `lager`, ...)
- Das Relay routet automatisch zum richtigen Printix-Drucker

## Als Windows-Dienst installieren (Produktivbetrieb)

Für den Dauerbetrieb solltest du `printix-relay` als **Windows Service** einrichten.

### Installation

**PowerShell als Administrator:**

```powershell
New-Service -Name "PrintixRelay" `
  -BinaryPathName "C:\Tools\PrintixRelay\printix-relay.exe" `
  -DisplayName "Printix API Relay" `
  -StartupType Automatic

Start-Service "PrintixRelay"
```

### Service verwalten

```powershell
# Status prüfen
Get-Service "PrintixRelay"

# Stoppen/Starten
Stop-Service "PrintixRelay"
Start-Service "PrintixRelay"
Restart-Service "PrintixRelay"

# Service entfernen
Stop-Service "PrintixRelay"
sc.exe delete "PrintixRelay"
```

### Logs im Service-Modus

Im Service-Modus schreibt das Tool Logs nach:

```text
C:\Tools\PrintixRelay\printix-relay.log
```

(im gleichen Ordner wie die `.exe`)

**Wichtig:** Lege die `.env` im **gleichen Ordner wie die EXE** ab.

## Troubleshooting

### Wizard "hängt" beim LPR-Port anlegen

- Stelle sicher, dass `printix-relay` **bereits läuft** und auf Port `515` lauscht
- Prüfe Logs: `RELAY: listening on 0.0.0.0:515`

### Keine Druckjobs kommen an

- **Logs prüfen:**
  - Bei Verbindung: `LPD: connection from ...`
  - Bei Job: `LPD: job received queue="..." job=... bytes=...`
- **Drucker-Port prüfen:** Muss auf `127.0.0.1:515` zeigen
- **Queue-Name:** Muss zu `.env` passen (beachte Normalisierung: lowercase, trim)

### Port 515 belegt / Permission denied

- **Als Administrator starten** (Port 515 benötigt Admin-Rechte)
- Konflikte prüfen:

  ```powershell
  netstat -ano | findstr ":515"
  ```

### Printix API Fehler

- **Logs analysieren:** Enthalten HTTP-Statuscodes für Token/Submit/Upload
- **Credentials prüfen:** Client ID/Secret korrekt?
- **IDs prüfen:** Tenant/Printer/Queue IDs existieren in Printix?
- **Netzwerk:** Firewall blockiert ausgehende HTTPS-Verbindungen?

### Service startet nicht

- **Event Viewer** prüfen (Windows-Logs → Anwendung)
- `.env` im **gleichen Ordner wie die EXE**?
- Pfad in `BinaryPathName` korrekt?

---

## Für Entwickler: Build from Source

Falls du das Tool selbst bauen möchtest:

```bash
git clone https://github.com/pitwch/relay-printix.git
cd relay-printix
go build
```

Das erzeugt `printix-relay.exe` (Windows) bzw. `printix-relay` (Linux/macOS) im Projektordner.