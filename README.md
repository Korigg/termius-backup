# tb - Termius Backup & Restore

Backup and restore your [Termius](https://termius.com/) hosts, SSH keys, snippets, and settings across machines.

Works on **macOS**, **Windows**, and **Linux**. The backup file (`.tbk`) is portable between all three.

## Install

**macOS / Linux:**

```bash
curl -fsSL https://raw.githubusercontent.com/jimmyalcala/termius-backup/master/install.sh | bash
```

**Windows (PowerShell):**

```powershell
irm https://raw.githubusercontent.com/jimmyalcala/termius-backup/master/install.ps1 | iex
```

**From source:**

```bash
go install github.com/jimmyalcala/termius-backup@latest
```

## Usage

```bash
tb                            # Backup (auto-named file)
tb my-hosts.tbk               # Backup to specific file
tb restore my-hosts.tbk       # Restore from backup
tb restore --profile stable my-hosts.tbk  # Restore to standard Termius on Windows
tb list my-hosts.tbk          # Show backup contents
tb update                     # Update tb to latest version
tb --version                  # Show version
tb help                       # Show help
```

On Windows, `tb` automatically uses the Termius Beta profile when its data folder and
Windows Credential Manager key are available. Otherwise, it uses the standard Termius
profile. If Beta is the only profile folder, it is also selected for restores. The
selected profile is shown during backup and recorded in the `.tbk` metadata; `tb list`
displays it for new backups. Use `--profile stable` or `--profile beta` to explicitly
select a profile for backup or restore.

### Example: sync between two machines

```bash
# Machine A
tb

# Copy the .tbk file to Machine B (USB, AirDrop, scp, etc.)

# Machine B (close Termius first!)
tb restore termius-hostname-2026-03-28.tbk

# Open Termius — done.
```

## What gets backed up

- Hosts (labels, addresses, ports, credentials)
- SSH keys and identities
- Snippets and scripts
- Groups and folders
- Terminal settings and preferences

## Security

Backup files contain your Termius data **and encryption key**. Treat them like a password export — keep them safe and delete after use.

## Contributing

Contributions are welcome! Here's how you can help:

1. **Fork** the repository
2. **Create a branch** for your feature or fix (`git checkout -b my-feature`)
3. **Commit** your changes (`git commit -m "Add my feature"`)
4. **Push** to your branch (`git push origin my-feature`)
5. **Open a Pull Request**

### Ideas for improvement

- Support for selective backup/restore (e.g., only hosts, only keys)
- Encrypted `.tbk` files with a user-provided password
- Automatic scheduled backups
- Support for more Termius data (port forwarding rules, known hosts)
- Better error messages and edge case handling

### Reporting issues

Found a bug or have a suggestion? [Open an issue](https://github.com/jimmyalcala/termius-backup/issues) and include:

- Your OS and version
- Termius version
- What you expected vs. what happened
- Any error output

## Development

### Requirements

- [Go](https://go.dev/dl/) 1.21 or later
- [Git](https://git-scm.com/)
- `make` (included on macOS/Linux; on Windows use [Git Bash](https://gitforwindows.org/) or [WSL](https://learn.microsoft.com/en-us/windows/wsl/))

No external Go dependencies — the project uses only the standard library.

### Building from source

```bash
git clone https://github.com/jimmyalcala/termius-backup.git
cd termius-backup
make test             # Run tests
make build            # Build for current platform
make build-all        # Build for all platforms (output in dist/)
make install          # Install to /usr/local/bin
make clean            # Remove build artifacts
```

### Running locally

```bash
go run . help                # Run without building
go run . backup              # Test backup
go run . list my-backup.tbk  # Test list
```

## License

[MIT](LICENSE)
