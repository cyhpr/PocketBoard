"""GTK interface for PocketBoard."""

from __future__ import annotations

import re
import textwrap
from pathlib import Path

import gi

gi.require_version("Gtk", "4.0")
gi.require_version("Adw", "1")

from gi.repository import Adw, Gio, GLib, Gtk

from . import __version__
from .database import NotesDatabase


class PocketBoardWindow(Adw.ApplicationWindow):
    """Main adaptive window with a notes list and a mobile-friendly editor."""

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

        self.menu_button = Gtk.MenuButton()
        self.menu_button.set_icon_name("open-menu-symbolic")
        self.menu_button.set_tooltip_text("Меню PocketBoard")
        self.menu_button.set_valign(Gtk.Align.CENTER)
        self.header_bar.pack_end(self.menu_button)
        self._build_app_menu()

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
        self._update_menu_state()

        self.connect("close-request", self._on_close_request)

    def _make_menu_action(
        self, label: str, icon_name: str, callback
    ) -> Gtk.Button:
        button = Gtk.Button()
        button.set_halign(Gtk.Align.FILL)
        button.add_css_class("flat")

        content = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=12)
        content.set_margin_top(4)
        content.set_margin_bottom(4)
        content.set_margin_start(4)
        content.set_margin_end(4)

        icon = Gtk.Image.new_from_icon_name(icon_name)
        icon.set_pixel_size(18)
        content.append(icon)

        text = Gtk.Label(label=label)
        text.set_xalign(0)
        text.set_hexpand(True)
        content.append(text)

        button.set_child(content)
        button.connect("clicked", callback)
        return button

    def _build_app_menu(self) -> None:
        popover = Gtk.Popover()
        menu_box = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=4)
        menu_box.set_margin_top(8)
        menu_box.set_margin_bottom(8)
        menu_box.set_margin_start(8)
        menu_box.set_margin_end(8)

        self.menu_new_button = self._make_menu_action(
            "Новая заметка", "document-new-symbolic", self._menu_new_note
        )
        self.menu_export_button = self._make_menu_action(
            "Экспортировать заметки", "document-save-symbolic", self._export_notes
        )
        self.menu_folder_button = self._make_menu_action(
            "Папка с данными", "folder-open-symbolic", self._open_data_folder
        )
        self.menu_delete_button = self._make_menu_action(
            "Удалить заметку", "user-trash-symbolic", self._confirm_delete
        )
        self.menu_delete_button.add_css_class("destructive-action")
        self.menu_about_button = self._make_menu_action(
            "О приложении", "help-about-symbolic", self._show_about
        )

        for button in (
            self.menu_new_button,
            self.menu_export_button,
            self.menu_folder_button,
            self.menu_delete_button,
            self.menu_about_button,
        ):
            menu_box.append(button)

        popover.set_child(menu_box)
        self.menu_button.set_popover(popover)
        self.menu_popover = popover

    def _update_menu_state(self) -> None:
        editing = self.current_note_id is not None
        self.menu_new_button.set_visible(not editing)
        self.menu_delete_button.set_visible(editing)

    def _build_notes_page(self) -> None:
        page = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=10)
        page.set_hexpand(True)
        page.set_vexpand(True)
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
        self.notes_scroll.set_hexpand(True)
        self.notes_scroll.set_vexpand(True)
        self.notes_scroll.set_child(self.notes_list)

        self.empty_status = Adw.StatusPage()
        self.empty_status.set_icon_name("document-edit-symbolic")
        self.empty_status.set_title("Пока пусто")
        self.empty_status.set_description("Создай первую заметку кнопкой «+» выше.")

        self.notes_content = Gtk.Stack()
        self.notes_content.add_named(self.notes_scroll, "list")
        self.notes_content.add_named(self.empty_status, "empty")
        self.notes_content.set_hexpand(True)
        self.notes_content.set_vexpand(True)
        page.append(self.notes_content)

        self.page_stack.add_named(page, "notes")

    def _build_toolbar_group(self, title: str, tools, callback_name: str) -> Gtk.Widget:
        group = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=4)
        label = Gtk.Label(label=title)
        label.set_xalign(0)
        label.add_css_class("heading")
        group.append(label)

        flow = Gtk.FlowBox()
        flow.set_selection_mode(Gtk.SelectionMode.NONE)
        flow.set_min_children_per_line(2)
        flow.set_max_children_per_line(3)
        flow.set_row_spacing(4)
        flow.set_column_spacing(4)
        flow.set_homogeneous(False)
        flow.set_activate_on_single_click(False)

        for item in tools:
            button_label, action_value, tooltip = item
            button = Gtk.Button(label=button_label)
            button.set_tooltip_text(tooltip)
            button.add_css_class("pill")
            if callback_name == "prefix":
                button.connect("clicked", self._insert_prefix, action_value)
            else:
                prefix, suffix, placeholder = action_value
                button.connect(
                    "clicked", self._wrap_selection, prefix, suffix, placeholder
                )
            flow.append(button)

        group.append(flow)
        return group

    def _build_editor_page(self) -> None:
        page = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=7)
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

        structure_tools = [
            ("Заголовок", "# ", "Вставить заголовок первого уровня"),
            ("Подзаголовок", "## ", "Вставить заголовок второго уровня"),
            ("Список", "- ", "Вставить пункт маркированного списка"),
            ("Нумерованный", "1. ", "Вставить пункт нумерованного списка"),
            ("Чек-лист", "- [ ] ", "Вставить незакрытый пункт чек-листа"),
            ("Цитата", "> ", "Начать цитату"),
            ("Линия", "---\n", "Вставить разделитель"),
        ]
        text_tools = [
            ("Жирный", ("**", "**", "текст"), "Выделить текст жирным"),
            ("Курсив", ("*", "*", "текст"), "Выделить текст курсивом"),
            ("Код", ("\`", "\`", "код"), "Оформить фрагмент как код"),
            (
                "Ссылка",
                ("[", "](https://example.com)", "текст ссылки"),
                "Вставить Markdown-ссылку",
            ),
        ]

        page.append(self._build_toolbar_group("Структура", structure_tools, "prefix"))
        page.append(self._build_toolbar_group("Формат текста", text_tools, "wrap"))

        format_hint = Gtk.Label(
            label="При выделенном тексте кнопки оформят выделение. Иначе вставят шаблон."
        )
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
        self.editor_scroll.set_hexpand(True)
        self.editor_scroll.set_vexpand(True)
        self.editor_scroll.set_child(self.text_view)
        page.append(self.editor_scroll)

        self.status_label = Gtk.Label(
            label="Заметки хранятся только на этом устройстве."
        )
        self.status_label.set_xalign(0)
        self.status_label.set_wrap(True)
        self.status_label.add_css_class("dim-label")
        page.append(self.status_label)

        self.page_stack.add_named(page, "editor")

    def _show_message(self, title: str, message: str) -> None:
        dialog = Adw.MessageDialog.new(self, title, message)
        dialog.add_response("close", "Закрыть")
        dialog.set_default_response("close")
        dialog.set_close_response("close")
        dialog.present()

    def _menu_new_note(self, _button: Gtk.Button) -> None:
        self.menu_popover.popdown()
        self._new_note(_button)

    def _open_data_folder(self, _button: Gtk.Button) -> None:
        self.menu_popover.popdown()
        folder_uri = self.database.path.parent.as_uri()
        try:
            Gio.AppInfo.launch_default_for_uri(folder_uri, None)
        except GLib.Error as error:
            self._show_message(
                "Не удалось открыть папку",
                f"Папка с заметками: {self.database.path.parent}\n\n{error.message}",
            )

    def _export_notes(self, _button: Gtk.Button) -> None:
        self.menu_popover.popdown()
        self._cancel_pending_save()
        self._save_note()

        notes = self.database.list_notes()
        if not notes:
            self._show_message("Нет заметок", "Сначала создай хотя бы одну заметку.")
            return

        export_dir = Path.home() / "Documents" / "PocketBoard Export"
        try:
            export_dir.mkdir(parents=True, exist_ok=True)
            for note in notes:
                title = note["title"].strip() or f"Заметка {note['id']}"
                safe_name = re.sub(r"[^\w.-]+", "-", title, flags=re.UNICODE)
                safe_name = safe_name.strip("-._")[:64] or f"note-{note['id']}"
                filename = f"{safe_name}-{note['id']}.md"
                content = f"# {title}\n\n{note['content'].rstrip()}\n"
                (export_dir / filename).write_text(content, encoding="utf-8")
        except OSError as error:
            self._show_message("Ошибка экспорта", str(error))
            return

        self._show_message(
            "Экспорт завершён",
            f"Сохранено заметок: {len(notes)}\n\nПапка:\n{export_dir}",
        )

    def _show_about(self, _button: Gtk.Button) -> None:
        self.menu_popover.popdown()
        about = Adw.AboutWindow(transient_for=self)
        about.set_application_name("PocketBoard")
        about.set_application_icon("io.github.cyhpr.PocketBoard")
        about.set_developer_name("Cyhpr")
        about.set_version(__version__)
        about.set_website("https://github.com/cyhpr/PocketBoard")
        about.set_issue_url("https://github.com/cyhpr/PocketBoard/issues")
        about.set_license_type(Adw.License.GPL_3_0)
        about.present()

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
        self._update_menu_state()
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

    def _insert_prefix(self, _button: Gtk.Button, prefix: str) -> None:
        buffer = self.text_view.get_buffer()
        iterator = buffer.get_iter_at_mark(buffer.get_insert())
        iterator.set_line_offset(0)
        buffer.insert(iterator, prefix)
        self.text_view.grab_focus()

    def _wrap_selection(
        self,
        _button: Gtk.Button,
        prefix: str,
        suffix: str,
        placeholder: str,
    ) -> None:
        buffer = self.text_view.get_buffer()
        bounds = buffer.get_selection_bounds()

        if bounds:
            start, end = bounds
            start_offset = start.get_offset()
            selected_text = buffer.get_text(start, end, True)
            buffer.delete(start, end)
            insert_at = buffer.get_iter_at_offset(start_offset)
            buffer.insert(insert_at, f"{prefix}{selected_text}{suffix}")
            cursor = buffer.get_iter_at_offset(
                start_offset + len(prefix) + len(selected_text) + len(suffix)
            )
            buffer.place_cursor(cursor)
        else:
            cursor = buffer.get_iter_at_mark(buffer.get_insert())
            offset = cursor.get_offset()
            buffer.insert(cursor, f"{prefix}{placeholder}{suffix}")
            selection_start = buffer.get_iter_at_offset(offset + len(prefix))
            selection_end = buffer.get_iter_at_offset(
                offset + len(prefix) + len(placeholder)
            )
            buffer.select_range(selection_end, selection_start)

        self.text_view.grab_focus()

    def _show_notes(self, _button: Gtk.Button | None = None) -> None:
        self._cancel_pending_save()
        self._save_note()
        self.current_note_id = None
        self.header_title.set_text("PocketBoard")
        self.page_stack.set_visible_child_name("notes")
        self.back_button.set_visible(False)
        self.new_button.set_visible(True)
        self._update_menu_state()
        self._load_notes()

    def _confirm_delete(self, _button: Gtk.Button | None = None) -> None:
        self.menu_popover.popdown()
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
