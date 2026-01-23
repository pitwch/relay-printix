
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
