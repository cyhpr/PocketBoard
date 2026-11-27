# PocketBoard

PocketBoard is an offline-first notebook for Linux mobile devices, built with **Go**, GTK 4 and Libadwaita.

It is designed for small touchscreens and keeps notes and photo attachments on the device. No account or network connection is required.

## Current version

**0.2.0 — Go rewrite**

- Create, edit, search and delete notes
- Automatic local saving to SQLite
- Markdown-style formatting buttons
- Add local photos to a note, view thumbnails, and remove attachments
- Export notes as Markdown, including copied photo files
- Adaptive GTK 4 and Libadwaita interface for Phosh

The original Python version used the same database location and notes schema. The Go version keeps existing notes and extends the database with an attachments table.

## Runtime and build dependencies

On Debian-based systems, install:

    sudo apt install golang-go build-essential pkg-config gobject-introspection libgirepository1.0-dev libgtk-4-dev libadwaita-1-dev

PocketBoard uses Go 1.24 or newer, GTK 4 and Libadwaita development headers.

## Run from source

    go mod tidy
    go run ./cmd/pocketboard

## Build a Debian package

Install the Debian packaging tools:

    sudo apt install debhelper

From the repository root:

    dpkg-buildpackage -us -uc -b

The package architecture is selected by the build machine (for example, `arm64` on Poco X3 Pro). Install the resulting package from the parent directory:

    sudo apt install ../pocketboard_0.2.0-1_arm64.deb

## Data location

The SQLite database is stored at:

    ~/.local/share/pocketboard/notes.db

Photo attachments are copied into:

    ~/.local/share/pocketboard/attachments/

The original selected photos are never moved or modified. Back up the full `~/.local/share/pocketboard/` directory to keep notes and attachments together.

## License

GPL-3.0-or-later. See [LICENSE](LICENSE).
