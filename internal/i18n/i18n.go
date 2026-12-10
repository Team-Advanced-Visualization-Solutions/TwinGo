// Package i18n provides localized user-visible strings for the TwinGo
// interface. The application language is selected at startup via the -lang
// command-line flag (ru or en) and threaded through the models as an
// immutable *Strings bundle.
package i18n

import "strings"

// Lang identifies a supported UI language.
type Lang string

// Supported language codes.
const (
	Ru Lang = "ru"
	En Lang = "en"
)

// Strings holds every user-visible string of one language. Format templates
// keep the % verbs identical across languages.
type Strings struct {
	// Main function-key bar (F-keys).
	FnHelp, FnMenu, FnView, FnEdit, FnCopy, FnRenMov, FnMkdir, FnDelete, FnQuit string

	// Viewer function-key bar.
	VkScroll, VkPage, VkTopBottom, VkClose, VkWrapOn, VkWrapOff string

	// Editor function-key bar.
	EdSave, EdSearch, EdExternalEditor, EdExit string

	// Editor search prompt and status messages.
	EdSearchPrompt      string // search input prompt, ends with a space
	EdEmptyQuery        string
	EdFound             string // "Found %q at line %d"
	EdNotFound          string // "Not found: %s"
	EdSaveUnavailable   string
	EdSaveFailed        string // "Save failed: %v"
	EdSaved             string // "Saved"
	EdExternalFailed    string // "External editor: %v"
	EdExternalNeedsPath string
	EdExternalFinished  string
	EdReloadFailed      string // "Reload failed: %v"
	EdReloaded          string
	EdUnsaved           string // exit confirmation prompt
	EdDirtyMarker       string // shown in the title line when the buffer is dirty

	// Modal titles.
	TitleHelp, TitleMenu, TitleView, TitleCopy, TitleRename, TitleMkdir, TitleDelete, TitleFilter string

	// Menu entries.
	MenuHiddenFiles      string // "Hidden files: %s"
	MenuOn, MenuOff      string
	MenuFilter, MenuExit string

	// Top menu bar sections (F9 dropdown).
	MenuLeftPanel, MenuFile, MenuCommand, MenuOptions, MenuRightPanel string

	// F9 dropdown items.
	MnListFiles, MnQuickView, MnInfo, MnTree, MnListFormat, MnSortOrder  string
	MnFilterItem, MnEncoding, MnRefresh                                  string
	MnDirTree, MnFileSearch, MnSwapPanels, MnCompareDirs, MnToggleHidden string
	MnConfiguration, MnAppearance, MnSaveSettings                        string
	MnViewItem, MnEditItem, MnCopyItem, MnRenameItem                     string
	MnMkdirItem, MnDeleteItem, MnQuitItem                                string

	// F9 feedback messages.
	MnNotSupported                                string
	MnFormatFull, MnFormatShort                   string
	MnSortName, MnSortExt, MnSortSize, MnSortDate string

	// Confirmation prompts and completion messages.
	CopyPrompt   string // "Copy %d item(s) to %s?"
	CopyDone     string // "Copied %d item(s)"
	DeletePrompt string // "Delete %d item(s)? This cannot be undone."
	DeleteDone   string // "Deleted %d item(s)"

	// Panel summary line.
	SelectedCount string // "%d selected"

	// Viewer fallback shown for binary files.
	BinaryPreview string // "Binary file: %s\nSize: %d bytes\nModified: %s\n\nNo textual preview available."

	// F1 help window content.
	HelpText string

	// Errors surfaced in the status line.
	ErrRegularOnly   string
	ErrArchiveEdit   string
	ErrBinaryEdit    string
	ErrNestedArchive string
	ErrArchiveRename string
	ErrArchiveMkdir  string
	ErrArchiveDelete string
}

var ru = &Strings{
	FnHelp: "Справка", FnMenu: "Меню", FnView: "Просмотр", FnEdit: "Правка",
	FnCopy: "Копия", FnRenMov: "Перем/Переим", FnMkdir: "Каталог", FnDelete: "Удалить",
	FnQuit: "Выход",

	VkScroll: "Прокрутка", VkPage: "Страница", VkTopBottom: "Верх/низ", VkWrapOn: "Перенос: вкл", VkWrapOff: "Перенос: выкл", VkClose: "Закрыть",

	EdSave: "Сохранить", EdSearch: "Поиск", EdExternalEditor: "Внешний редактор", EdExit: "Выход",

	EdSearchPrompt:      "Поиск: ",
	EdEmptyQuery:        "Пустой запрос",
	EdFound:             "Найдено %q на строке %d",
	EdNotFound:          "Не найдено: %s",
	EdSaveUnavailable:   "Сохранение недоступно для этого файла",
	EdSaveFailed:        "Ошибка сохранения: %v",
	EdSaved:             "Сохранено",
	EdExternalFailed:    "Внешний редактор: %v",
	EdExternalNeedsPath: "Внешнему редактору нужен реальный путь к файлу",
	EdExternalFinished:  "Внешний редактор завершён",
	EdReloadFailed:      "Ошибка перезагрузки: %v",
	EdReloaded:          "Перезагружено после внешнего редактора",
	EdUnsaved:           "Несохранённые изменения. Выйти без сохранения? (y/n)",
	EdDirtyMarker:       "Изменён",

	TitleHelp: "Справка", TitleMenu: "Меню", TitleView: "Просмотр", TitleCopy: "Копирование",
	TitleRename: "Переименование / перемещение", TitleMkdir: "Создание каталога",
	TitleDelete: "Удаление", TitleFilter: "Фильтр",

	MenuHiddenFiles: "Скрытые файлы: %s", MenuOn: "вкл", MenuOff: "выкл",
	MenuFilter: "Фильтр", MenuExit: "Выход",

	MenuLeftPanel: "Левая панель", MenuFile: "Файл", MenuCommand: "Команда",
	MenuOptions: "Настройки", MenuRightPanel: "Правая панель",

	MnListFiles: "Список файлов", MnQuickView: "Быстрый просмотр", MnInfo: "Информация",
	MnTree: "Дерево", MnListFormat: "Формат списка...", MnSortOrder: "Порядок сортировки...",
	MnFilterItem: "Фильтр...", MnEncoding: "Выбор кодировки...", MnRefresh: "Обновить",

	MnDirTree: "Дерево каталогов", MnFileSearch: "Поиск файла", MnSwapPanels: "Переставить панели",
	MnCompareDirs: "Сравнить каталоги", MnToggleHidden: "Показать/скрыть скрытые файлы",

	MnConfiguration: "Конфигурация...", MnAppearance: "Внешний вид / Тема...", MnSaveSettings: "Сохранить настройки",

	MnViewItem: "Просмотр", MnEditItem: "Правка", MnCopyItem: "Копирование",
	MnRenameItem: "Переименование/перемещение", MnMkdirItem: "Создание каталога",
	MnDeleteItem: "Удаление", MnQuitItem: "Выход",

	MnNotSupported: "не поддерживается в этой версии",
	MnFormatFull:   "полный", MnFormatShort: "краткий",
	MnSortName: "имя", MnSortExt: "расширение", MnSortSize: "размер", MnSortDate: "дата",

	CopyPrompt:   "Копировать %d эл. в %s?",
	CopyDone:     "Скопировано %d эл.",
	DeletePrompt: "Удалить %d эл.? Это действие необратимо.",
	DeleteDone:   "Удалено %d эл.",

	SelectedCount: "%d выбрано",

	BinaryPreview: "Бинарный файл: %s\nРазмер: %d байт\nИзменён: %s\n\nТекстовый предпросмотр недоступен.",

	HelpText: `TwinGo - файловый менеджер в стиле Norton Commander

Навигация
  Up/Down, k/j   перемещение курсора      Tab      переключение панели
  Enter          открыть каталог/архив    Backspace уровень вверх

Выделение
  Insert/Space   переключить выделение    Esc      снять выделение

Файлы
  F3 просмотр   F4 правка   F5 копия   F6 переименование/перенос
  F7 каталог    F8 удаление Shift+F4 внешний редактор (в редакторе)

Командная строка
  Печатные клавиши вводятся в нижнюю командную строку;
  Enter выполняет её в каталоге активной панели, любая клавиша закрывает вывод.

Прочее
  / фильтр   Ctrl+H скрытые файлы   Ctrl+O оболочка
  F9 верхнее меню    F10/ Ctrl+C выход`,

	ErrRegularOnly:   "редактор открывает только обычные файлы",
	ErrArchiveEdit:   "редактирование внутри архива не поддерживается",
	ErrBinaryEdit:    "бинарные файлы нельзя редактировать",
	ErrNestedArchive: "вложенные архивы не поддерживаются",
	ErrArchiveRename: "переименование внутри архива не поддерживается",
	ErrArchiveMkdir:  "создание каталогов внутри архива не поддерживается",
	ErrArchiveDelete: "удаление внутри архива не поддерживается",
}

var en = &Strings{
	FnHelp: "Help", FnMenu: "Menu", FnView: "View", FnEdit: "Edit",
	FnCopy: "Copy", FnRenMov: "RenMov", FnMkdir: "Mkdir", FnDelete: "Delete",
	FnQuit: "Quit",

	VkScroll: "Scroll", VkPage: "Page", VkTopBottom: "Top/Bottom", VkWrapOn: "Wrap: on", VkWrapOff: "Wrap: off", VkClose: "Close",

	EdSave: "Save", EdSearch: "Search", EdExternalEditor: "External editor", EdExit: "Exit",

	EdSearchPrompt:      "Search: ",
	EdEmptyQuery:        "Empty search query",
	EdFound:             "Found %q at line %d",
	EdNotFound:          "Not found: %s",
	EdSaveUnavailable:   "Save is not available for this file",
	EdSaveFailed:        "Save failed: %v",
	EdSaved:             "Saved",
	EdExternalFailed:    "External editor: %v",
	EdExternalNeedsPath: "External editor requires a real file path",
	EdExternalFinished:  "External editor finished",
	EdReloadFailed:      "Reload failed: %v",
	EdReloaded:          "Reloaded after external editor",
	EdUnsaved:           "Unsaved changes. Exit without saving? (y/n)",
	EdDirtyMarker:       "Modified",

	TitleHelp: "Help", TitleMenu: "Menu", TitleView: "View", TitleCopy: "Copy",
	TitleRename: "Rename / Move", TitleMkdir: "Create directory",
	TitleDelete: "Delete", TitleFilter: "Filter",

	MenuHiddenFiles: "Hidden files: %s", MenuOn: "on", MenuOff: "off",
	MenuFilter: "Filter", MenuExit: "Exit",

	MenuLeftPanel: "Left panel", MenuFile: "File", MenuCommand: "Command",
	MenuOptions: "Options", MenuRightPanel: "Right panel",

	MnListFiles: "File list", MnQuickView: "Quick view", MnInfo: "Info",
	MnTree: "Tree", MnListFormat: "List format...", MnSortOrder: "Sort order...",
	MnFilterItem: "Filter...", MnEncoding: "Choose encoding...", MnRefresh: "Refresh",

	MnDirTree: "Directory tree", MnFileSearch: "File search", MnSwapPanels: "Swap panels",
	MnCompareDirs: "Compare directories", MnToggleHidden: "Show/hide hidden files",

	MnConfiguration: "Configuration...", MnAppearance: "Appearance / Theme...", MnSaveSettings: "Save settings",

	MnViewItem: "View", MnEditItem: "Edit", MnCopyItem: "Copy",
	MnRenameItem: "Rename/Move", MnMkdirItem: "Create directory",
	MnDeleteItem: "Delete", MnQuitItem: "Quit",

	MnNotSupported: "not supported in this version",
	MnFormatFull:   "full", MnFormatShort: "short",
	MnSortName: "name", MnSortExt: "extension", MnSortSize: "size", MnSortDate: "date",

	CopyPrompt:   "Copy %d item(s) to %s?",
	CopyDone:     "Copied %d item(s)",
	DeletePrompt: "Delete %d item(s)? This cannot be undone.",
	DeleteDone:   "Deleted %d item(s)",

	SelectedCount: "%d selected",

	BinaryPreview: "Binary file: %s\nSize: %d bytes\nModified: %s\n\nNo textual preview available.",

	HelpText: `TwinGo - Norton Commander style file manager

Navigation
  Up/Down, k/j   move the cursor        Tab      switch panel
  Enter          open directory/archive Backspace up one level

Selection
  Insert/Space   toggle selection       Esc      clear selection

Files
  F3 view   F4 edit   F5 copy   F6 rename/move
  F7 mkdir  F8 delete Shift+F4 external editor (in editor)

Command line
  Printable keys type into the bottom command line;
  Enter runs it in the active panel directory, any key closes output.

Other
  / filter   Ctrl+H hidden files   Ctrl+O shell
  F9 top menu    F10/ Ctrl+C quit`,

	ErrRegularOnly:   "editor opens regular files only",
	ErrArchiveEdit:   "editing inside an archive is not supported",
	ErrBinaryEdit:    "binary files cannot be edited",
	ErrNestedArchive: "nested archives are not supported",
	ErrArchiveRename: "renaming inside an archive is not supported",
	ErrArchiveMkdir:  "creating directories inside an archive is not supported",
	ErrArchiveDelete: "deleting inside an archive is not supported",
}

// T returns the string bundle for a language, defaulting to Russian for
// unknown values.
func T(lang Lang) *Strings {
	if lang == En {
		return en
	}
	return ru
}

// Parse converts a command-line language code into a Lang. It accepts the
// exact codes ru and en (case-insensitive, surrounding spaces allowed) and
// reports whether the value is supported.
func Parse(s string) (Lang, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case string(Ru):
		return Ru, true
	case string(En):
		return En, true
	default:
		return "", false
	}
}
