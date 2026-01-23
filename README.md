# Printix Relay (LPD → Printix Cloud Print)

![Printix Relay](./printix_relay_header.svg)

`printix-relay` stellt unter Windows einen lokalen **LPD/LPR-Endpunkt** bereit (Port `515`) und leitet eingehende Druckaufträge an die **Printix Cloud Print API** weiter.

Damit kannst du z.B. einen "Dummy-Drucker" in Windows anlegen, der LPR an `127.0.0.1` sendet, während `printix-relay` den Job in Printix als Cloud-Print-Job anlegt.

Vor allem wenn API oder Rest-API auf dem Server einen Printix - Drucker ansteuern sollen, kann dieses Tool sehr hilfreich sein.

## Was das Tool macht

- Nimmt Druckjobs über **LPD/LPR** entgegen (RFC1179-Teilmenge).
- Antwortet auch auf **Queue-Status Requests**, damit der Windows-"LPR Port Monitor" beim Einrichten nicht hängt.
- Authentifiziert gegen Printix mit **OAuth2 Client Credentials**.
- Nutzt den Printix-Workflow **Submit → Upload → CompleteUpload**

## Voraussetzungen

- `printix-relay.exe` herunterladen (siehe [Releases](https://github.com/pitwch/relay-printix/releases))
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

### Mehrere Printix-Drucker (Routing per LPD-Queue)

Du kannst mit einem einzigen Dienst mehrere Printix Printer/Queues ansteuern. Dazu wird die im LPR-Port angegebene **Warteschlange** (`Queue`) verwendet.

Die Queue wird normalisiert:

- Leerzeichen am Anfang/Ende werden entfernt.
- Alles wird in Kleinbuchstaben umgewandelt.
- Mehrere Whitespaces werden zu einem Leerzeichen zusammengezogen.

Konfiguration über JSON in ENV (eine Zeile):

```ini
# Default-Submit-Optionen (optional). Werte werden pro Queue überschrieben.
PRINTIX_SUBMIT_DEFAULT_JSON={"color":false,"duplex":"NONE","page_orientation":"AUTO","copies":1,"media_size":"A4","scaling":"NOSCALE"}

# Queue -> Printer/Queue + optionale Submit-Overrides
PRINTIX_QUEUE_MAP_JSON={"buchhaltung":{"printer_id":"<PRINTER_ID_1>","queue_id":"<QUEUE_ID_1>","submit":{"color":true}},"lager":{"printer_id":"<PRINTER_ID_2>","queue_id":"<QUEUE_ID_2>","submit":{"media_size":"A6","copies":2}}}
```

Hinweise:

- Wenn `PRINTIX_QUEUE_MAP_JSON` nicht gesetzt ist (oder die Queue nicht gefunden wird), wird der Default `PRINTIX_PRINTER_ID`/`PRINTIX_QUEUE_ID` verwendet.
- Unter `submit` kannst du die Request-Body Felder von Printix `submit` setzen (z.B. `color`, `media_size`, `duplex`, `page_orientation`, `copies`, `scaling`, ...).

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
5. Warteschlange: z.B. `buchhaltung` oder `lager` (frei wählbar; muss zu `PRINTIX_QUEUE_MAP_JSON` passen)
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
  