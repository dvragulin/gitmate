# Разработка

[GitMate](../../README.ru.md) · [English](../en/development.md) · **Русский**

Перед публикацией запустите `bash scripts/check-publication.sh` с установленными Python 3 и [Gitleaks](https://github.com/gitleaks/gitleaks) 8.30.1. CI выводит только тип сбоя. Локально `python3 scripts/check-paths.py` показывает файл и номер строки. Проверка охватывает текущие файлы. Отдельно проверяйте историю Git и изображения. Для снимков экрана используйте `gitmate demo`.

## Сборка и тесты

Для сборки требуются Git, Make, Go 1.23 или новее и компилятор C для проверки гонок данных. Выполняйте команды из корня репозитория.

```sh
make build
./bin/gitmate --version
go test ./internal/tui ./internal/config
make check
```

`make build` создаёт `bin/gitmate` с отключённым CGO и при наличии данных Git встраивает результат `git describe --tags --always --dirty`. Команда `make check` запускает форматирование, vet, тесты, проверку гонок и сборку. Форматирование может изменить файлы Go. После проверки посмотрите `git diff`.

## Публикация на GitHub

[CI and release](../../.github/workflows/ci.yml) запускается для pull request, при отправке изменений в `master` или `main` и вручную через вкладку Actions. Эти запуски проверяют код и сохраняют артефакт `gitmate` на семь дней. Тестовая версия имеет вид `0.0.0-dev.<коммит>`. Для проверки такой сборки используйте архив с бинарным файлом. Homebrew Cask скачивает файлы по ссылкам опубликованного релиза.

Для публикации отправьте новый тег проверенного коммита. Замените версию из примера на нужную.

```sh
git tag -a v1.2.3 -m "GitMate 1.2.3"
git push origin v1.2.3
```

Релиз создаётся только при отправке тега формата `vMAJOR.MINOR.PATCH`. Задача публикации использует встроенный `GITHUB_TOKEN` с правом `contents: write`. Личный токен и отдельный репозиторий Homebrew не требуются. [GoReleaser](../../.goreleaser.yaml) собирает архивы для macOS и Linux на amd64 и arm64, пакеты Debian и Arch Linux, Homebrew Cask и архив исходников. Скачайте все файлы релиза в один каталог и проверьте их командой `shasum -a 256 -c checksums.txt`.

Для установки через Homebrew скачайте `gitmate.rb` из релиза, один раз создайте локальный tap и скопируйте в него файл.

```sh
brew tap-new --no-git local/gitmate
casks="$(brew --repository local/gitmate)/Casks"
mkdir -p "$casks"
cp gitmate.rb "$casks/"
brew install --cask local/gitmate/gitmate
```

Для обновления замените файл и выполните `brew upgrade --cask local/gitmate/gitmate`. Файлы публикуются только в GitHub Releases. Публикация в общем каталоге Homebrew, репозитории APT и AUR не предусмотрена.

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
