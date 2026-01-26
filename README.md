# Printix Relay (LPD → Printix Cloud Print)

> **🌐 Language / Sprache:** **English** | [Deutsch](README.de.md)

![Printix Relay](./printix_relay_header.svg)

**Printix Relay** enables local applications and systems (e.g., ERP, warehouse management, REST APIs) to connect to the **Printix Cloud Print API** via the **LPR/LPD protocol** (port 515) – without direct API integration.

The tool provides a local LPD server and automatically forwards incoming print jobs to Printix. Ideal for Windows environments where "dummy printers" need to be configured via LPR.

## Download

**➡️ [Download Latest Release](https://github.com/pitwch/relay-printix/releases)**

Download the appropriate binary for your system:

- **Windows**: `printix-relay_vX.Y.Z_windows_amd64.exe`
- **Linux**: `printix-relay_vX.Y.Z_linux_amd64`
- **macOS**: `printix-relay_vX.Y.Z_darwin_arm64` (Apple Silicon) or `darwin_amd64` (Intel)

## Prerequisites

### Printix API Credentials

You need:

- **Client ID** and **Client Secret** (OAuth2 Client Credentials)
- **Tenant ID**
- **Printer ID** and **Queue ID** (for each target printer)

### Windows: Enable LPR Port Monitor

Enable in **Windows Features**:

- **LPR Port Monitor** (Control Panel → Programs → Windows Features)

> **Note:** "LPD Print Service" is **not** required, as `printix-relay` provides the LPD server itself.

## Installation & Configuration

### 1. Place Binary

Place the downloaded `printix-relay.exe` (Windows) or binary in a folder of your choice, e.g.:

```text
C:\Tools\PrintixRelay\printix-relay.exe
```

### 2. Create Configuration File

Create a `.env` file in the **same folder** (without quotes):

You can start from the provided sample config:

```powershell
Copy-Item .env.example .env
```

**Basic Configuration (single printer):**

```ini
PRINTIX_CLIENT_ID=xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx
PRINTIX_CLIENT_SECRET=xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx
PRINTIX_TENANT_ID=xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx
PRINTIX_PRINTER_ID=xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx
PRINTIX_QUEUE_ID=xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx
```

> **Note:** The `.env` is searched first in the **current directory**, then in the **EXE folder**.

### 3. Advanced: Multiple Printers (Queue Routing)

With **one** service, you can target multiple Printix printers. Routing is based on the **LPD queue name**.

**Example `.env` with multi-queue:**

```ini
PRINTIX_CLIENT_ID=xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx
PRINTIX_CLIENT_SECRET=xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx
PRINTIX_TENANT_ID=xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx

# Fallback (if queue not found in map)
PRINTIX_PRINTER_ID=default-printer-id
PRINTIX_QUEUE_ID=default-queue-id

# Queue mapping (JSON, single line)
PRINTIX_QUEUE_MAP_JSON={"accounting":{"printer_id":"printer-id-1","queue_id":"queue-id-1","submit":{"color":true,"media_size":"A4"}},"warehouse":{"printer_id":"printer-id-2","queue_id":"queue-id-2","submit":{"media_size":"A6","copies":2,"duplex":"LONG_EDGE"}}}

# Optional: Global submit defaults
PRINTIX_SUBMIT_DEFAULT_JSON={"color":false,"duplex":"NONE","page_orientation":"AUTO","copies":1,"media_size":"A4","scaling":"NOSCALE"}
```

**Queue Normalization:**

- Whitespace is trimmed and collapsed to single spaces
- Everything is converted to lowercase
- Example: `" Accounting  "` → `"accounting"`

**Submit Options per Queue:**

Under `submit`, you can set any fields from the [Printix Submit API](https://printix.github.io/#_submit_example_version_1_1):

- `color` (boolean)
- `media_size` (e.g., `"A4"`, `"A6"`, `"LETTER"`)
- `duplex` (`"NONE"`, `"LONG_EDGE"`, `"SHORT_EDGE"`)
- `page_orientation` (`"AUTO"`, `"PORTRAIT"`, `"LANDSCAPE"`)
- `copies` (number)
- `scaling` (`"NOSCALE"`, `"FIT"`, ...)
- and more

## Usage

### Manual Start (Testing)

> **Important:** Port `515` requires **administrator privileges**.

```powershell
# PowerShell as Administrator
cd C:\Tools\PrintixRelay
.\printix-relay.exe
```

**Expected logs on startup:**

```text
ENV: loaded .env
CFG: tenant_id="..." printer_id="..." queue_id="..."
RELAY: listening on 0.0.0.0:515
Printix Relay aktiv auf Port 515...
```

### Configure Windows Printer (LPR → Printix)

How to create a "dummy printer" that sends via LPR to `printix-relay`:

1. **Control Panel** → **Devices and Printers** → **Add a printer**
2. **"The printer that I want isn't listed"**
3. **"Add a local printer..."**
4. **"Create a new port"** → Type: **LPR Port**
5. **Configure LPR port:**
   - **Server/Address:** `127.0.0.1`
   - **Queue:** e.g., `accounting` (must match your `.env`)
6. **Choose driver:** e.g., "Generic / MS Publisher Color Printer" or a PostScript driver
7. **Printer name:** e.g., "Printix Accounting"

**For multi-queue setup:**

- Create **multiple printers** (e.g., "Printix Accounting", "Printix Warehouse")
- Use different **queue names** for each (`accounting`, `warehouse`, ...)
- The relay automatically routes to the correct Printix printer

## Install as Windows Service (Production)

For continuous operation, you should set up `printix-relay` as a **Windows Service**.

### Installation

**PowerShell as Administrator:**

```powershell
New-Service -Name "PrintixRelay" `
  -BinaryPathName "C:\Tools\PrintixRelay\printix-relay.exe" `
  -DisplayName "Printix API Relay" `
  -StartupType Automatic

Start-Service "PrintixRelay"
```

### Manage Service

```powershell
# Check status
Get-Service "PrintixRelay"

# Stop/Start
Stop-Service "PrintixRelay"
Start-Service "PrintixRelay"
Restart-Service "PrintixRelay"

# Remove service
Stop-Service "PrintixRelay"
sc.exe delete "PrintixRelay"
```

### Logs in Service Mode

In service mode, the tool writes logs to:

```text
C:\Tools\PrintixRelay\printix-relay.log
```

(in the same folder as the `.exe`)

**Important:** Place the `.env` in the **same folder as the EXE**.

## Troubleshooting

### Wizard "hangs" when creating LPR port

- Ensure `printix-relay` is **already running** and listening on port `515`
- Check logs: `RELAY: listening on 0.0.0.0:515`

### No print jobs arriving

- **Check logs:**
  - On connection: `LPD: connection from ...`
  - On job: `LPD: job received queue="..." job=... bytes=...`
- **Check printer port:** Must point to `127.0.0.1:515`
- **Queue name:** Must match `.env` (note normalization: lowercase, trim)

### Port 515 in use / Permission denied

- **Run as administrator** (Port 515 requires admin privileges)
- Check for conflicts:

  ```powershell
  netstat -ano | findstr ":515"
  ```

### Printix API errors

- **Analyze logs:** Contains HTTP status codes for Token/Submit/Upload
- **Check credentials:** Client ID/Secret correct?
- **Check IDs:** Do Tenant/Printer/Queue IDs exist in Printix?
- **Network:** Firewall blocking outbound HTTPS connections?

### Service won't start

- **Check Event Viewer** (Windows Logs → Application)
- `.env` in the **same folder as the EXE**?
- Path in `BinaryPathName` correct?

---

## For Developers: Build from Source

If you want to build the tool yourself:

```bash
git clone https://github.com/pitwch/relay-printix.git
cd relay-printix
go build
```

This creates `printix-relay.exe` (Windows) or `printix-relay` (Linux/macOS) in the project folder.