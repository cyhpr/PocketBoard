# PocketBoard

An offline-first notebook for Linux mobile devices, built with GTK 4 and Libadwaita.

PocketBoard is designed for small screens and local-first use. Notes are stored on the device in SQLite; no account or network connection is required.

## Version 0.1.0

The first version provides:

- Create, edit, and delete notes
- Automatic saving while typing
- Search across note titles and content
- A focused, phone-friendly editor
- Markdown-compatible text with shortcuts for headings, lists, checklists, quotes, and separators
- Local SQLite storage

Rich-text blocks, images, drawings, link previews, and file attachments are planned for later releases.

## Runtime dependencies

On Debian-based systems:

    sudo apt install python3 python3-gi gir1.2-gtk-4.0 gir1.2-adw-1

## Build a Debian package

    sudo apt install build-essential debhelper
    dpkg-buildpackage -us -uc -b

The resulting `.deb` package is created in the parent directory. Install it with:

    sudo apt install ../pocketboard_0.1.0-1_all.deb

## Run from a source checkout

Install the runtime dependencies, then run:

    PYTHONPATH=src python3 -m pocketboard

## Data and privacy

The database is stored at:

    ~/.local/share/pocketboard/notes.db

PocketBoard works offline and does not transmit note contents. Back up this folder to preserve your notes.

## License

GPL-3.0-or-later. See [LICENSE](LICENSE).
