"""Application entry point."""

import sys

import gi

gi.require_version("Gtk", "4.0")
gi.require_version("Adw", "1")

from gi.repository import Adw, Gio

from . import APP_ID, __version__
from .window import PocketBoardWindow


def main() -> int:
    app = Adw.Application(
        application_id=APP_ID,
        flags=Gio.ApplicationFlags.FLAGS_NONE,
    )

    def on_activate(application: Adw.Application) -> None:
        window = application.get_active_window()
        if window is None:
            window = PocketBoardWindow(application=application)
        window.present()

    app.connect("activate", on_activate)
    return app.run(sys.argv)


if __name__ == "__main__":
    raise SystemExit(main())
