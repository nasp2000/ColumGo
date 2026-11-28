# Security policy

ColumGo runs offline and does not accept network input. The application opens
local files chosen by the user (CSV imports, photographs, documents) and writes
PDF files to the data directory.

- The database is a local SQLite file. Backups are written with
  `VACUUM INTO`, never by copying a live file.
- Imported files are validated by content, limited in size and stored under
  generated names.
- No telemetry, no accounts and no outbound connections at runtime.
- Report a vulnerability privately through the repository's security advisory
  form, including the version, the platform and a minimal reproduction.
- Supported versions: the latest portable build for Windows amd64 and Linux
  arm64.
