package ui

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/diamondburned/gotk4/pkg/gtk/v4"
	"github.com/diamondburned/gotk4-adwaita/pkg/adw"

	"github.com/cyhpr/PocketBoard/internal/store"
)

type Window struct {
	window       *adw.ApplicationWindow
	store        *store.Store
	stack        *gtk.Stack
	headerTitle  *gtk.Label
	backButton   *gtk.Button
	newButton    *gtk.Button
	menuButton   *gtk.MenuButton
	menuPopover  *gtk.Popover
	searchEntry  *gtk.SearchEntry
	notesBox     *gtk.Box
	noteItems    []gtk.Widgetter
	titleEntry   *gtk.Entry
	textView     *gtk.TextView
	photoGallery *gtk.FlowBox
	statusLabel  *gtk.Label
	currentID    int64
	loading      bool
}

func NewWindow(app *adw.Application, database *store.Store) *Window {
	w := &Window{
		window: adw.NewApplicationWindow(app),
		store:  database,
	}
	w.window.SetTitle("PocketBoard")
	w.window.SetDefaultSize(390, 760)
	w.window.SetSizeRequest(310, 440)

	toolbar := adw.NewToolbarView()
	header := adw.NewHeaderBar()

	w.backButton = gtk.NewButtonFromIconName("go-previous-symbolic")
	w.backButton.SetTooltipText("К списку заметок")
	w.backButton.ConnectClicked(w.showNotes)
	w.backButton.SetVisible(false)
	header.PackStart(w.backButton)

	w.headerTitle = gtk.NewLabel("PocketBoard")
	header.SetTitleWidget(w.headerTitle)

	w.menuButton = gtk.NewMenuButton()
	w.menuButton.SetIconName("open-menu-symbolic")
	w.menuButton.SetTooltipText("Меню PocketBoard")
	w.buildMenu()
	header.PackEnd(w.menuButton)

	w.newButton = gtk.NewButtonFromIconName("list-add-symbolic")
	w.newButton.SetTooltipText("Новая заметка")
	w.newButton.ConnectClicked(func() { w.createNote() })
	header.PackEnd(w.newButton)

	w.stack = gtk.NewStack()
	w.stack.AddNamed(w.buildNotesPage(), "notes")
	w.stack.AddNamed(w.buildEditorPage(), "editor")
	w.stack.SetVisibleChildName("notes")

	toolbar.AddTopBar(header)
	toolbar.SetContent(w.stack)
	w.window.SetContent(toolbar)

	w.refreshNotes()
	w.updateNavigation()
	return w
}

func (w *Window) Present() {
	w.window.Present()
}

func (w *Window) buildMenu() {
	popover := gtk.NewPopover()
	menu := gtk.NewBox(gtk.OrientationVertical, 4)
	menu.SetMarginTop(8)
	menu.SetMarginBottom(8)
	menu.SetMarginStart(8)
	menu.SetMarginEnd(8)

	items := []struct {
		label string
		run   func()
	}{
		{"Новая заметка", func() { w.createNote() }},
		{"Экспортировать заметки", w.exportNotes},
		{"Папка с данными", w.openDataFolder},
		{"Удалить заметку", w.confirmDelete},
		{"О приложении", w.showAbout},
	}
	for _, item := range items {
		action := item
		button := gtk.NewButtonWithLabel(action.label)
		button.SetHasFrame(false)
		button.ConnectClicked(func() {
			w.menuButton.Popdown()
			action.run()
		})
		menu.Append(button)
	}

	popover.SetChild(menu)
	w.menuPopover = popover
	w.menuButton.SetPopover(popover)
}

func (w *Window) buildNotesPage() gtk.Widgetter {
	page := gtk.NewBox(gtk.OrientationVertical, 10)
	page.SetMarginTop(12)
	page.SetMarginBottom(12)
	page.SetMarginStart(12)
	page.SetMarginEnd(12)

	w.searchEntry = gtk.NewSearchEntry()
	w.searchEntry.SetPlaceholderText("Поиск по заметкам")
	w.searchEntry.ConnectSearchChanged(func() { w.refreshNotes() })
	page.Append(w.searchEntry)

	scroll := gtk.NewScrolledWindow()
	scroll.SetPolicy(gtk.PolicyTypeNever, gtk.PolicyTypeAutomatic)
	scroll.SetVExpand(true)

	w.notesBox = gtk.NewBox(gtk.OrientationVertical, 8)
	scroll.SetChild(w.notesBox)
	page.Append(scroll)
	return page
}

func (w *Window) buildEditorPage() gtk.Widgetter {
	page := gtk.NewBox(gtk.OrientationVertical, 8)
	page.SetMarginTop(8)
	page.SetMarginBottom(8)
	page.SetMarginStart(10)
	page.SetMarginEnd(10)

	w.titleEntry = gtk.NewEntry()
	w.titleEntry.SetPlaceholderText("Название заметки")
	w.titleEntry.ConnectChanged(func() { w.saveCurrent() })
	page.Append(w.titleEntry)

	section := gtk.NewLabel("Структура")
	page.Append(section)
	structure := gtk.NewFlowBox()
	structure.SetSelectionMode(gtk.SelectionModeNone)
	structure.SetMinChildrenPerLine(2)
	structure.SetMaxChildrenPerLine(3)
	structure.SetRowSpacing(4)
	structure.SetColumnSpacing(4)

	prefixTools := []struct {
		label   string
		prefix  string
		tooltip string
	}{
		{"Заголовок", "# ", "Вставить заголовок"},
		{"Подзаголовок", "## ", "Вставить подзаголовок"},
		{"Список", "- ", "Добавить пункт списка"},
		{"Нумерованный", "1. ", "Добавить нумерованный пункт"},
		{"Чек-лист", "- [ ] ", "Добавить пункт чек-листа"},
		{"Цитата", "> ", "Начать цитату"},
		{"Разделитель", "---\n", "Вставить разделитель"},
	}
	for _, tool := range prefixTools {
		item := tool
		button := gtk.NewButtonWithLabel(item.label)
		button.SetTooltipText(item.tooltip)
		button.ConnectClicked(func() { w.insertAtCursor(item.prefix) })
		structure.Append(button)
	}
	page.Append(structure)

	formatLabel := gtk.NewLabel("Формат текста")
	page.Append(formatLabel)
	formatting := gtk.NewFlowBox()
	formatting.SetSelectionMode(gtk.SelectionModeNone)
	formatting.SetMinChildrenPerLine(2)
	formatting.SetMaxChildrenPerLine(3)
	formatting.SetRowSpacing(4)
	formatting.SetColumnSpacing(4)

	wrapTools := []struct {
		label       string
		prefix      string
		suffix      string
		placeholder string
		tooltip     string
	}{
		{"Жирный", "**", "**", "текст", "Выделить жирным"},
		{"Курсив", "*", "*", "текст", "Выделить курсивом"},
		{"Код", "`", "`", "код", "Вставить фрагмент кода"},
		{"Ссылка", "[", "](https://example.com)", "название", "Вставить ссылку"},
	}
	for _, tool := range wrapTools {
		item := tool
		button := gtk.NewButtonWithLabel(item.label)
		button.SetTooltipText(item.tooltip)
		button.ConnectClicked(func() {
			w.wrapSelection(item.prefix, item.suffix, item.placeholder)
		})
		formatting.Append(button)
	}
	page.Append(formatting)

	w.addPhotoButton = nil
	photoButton := gtk.NewButtonWithLabel("Добавить фотографию")
	photoButton.ConnectClicked(w.choosePhoto)
	page.Append(photoButton)

	scroll := gtk.NewScrolledWindow()
	scroll.SetPolicy(gtk.PolicyTypeNever, gtk.PolicyTypeAutomatic)
	scroll.SetVExpand(true)

	body := gtk.NewBox(gtk.OrientationVertical, 10)
	w.textView = gtk.NewTextView()
	w.textView.SetWrapMode(gtk.WrapModeWordChar)
	w.textView.SetAcceptsTab(false)
	w.textView.SetTopMargin(12)
	w.textView.SetBottomMargin(16)
	w.textView.SetLeftMargin(10)
	w.textView.SetRightMargin(10)
	w.textView.Buffer().ConnectChanged(func() { w.saveCurrent() })
	body.Append(w.textView)

	photosLabel := gtk.NewLabel("Фотографии")
	body.Append(photosLabel)
	w.photoGallery = gtk.NewFlowBox()
	w.photoGallery.SetSelectionMode(gtk.SelectionModeNone)
	w.photoGallery.SetMinChildrenPerLine(2)
	w.photoGallery.SetMaxChildrenPerLine(3)
	w.photoGallery.SetRowSpacing(8)
	w.photoGallery.SetColumnSpacing(8)
	body.Append(w.photoGallery)

	scroll.SetChild(body)
	page.Append(scroll)

	w.statusLabel = gtk.NewLabel("Заметки хранятся только на этом устройстве.")
	w.statusLabel.SetWrap(true)
	page.Append(w.statusLabel)

	return page
}

func (w *Window) refreshNotes() {
	if w.notesBox == nil {
		return
	}
	for _, item := range w.noteItems {
		w.notesBox.Remove(item)
	}
	w.noteItems = nil

	query := ""
	if w.searchEntry != nil {
		query = w.searchEntry.Text()
	}
	notes, err := w.store.ListNotes(query)
	if err != nil {
		w.appendEmptyMessage("Не удалось загрузить заметки: " + err.Error())
		return
	}
	if len(notes) == 0 {
		message := "Пока пусто. Нажми «+», чтобы создать первую заметку."
		if strings.TrimSpace(query) != "" {
			message = "Ничего не найдено. Попробуй другой запрос."
		}
		w.appendEmptyMessage(message)
		return
	}

	for _, note := range notes {
		current := note
		title := strings.TrimSpace(current.Title)
		if title == "" {
			title = "Без названия"
		}
		preview := strings.Join(strings.Fields(current.Content), " ")
		if len(preview) > 120 {
			preview = preview[:117] + "…"
		}
		if preview == "" {
			preview = "Пустая заметка"
		}

		button := gtk.NewButton()
		button.SetHasFrame(true)
		card := gtk.NewBox(gtk.OrientationVertical, 4)
		card.SetMarginTop(8)
		card.SetMarginBottom(8)
		card.SetMarginStart(8)
		card.SetMarginEnd(8)

		titleLabel := gtk.NewLabel(title)
		titleLabel.SetXAlign(0)
		subtitle := gtk.NewLabel(preview)
		subtitle.SetXAlign(0)
		subtitle.SetWrap(true)
		card.Append(titleLabel)
		card.Append(subtitle)
		button.SetChild(card)
		button.ConnectClicked(func() { w.openNote(current.ID) })
		w.notesBox.Append(button)
		w.noteItems = append(w.noteItems, button)
	}
}

func (w *Window) appendEmptyMessage(message string) {
	label := gtk.NewLabel(message)
	label.SetWrap(true)
	label.SetMarginTop(18)
	label.SetMarginBottom(18)
	label.SetMarginStart(8)
	label.SetMarginEnd(8)
	w.notesBox.Append(label)
	w.noteItems = append(w.noteItems, label)
}

func (w *Window) createNote() {
	w.menuButton.Popdown()
	id, err := w.store.CreateNote()
	if err != nil {
		w.setStatus("Не удалось создать заметку: " + err.Error())
		return
	}
	w.openNote(id)
}

func (w *Window) openNote(id int64) {
	note, err := w.store.GetNote(id)
	if err != nil {
		w.setStatus("Не удалось открыть заметку: " + err.Error())
		return
	}

	w.currentID = id
	w.loading = true
	w.titleEntry.SetText(note.Title)
	w.textView.Buffer().SetText(note.Content)
	w.loading = false

	w.headerTitle.SetLabel("Редактор")
	w.stack.SetVisibleChildName("editor")
	w.updateNavigation()
	w.refreshPhotos()
	w.setStatus("Сохранение включено · заметка хранится локально")
}

func (w *Window) saveCurrent() {
	if w.loading || w.currentID == 0 || w.textView == nil || w.titleEntry == nil {
		return
	}
	buffer := w.textView.Buffer()
	start, end := buffer.Bounds()
	content := buffer.Text(start, end, true)
	if err := w.store.UpdateNote(w.currentID, w.titleEntry.Text(), content); err != nil {
		w.setStatus("Ошибка сохранения: " + err.Error())
		return
	}
	w.setStatus("Сохранено на устройстве")
}

func (w *Window) insertAtCursor(text string) {
	if w.textView == nil {
		return
	}
	w.textView.Buffer().InsertAtCursor(text)
	w.textView.GrabFocus()
}

func (w *Window) wrapSelection(prefix, suffix, placeholder string) {
	buffer := w.textView.Buffer()
	start, end, selected := buffer.SelectionBounds()
	if selected {
		text := buffer.Text(start, end, true)
		buffer.Delete(start, end)
		buffer.InsertAtCursor(prefix + text + suffix)
	} else {
		buffer.InsertAtCursor(prefix + placeholder + suffix)
	}
	w.textView.GrabFocus()
}

func (w *Window) choosePhoto(_button *gtk.Button) {
	if w.currentID == 0 {
		return
	}
	chooser := gtk.NewFileChooserNative(
		"Добавить фотографию",
		&w.window.Window,
		gtk.FileChooserActionOpen,
		"Добавить",
		"Отмена",
	)
	filter := gtk.NewFileFilter()
	filter.SetName("Изображения")
	filter.AddMimeType("image/jpeg")
	filter.AddMimeType("image/png")
	filter.AddMimeType("image/gif")
	filter.AddMimeType("image/webp")
	filter.AddMimeType("image/bmp")
	chooser.AddFilter(filter)
	chooser.SetSelectMultiple(false)
	chooser.ConnectResponse(func(responseID int) {
		defer chooser.Destroy()
		if responseID != int(gtk.ResponseAccept) {
			return
		}
		file := chooser.File()
		if file == nil {
			return
		}
		path := file.Path()
		if path == "" {
			return
		}
		_, err := w.store.AddPhoto(w.currentID, path)
		if err != nil {
			w.setStatus("Не удалось добавить фото: " + err.Error())
			return
		}
		w.refreshPhotos()
		w.setStatus("Фотография добавлена в заметку")
	})
	chooser.Show()
}

func (w *Window) refreshPhotos() {
	if w.photoGallery == nil || w.currentID == 0 {
		return
	}
	w.photoGallery.RemoveAll()
	photos, err := w.store.ListPhotos(w.currentID)
	if err != nil {
		w.setStatus("Не удалось загрузить фотографии: " + err.Error())
		return
	}
	for _, photo := range photos {
		item := photo
		card := gtk.NewBox(gtk.OrientationVertical, 4)
		picturePath := w.store.PhotoPath(item)
		picture := gtk.NewPictureForFilename(picturePath)
		picture.SetCanShrink(true)
		picture.SetContentFit(gtk.ContentFitContain)
		picture.SetSizeRequest(112, 92)
		card.Append(picture)

		caption := gtk.NewLabel(item.OriginalName)
		caption.SetWrap(true)
		card.Append(caption)

		removeButton := gtk.NewButtonFromIconName("user-trash-symbolic")
		removeButton.SetTooltipText("Убрать фотографию из заметки")
		removeButton.ConnectClicked(func() {
			if err := w.store.RemovePhoto(item.ID); err != nil {
				w.setStatus("Не удалось удалить фото: " + err.Error())
				return
			}
			w.refreshPhotos()
			w.setStatus("Фотография удалена из заметки")
		})
		card.Append(removeButton)
		w.photoGallery.Append(card)
	}
}

func (w *Window) showNotes() {
	w.saveCurrent()
	w.currentID = 0
	w.headerTitle.SetLabel("PocketBoard")
	w.stack.SetVisibleChildName("notes")
	w.updateNavigation()
	w.refreshNotes()
}

func (w *Window) updateNavigation() {
	editing := w.currentID != 0
	w.backButton.SetVisible(editing)
	w.newButton.SetVisible(!editing)
}

func (w *Window) confirmDelete() {
	if w.currentID == 0 {
		w.setStatus("Сначала открой заметку")
		return
	}
	dialog := adw.NewMessageDialog(&w.window.Window, "Удалить заметку?", "Это действие нельзя отменить.")
	dialog.AddResponse("cancel", "Отмена")
	dialog.AddResponse("delete", "Удалить")
	dialog.SetDefaultResponse("cancel")
	dialog.SetCloseResponse("cancel")
	dialog.ConnectResponse(func(response string) {
		if response != "delete" {
			return
		}
		if err := w.store.DeleteNote(w.currentID); err != nil {
			w.setStatus("Не удалось удалить заметку: " + err.Error())
			return
		}
		w.currentID = 0
		w.showNotes()
	})
	dialog.Present(w.window)
}

func (w *Window) exportNotes() {
	notes, err := w.store.ListNotes("")
	if err != nil {
		w.setStatus("Ошибка экспорта: " + err.Error())
		return
	}
	if len(notes) == 0 {
		w.setStatus("Нет заметок для экспорта")
		return
	}
	home, err := os.UserHomeDir()
	if err != nil {
		w.setStatus("Не удалось найти домашнюю папку")
		return
	}
	exportDir := filepath.Join(home, "Documents", "PocketBoard Export")
	if err := os.MkdirAll(exportDir, 0o755); err != nil {
		w.setStatus("Не удалось создать папку экспорта: " + err.Error())
		return
	}

	safe := regexp.MustCompile(`[^\pL\pN._-]+`)
	for _, note := range notes {
		title := strings.TrimSpace(note.Title)
		if title == "" {
			title = fmt.Sprintf("Заметка %d", note.ID)
		}
		filename := strings.Trim(safe.ReplaceAllString(title, "-"), "-._")
		if filename == "" {
			filename = fmt.Sprintf("note-%d", note.ID)
		}
		filename = fmt.Sprintf("%s-%d.md", filename, note.ID)

		var content strings.Builder
		content.WriteString("# ")
		content.WriteString(title)
		content.WriteString("\n\n")
		content.WriteString(strings.TrimSpace(note.Content))
		content.WriteString("\n")

		photos, err := w.store.ListPhotos(note.ID)
		if err == nil && len(photos) > 0 {
			imagesDir := filepath.Join(exportDir, "images")
			if err := os.MkdirAll(imagesDir, 0o755); err == nil {
				for _, photo := range photos {
					source := w.store.PhotoPath(photo)
					imageName := fmt.Sprintf("note-%d-%s", note.ID, filepath.Base(source))
					destination := filepath.Join(imagesDir, imageName)
					if copyFile(source, destination) == nil {
						content.WriteString("\n![")
						content.WriteString(photo.OriginalName)
						content.WriteString("](images/")
						content.WriteString(imageName)
						content.WriteString(")\n")
					}
				}
			}
		}
		if err := os.WriteFile(filepath.Join(exportDir, filename), []byte(content.String()), 0o644); err != nil {
			w.setStatus("Не удалось экспортировать заметку: " + err.Error())
			return
		}
	}
	w.setStatus(fmt.Sprintf("Экспортировано заметок: %d · %s", len(notes), exportDir))
}

func copyFile(source, destination string) error {
	input, err := os.Open(source)
	if err != nil {
		return err
	}
	defer input.Close()

	output, err := os.Create(destination)
	if err != nil {
		return err
	}
	_, copyErr := output.ReadFrom(input)
	closeErr := output.Close()
	if copyErr != nil {
		return copyErr
	}
	return closeErr
}

func (w *Window) openDataFolder() {
	command := exec.Command("xdg-open", w.store.DataDir())
	if err := command.Start(); err != nil {
		w.setStatus("Не удалось открыть папку с данными: " + err.Error())
		return
	}
	w.setStatus("Открыта папка данных PocketBoard")
}

func (w *Window) showAbout() {
	about := adw.NewAboutDialog()
	about.SetApplicationName("PocketBoard")
	about.SetApplicationIcon("io.github.cyhpr.PocketBoard")
	about.SetDeveloperName("Cyhpr")
	about.SetVersion("0.2.0")
	about.SetWebsite("https://github.com/cyhpr/PocketBoard")
	about.SetIssueURL("https://github.com/cyhpr/PocketBoard/issues")
	about.SetLicense("GPL-3.0-or-later")
	about.SetComments("Локальный блокнот для Linux и Phosh. Ваши заметки остаются на устройстве.")
	about.Present(w.window)
}

func (w *Window) setStatus(message string) {
	if w.statusLabel != nil {
		w.statusLabel.SetLabel(message)
	}
}
