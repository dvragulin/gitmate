# Оформление и сочетания клавиш

[GitMate](../../README.ru.md) · [English](../en/configuration/themes.md) · **Русский**

Откройте `:settings`. Переключайте вкладки клавишами `[` и `]`, выбирайте строку стрелками `↑` и `↓`, меняйте значение через `←` и `→`. Нажмите `Ctrl+S` для сохранения или `Esc` для отмены. Чтобы включить русский интерфейс, выберите **General → Language → Русский**. Команды и фильтры поиска сохраняют исходные названия.

На вкладке «Оформление» можно отключить полосу прокрутки на рамке (`ui.showScrollbar`). В общих настройках можно отключить расчёт размера папки под курсором (`ui.groupDiskUsage`). Обе настройки по умолчанию включены. Начальная проверка локальных копий выполняется независимо от них.

## Темы

В настройках оформления доступны `default`, `catppuccin-mocha`, `dracula`, `gruvbox-dark`, `nord` и `tokyo-night`. По умолчанию в режиме `auto` GitMate ищет тему K9s. Каталог настроек и имя темы можно указать через `K9S_CONFIG_DIR` и `K9S_SKIN`. Если вместо значков видны квадраты, переключите `nerd` на `unicode` или `"off"`.

Чтобы создать свою тему, скопируйте [forest.yaml](../../examples/themes/forest.yaml) в `themes/forest.yaml` внутри [каталога настроек](configuration.md). Выберите тему `forest`. См. [пример настроек](../../examples/config.yaml) и [встроенные палитры](../../themes/README.ru.md).

Отдельные цвета можно изменить на вкладке цветов или в `config.yaml`. Цвета текущей строки и выделенных репозиториев настраиваются отдельно.

```yaml
ui:
  language: ru
  skin: nord
  icons: unicode
  tabs: [projects, local, remote, starred, hidden, outdated, issues]
  defaultTree: true
  compactFolders: true
  treeGuides: true
  highlightTreePath: true
  enableMouse: true
  theme:
    accent: "#85d9b1"
    cursorBg: "#354d46"
    projectFocusFg: "#92e6a8"
    selectedBg: "#273c36"
    selectedFg: "#abe6c8"
```

## Колонки, псевдонимы команд и горячие клавиши

В `:columns` пробел переключает видимость колонки, `J` и `K` меняют порядок. Сохраните изменения через `Ctrl+S`. Дополнительные файлы ниже располагаются рядом с `config.yaml`. Каждый блок нужно поместить в отдельный файл.

**`views.yaml`** задаёт колонки для вкладки проектов. `INSTANCE` соответствует источнику, `STATUS` — состоянию. Если настроена одна рабочая область, GitMate автоматически скрывает колонку `WORKSPACE`.

```yaml
views:
  projects:
    columns: [PROJECT, BRANCH, GIT, INSTANCE, WORKSPACE, STATUS]
```

**`aliases.yaml`** позволяет командой `:work` открыть назначенные пути в рабочей области `work`.

```yaml
aliases:
  work: workspace work
```

**`hotkeys.yaml`** назначает открытие очереди на `Shift+1` (`!` в американской раскладке).

```yaml
hotKeys:
  queue:
    shortCut: Shift-1
    command: queue
```

[Горячие клавиши по умолчанию](keyboard-shortcuts.md) · [Команды и фильтры](search.md)
