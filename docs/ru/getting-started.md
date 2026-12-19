# Начало работы

[GitMate](../../README.ru.md) · [English](../en/getting-started.md) · **Русский**

## Установка через Homebrew

Репозиторий GitMate служит tap для Homebrew. Укажите полный URL, поскольку репозиторий называется `gitmate`. Homebrew установит готовую программу для macOS или Linux на arm64 или amd64. Устанавливать Go не требуется. Пока в [Casks](../../Casks) нет `gitmate.rb`, используйте сборку из исходников ниже.

```sh
brew tap dvragulin/gitmate https://github.com/dvragulin/gitmate.git
brew install --cask dvragulin/gitmate/gitmate
gitmate --version
```

После выхода новой версии обновите GitMate следующими командами.

```sh
brew update
brew upgrade --cask dvragulin/gitmate/gitmate
```

Чтобы удалить программу и отключить tap, выполните следующие команды.

```sh
brew uninstall --cask dvragulin/gitmate/gitmate
brew untap dvragulin/gitmate
```

## Сборка из исходников

Для сборки требуются Git, Make и Go 1.23 или новее. Если репозиторий уже клонирован, выполните две последние команды из его корневого каталога.

```sh
git clone https://github.com/dvragulin/gitmate.git
cd gitmate
make build
export PATH="$PWD/bin:$PATH"
```

Изменение `PATH` действует в текущем сеансе терминала. Для установки в каталог исполняемых файлов Go выполните `go install ./cmd/gitmate`.

## Первый запуск

```sh
gitmate init
```

Команда `init` выводит путь к каталогу настроек. По умолчанию это `~/.config/gitmate`. Если задана переменная `XDG_CONFIG_HOME`, GitMate использует `$XDG_CONFIG_HOME/gitmate`.

## Подключение источника

Откройте `config.yaml` в каталоге, указанном в выводе команды `init`. Для новой установки подойдёт пример ниже. Оставьте только нужные сервисы и замените адрес GitLab. Если проектам уже назначены пути, сохраните названия их категорий и источников.

```yaml
version: 1
workspace:
  root: ~/GIT
  categories: [work, personal]

gitlab:
  instances:
    - name: gitlab
      url: https://gitlab.example.com
      token_env: GITMATE_GITLAB_TOKEN
      clone_protocol: ssh

github:
  instances:
    - name: github
      token_env: GITMATE_GITHUB_TOKEN
      clone_protocol: ssh
```

Задайте токены в переменных окружения оболочки, из которой запускается GitMate. В YAML указывается **имя переменной**. Для разового ввода в Bash или Zsh выполните `read -rs GITMATE_GITHUB_TOKEN`, вставьте токен, нажмите Enter и выполните `export GITMATE_GITHUB_TOKEN`. При необходимости повторите для `GITMATE_GITLAB_TOKEN`.

Для загрузки каталога GitMate использует токены API. Операции Clone, Fetch и Pull используют учётные данные системного Git. Для `ssh` загрузите ключ в SSH-агент. Для `https` настройте менеджер учётных данных Git для работы без интерактивного запроса.

## Первая загрузка каталога

```sh
gitmate check-config
gitmate
```

`check-config` проверяет локальные настройки. Чтобы проверить доступ к API и получить проекты, нажмите `r` в каталоге. В панели **[2]** видно состояние каждого источника. До первой успешной загрузки каталог может быть пустым.

## Клонирование репозитория

1. Нажмите `/`, введите часть имени и нажмите `Enter`. Отметьте репозиторий пробелом. Курсор может перейти на следующую строку. Проверьте счётчик выделенных проектов.
2. Нажмите `c`. Если путь ещё не назначен, выберите категорию и нажмите `Enter`.
3. Сохраните полный путь или стрелками `↑` и `↓` выберите начало пути, которое нужно убрать. Нажмите `]` для предпросмотра и `[` для возврата.
4. Проверьте путь и подтвердите действие. Ход операции отображается в панели **[4] Операции**.
5. Нажмите на вкладку **Локальные** или введите `:local` и нажмите `Enter`. Перейдите к локальной копии и нажмите `e`, чтобы открыть её в редакторе.

[Рабочая папка и пути](workspace.md) · [Горячие клавиши](keyboard-shortcuts.md) · [Решение проблем](troubleshooting.md)
