# Printix Relay (LPD → Printix Cloud Print)

![Printix Relay](./printix_relay_header.svg)

`printix-relay` stellt unter Windows einen lokalen **LPD/LPR-Endpunkt** bereit (Port `515`) und leitet eingehende Druckaufträge an die **Printix Cloud Print API** weiter.

Damit kannst du z.B. einen "Dummy-Drucker" in Windows anlegen, der LPR an `127.0.0.1` sendet, während `printix-relay` den Job in Printix als Cloud-Print-Job anlegt.

## Was das Tool macht

- Nimmt Druckjobs über **LPD/LPR** entgegen (RFC1179-Teilmenge).
- Antwortet auch auf **Queue-Status Requests**, damit der Windows-"LPR Port Monitor" beim Einrichten nicht hängt.
- Authentifiziert gegen Printix mit **OAuth2 Client Credentials**.
- Nutzt den Printix-Workflow **Submit → Upload → CompleteUpload**:
  - `POST /cloudprint/.../submit` (Version `1.1`)
  - Upload des Dokuments via `PUT` zu `uploadLinks[0].url`
  - `POST` auf den `uploadCompleted` Link

## Voraussetzungen

- Windows 10/11
- Go (zum Bauen), oder nur die fertige `printix-relay.exe`
- Printix **Cloud Print API Credentials** (Client ID + Client Secret)
- Printix IDs:
  - Tenant ID
  - Printer ID
  - Queue ID

### Windows Features

Aktiviere in Windows Features:

- **LPR Port Monitor**

(ggf. auch: "LPD Print Service" ist normalerweise nicht notwendig, da `printix-relay` selbst den Server bereitstellt.)

## Konfiguration

Die Konfiguration erfolgt über eine `.env` Datei.

Wichtig:

- Die `.env` wird zuerst aus dem **aktuellen Working Directory** geladen.
- Falls nicht gefunden, wird aus dem **Ordner der EXE** geladen.

Lege eine Datei `.env` an (ohne Anführungszeichen):

```ini
PRINTIX_CLIENT_ID=xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx
PRINTIX_CLIENT_SECRET=xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx
PRINTIX_TENANT_ID=xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx
PRINTIX_PRINTER_ID=xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx
PRINTIX_QUEUE_ID=xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx
```

## Build

```powershell
go build
```

Das erzeugt eine `printix-relay.exe` im Projektordner.

## Start (manuell)

> Hinweis: Port `515` kann Admin-Rechte benötigen.

```powershell
# aus dem Ordner, wo auch die .env liegt
.\printix-relay.exe
```

Beim Start sollten Logs erscheinen wie:

- `ENV: loaded .env`
- `CFG: tenant_id=...`
- `Printix Relay aktiv auf Port 515...`

## Windows "Dummy" Drucker anlegen (LPR → 127.0.0.1)

1. "Drucker hinzufügen"
2. "Lokaler Drucker"
3. "Neuer Port" → "LPR Port"
4. Server/Adresse: `127.0.0.1`
5. Warteschlange: `printix_queue` (frei wählbar; muss nur konsistent sein)
6. Treiber: z.B. ein generischer PostScript/PCL Treiber (oder wie gewünscht)

## Als Windows Dienst installieren

Du kannst den Relay als Windows Service installieren.

### Installation per PowerShell

Passe den Pfad zur EXE an:

```powershell
New-Service -Name "PrintixRelay" -BinaryPathName "C:\Pfad\zu\print-relay.exe" -DisplayName "Printix API Relay" -StartupType Automatic
Start-Service "PrintixRelay"
```

Service verwalten:

```powershell
Stop-Service "PrintixRelay"
Start-Service "PrintixRelay"

# Service entfernen
Stop-Service "PrintixRelay"
sc.exe delete "PrintixRelay"
```

Logs im Service-Modus:

- Das Programm schreibt Logs nach `printix-relay.log` im selben Ordner wie die EXE.

Wichtig für die `.env`:

- Lege `.env` im selben Ordner wie die EXE ab (empfohlen).
- Alternativ kann `.env` auch im Working Directory des Services liegen.

## Troubleshooting

- **Wizard "hängt" beim LPR Port anlegen**
  - Stelle sicher, dass `printix-relay` bereits läuft und auf `:515` lauscht.
  - Das Tool beantwortet Status-Requests; falls es trotzdem hängt, Logs posten.

- **Keine Jobs sichtbar**
  - In den Logs muss mindestens `LPD: connection from ...` erscheinen.
  - Bei einem echten Druckjob: `LPD: job received ... bytes=...`

- **Port 515 belegt / permission denied**
  - Als Administrator starten.
  - Prüfe Konflikte: `netstat -ano | findstr ":515"`

- **Printix API Fehler**
  - Logs enthalten Statuscodes für Token/Submit/Upload/CompleteUpload.
  - Prüfe Tenant/Printer/Queue IDs.

## CI / Releases (GitHub Actions)

Dieses Repo enthält GitHub Actions Workflows für:

- **CI**: bei Push/PR wird `go test ./...` und `go build` ausgeführt.
- **SemVer Releases**: über `release-please` werden Versionen automatisch aus Commit-Messages erzeugt.
- **Release Assets**: bei einem GitHub Release baut `goreleaser` die Windows-Binaries und hängt sie als Download an den Release.

### Conventional Commits

Für automatische Versionierung sollten Commits dem Conventional-Commits-Format folgen, z.B.:

- `feat: add xyz` → Minor
- `fix: handle abc` → Patch
- `feat!: breaking change` → Major

Die fertigen Downloads findest du unter **GitHub → Releases**.

## Sicherheit

- **Client Secret niemals commiten**. `.env` sollte in `.gitignore` stehen.
- Wenn ein Secret versehentlich im Repo gelandet ist: **rotieren/revoken**.
