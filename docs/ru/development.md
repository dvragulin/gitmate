# Разработка

[Gitmate](../../README.ru.md) · [English](../en/development.md) · **Русский**

## Сборка и тесты

Для сборки требуются Git, Make, Go 1.23 или новее и компилятор C для проверки гонок данных. Выполняйте команды из корня репозитория.

```sh
make build
./bin/gitmate --version
go test ./internal/tui ./internal/config
make check
```

`make build` создаёт `bin/gitmate` с отключённым CGO и при наличии данных Git встраивает результат `git describe --tags --always --dirty`. Команда `make check` запускает форматирование, vet, тесты, проверку гонок и сборку. Форматирование может изменить файлы Go. После проверки посмотрите `git diff`.

## Отдельная конфигурация для проверки

```sh
(
  set -e
  temp="$(mktemp -d)"
  HOME="$(cd "$temp" && pwd -P)"
  export HOME
  export XDG_CONFIG_HOME="$HOME/.config"
  ./bin/gitmate init
  ./bin/gitmate check-config
)
```

В дочерней оболочке и настройки, и рабочая папка по умолчанию (`~/GIT`) находятся во временном каталоге. В macOS `pwd -P` раскрывает символьные ссылки в пути. Чтобы проверить интерфейс в этом же окружении, добавьте `./bin/gitmate` перед закрывающей скобкой.

## Структура проекта

| Расположение | Назначение |
| --- | --- |
| [cmd/gitmate](../../cmd/gitmate) | Запуск CLI, инициализация и проверка настроек |
| [internal/tui](../../internal/tui) | Обработка ввода в Bubble Tea, отрисовка через Lip Gloss, темы и переводы |
| [internal/app](../../internal/app) | Данные для интерфейса, фоновые обновления и операции с репозиториями |
| [internal/discovery](../../internal/discovery) | Клиенты API GitLab и GitHub |
| [internal/domain](../../internal/domain) и [internal/storage](../../internal/storage) | Общие типы, каталог SQLite и записи о задачах |
| [internal/workspace](../../internal/workspace) | Планирование путей, назначения и журналы восстановления |
| [internal/git](../../internal/git) и [internal/scheduler](../../internal/scheduler) | Процессы Git, параллельность, отмена и порядок выполнения задач |
| [internal/config](../../internal/config), [internal/tools](../../internal/tools) и [internal/logging](../../internal/logging) | Настройки, внешние программы и журналы |
| [themes](../../themes) | Встроенные палитры YAML |

В интеграционных тестах используйте локальные HTTP-серверы и временные Git-репозитории. При изменении интерфейса проверьте оба языка, узкий терминал и клавиши в каждой затронутой панели. Обновляйте справочники клавиш на [русском](keyboard-shortcuts.md) и [английском](../en/keyboard-shortcuts.md) одновременно.
