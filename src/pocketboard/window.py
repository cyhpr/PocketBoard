"""GTK interface for PocketBoard."""

from __future__ import annotations

import textwrap

import gi

gi.require_version("Gtk", "4.0")
gi.require_version("Adw", "1")

from gi.repository import Adw, GLib, Gtk

from .database import NotesDatabase


class PocketBoardWindow(Adw.ApplicationWindow):
    """Main adaptive window with a notes list and a simple editor."""

    def __init__(self, **kwargs) -> None:
        super().__init__(**kwargs)
        self.set_title("PocketBoard")
        self.set_default_size(380, 720)
        self.set_size_request(300, 420)

        self.database = NotesDatabase()
        self.current_note_id: int | None = None
        self._loading = False
        self._save_source_id: int | None = None

        self.toolbar_view = Adw.ToolbarView()
        self.header_bar = Adw.HeaderBar()
        self.back_button = Gtk.Button.new_from_icon_name("go-previous-symbolic")
        self.back_button.set_tooltip_text("К списку заметок")
        self.back_button.connect("clicked", self._show_notes)
        self.back_button.set_visible(False)
        self.header_bar.pack_start(self.back_button)

        self.header_title = Gtk.Label(label="PocketBoard")
        self.header_title.add_css_class("title")
        self.header_bar.set_title_widget(self.header_title)

        self.new_button = Gtk.Button.new_from_icon_name("list-add-symbolic")
        self.new_button.set_tooltip_text("Новая заметка")
        self.new_button.add_css_class("suggested-action")
        self.new_button.connect("clicked", self._new_note)
        self.header_bar.pack_end(self.new_button)

        self.toolbar_view.add_top_bar(self.header_bar)
        self.page_stack = Gtk.Stack()
        self.page_stack.set_transition_type(Gtk.StackTransitionType.SLIDE_LEFT_RIGHT)
        self.page_stack.set_hexpand(True)
        self.page_stack.set_vexpand(True)
        self.toolbar_view.set_content(self.page_stack)
        self.set_content(self.toolbar_view)

        self._build_notes_page()
        self._build_editor_page()
        self.page_stack.set_visible_child_name("notes")
        self._load_notes()

        self.connect("close-request", self._on_close_request)

    def _build_notes_page(self) -> None:
        page = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=10)
        page.set_margin_top(12)
        page.set_margin_bottom(12)
        page.set_margin_start(12)
        page.set_margin_end(12)

        self.search_entry = Gtk.SearchEntry()
        self.search_entry.set_placeholder_text("Поиск по заметкам")
        self.search_entry.connect("search-changed", self._on_search_changed)
        page.append(self.search_entry)

        self.notes_list = Gtk.ListBox()
        self.notes_list.set_selection_mode(Gtk.SelectionMode.NONE)
        self.notes_list.add_css_class("boxed-list")
        self.notes_list.connect("row-activated", self._on_row_activated)

        self.notes_scroll = Gtk.ScrolledWindow()
        self.notes_scroll.set_policy(Gtk.PolicyType.NEVER, Gtk.PolicyType.AUTOMATIC)
        self.notes_scroll.set_vexpand(True)
        self.notes_scroll.set_child(self.notes_list)

        self.empty_status = Adw.StatusPage()
        self.empty_status.set_icon_name("document-edit-symbolic")
        self.empty_status.set_title("Пока пусто")
        self.empty_status.set_description("Создай первую заметку кнопкой «+» выше.")

        self.notes_content = Gtk.Stack()
        self.notes_content.add_named(self.notes_scroll, "list")
        self.notes_content.add_named(self.empty_status, "empty")
        self.notes_content.set_vexpand(True)
        page.append(self.notes_content)

        self.page_stack.add_named(page, "notes")

    def _build_editor_page(self) -> None:
        page = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=8)
        page.set_hexpand(True)
        page.set_vexpand(True)
        page.set_margin_top(8)
        page.set_margin_bottom(8)
        page.set_margin_start(10)
        page.set_margin_end(10)

        self.title_entry = Gtk.Entry()
        self.title_entry.set_placeholder_text("Название заметки")
        self.title_entry.add_css_class("title-3")
        self.title_entry.connect("changed", self._on_editor_changed)
        page.append(self.title_entry)

        format_label = Gtk.Label(label="Быстрое форматирование")
        format_label.set_xalign(0)
        format_label.add_css_class("heading")
        page.append(format_label)

        format_grid = Gtk.Grid()
        format_grid.set_column_spacing(6)
        format_grid.set_row_spacing(4)
        format_grid.set_column_homogeneous(True)

        tools = [
            ("Заголовок", "# ", "Вставить заголовок первого уровня"),
            ("Подзаголовок", "## ", "Вставить заголовок второго уровня"),
            ("Список", "- ", "Вставить пункт маркированного списка"),
            ("Чек-лист", "- [ ] ", "Вставить незакрытый пункт чек-листа"),
            ("Цитата", "> ", "Начать цитату"),
            ("Линия", "---\\n", "Вставить разделитель"),
        ]
        for index, (label, prefix, tooltip) in enumerate(tools):
            button = Gtk.Button(label=label)
            button.set_hexpand(True)
            button.set_tooltip_text(tooltip)
            button.add_css_class("pill")
            button.connect("clicked", self._insert_prefix, prefix)
            format_grid.attach(button, index % 2, index // 2, 1, 1)
        page.append(format_grid)

        format_hint = Gtk.Label(label="Кнопки вставляют Markdown-разметку в текст.")
        format_hint.set_xalign(0)
        format_hint.set_wrap(True)
        format_hint.add_css_class("dim-label")
        page.append(format_hint)

        self.text_view = Gtk.TextView()
        self.text_view.set_wrap_mode(Gtk.WrapMode.WORD_CHAR)
        self.text_view.set_top_margin(12)
        self.text_view.set_bottom_margin(16)
        self.text_view.set_left_margin(10)
        self.text_view.set_right_margin(10)
        self.text_view.set_monospace(False)
        self.text_view.set_accepts_tab(False)
        self.text_view.get_buffer().connect("changed", self._on_editor_changed)

        self.editor_scroll = Gtk.ScrolledWindow()
        self.editor_scroll.set_policy(Gtk.PolicyType.NEVER, Gtk.PolicyType.AUTOMATIC)
        self.editor_scroll.set_vexpand(True)
        self.editor_scroll.set_child(self.text_view)
        page.append(self.editor_scroll)

        self.status_label = Gtk.Label(label="Заметки хранятся только на этом устройстве.")
        self.status_label.set_xalign(0)
        self.status_label.add_css_class("dim-label")
        page.append(self.status_label)

        self.delete_button = Gtk.Button(label="Удалить заметку")
        self.delete_button.add_css_class("destructive-action")
        self.delete_button.connect("clicked", self._confirm_delete)
        page.append(self.delete_button)

        self.page_stack.add_named(page, "editor")

    def _load_notes(self) -> None:
        query = self.search_entry.get_text()
        notes = self.database.list_notes(query)

        child = self.notes_list.get_first_child()
        while child is not None:
            next_child = child.get_next_sibling()
            self.notes_list.remove(child)
            child = next_child

        for note in notes:
            title = note["title"].strip() or "Без названия"
            preview = " ".join(note["content"].split())
            preview = textwrap.shorten(preview, width=100, placeholder="…")
            if not preview:
                preview = "Пустая заметка"

            row = Adw.ActionRow(title=title, subtitle=preview)
            row.note_id = int(note["id"])
            row.set_activatable(True)
            self.notes_list.append(row)

        if notes:
            self.notes_content.set_visible_child_name("list")
        else:
            if query.strip():
                self.empty_status.set_title("Ничего не найдено")
                self.empty_status.set_description("Попробуй изменить поисковый запрос.")
            else:
                self.empty_status.set_title("Пока пусто")
                self.empty_status.set_description("Создай первую заметку кнопкой «+» выше.")
            self.notes_content.set_visible_child_name("empty")

    def _on_search_changed(self, _entry: Gtk.SearchEntry) -> None:
        self._load_notes()

    def _on_row_activated(self, _list_box: Gtk.ListBox, row: Adw.ActionRow) -> None:
        note_id = getattr(row, "note_id", None)
        if note_id is not None:
            self._open_note(note_id)

    def _new_note(self, _button: Gtk.Button) -> None:
        note_id = self.database.create_note()
        self._open_note(note_id)

    def _open_note(self, note_id: int) -> None:
        note = self.database.get_note(note_id)
        if note is None:
            self._show_notes()
            return

        self._cancel_pending_save()
        self.current_note_id = note_id
        self._loading = True
        self.title_entry.set_text(note["title"])
        self.text_view.get_buffer().set_text(note["content"])
        self._loading = False

        self.status_label.set_text("Сохранение включено · заметка хранится локально")
        self.header_title.set_text("Редактор")
        self.page_stack.set_visible_child_name("editor")
        self.back_button.set_visible(True)
        self.new_button.set_visible(False)
        self.title_entry.grab_focus()

    def _on_editor_changed(self, *_args) -> None:
        if self._loading or self.current_note_id is None:
            return
        self.status_label.set_text("Есть несохранённые изменения…")
        self._cancel_pending_save()
        self._save_source_id = GLib.timeout_add(600, self._save_timeout)

    def _cancel_pending_save(self) -> None:
        if self._save_source_id is not None:
            GLib.source_remove(self._save_source_id)
            self._save_source_id = None

    def _save_timeout(self) -> bool:
        self._save_source_id = None
        self._save_note()
        return GLib.SOURCE_REMOVE

    def _save_note(self) -> None:
        if self.current_note_id is None:
            return
        buffer = self.text_view.get_buffer()
        start, end = buffer.get_bounds()
        content = buffer.get_text(start, end, True)
        title = self.title_entry.get_text()
        self.database.update_note(self.current_note_id, title, content)
        self.status_label.set_text("Сохранено на устройстве")

    def _insert_prefix(self, button: Gtk.Button, prefix: str) -> None:
        buffer = self.text_view.get_buffer()
        iterator = buffer.get_iter_at_mark(buffer.get_insert())
        iterator.set_line_offset(0)
        buffer.insert(iterator, prefix)
        self.text_view.grab_focus()

    def _show_notes(self, _button: Gtk.Button | None = None) -> None:
        self._cancel_pending_save()
        self._save_note()
        self.current_note_id = None
        self.header_title.set_text("PocketBoard")
        self.page_stack.set_visible_child_name("notes")
        self.back_button.set_visible(False)
        self.new_button.set_visible(True)
        self._load_notes()

    def _confirm_delete(self, _button: Gtk.Button) -> None:
        if self.current_note_id is None:
            return
        dialog = Adw.MessageDialog.new(
            self,
            "Удалить заметку?",
            "Это действие нельзя отменить.",
        )
        dialog.add_response("cancel", "Отмена")
        dialog.add_response("delete", "Удалить")
        dialog.set_response_appearance("delete", Adw.ResponseAppearance.DESTRUCTIVE)
        dialog.set_default_response("cancel")
        dialog.set_close_response("cancel")
        dialog.connect("response", self._on_delete_response)
        dialog.present()

    def _on_delete_response(self, _dialog: Adw.MessageDialog, response: str) -> None:
        if response == "delete" and self.current_note_id is not None:
            self._cancel_pending_save()
            self.database.delete_note(self.current_note_id)
            self.current_note_id = None
            self._show_notes()

    def _on_close_request(self, _window: Adw.ApplicationWindow) -> bool:
        self._cancel_pending_save()
        self._save_note()
        return False
