# Начало работы

[GitMate](../../README.ru.md) · [English](../en/getting-started/installation.md) · **Русский**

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

Для сборки требуются Git, Make и Go 1.26.0 или новее. Если репозиторий уже клонирован, выполните две последние команды из его корневого каталога.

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

## Как открыть существующие репозитории

Для работы с локальными копиями укажите в `workspaces` файла `config.yaml` папки, в которых они находятся. По умолчанию GitMate сканирует `~/GIT`. Если копия лежит в `~/code/team/api`, укажите `~/code` или `~/code/team`. Поиск начинается с вложенных папок рабочей области.

```yaml
version: 1
workspaces:
  - name: work
    path: ~/code
    default: true
```

Выполните `gitmate check-config`, запустите `gitmate` и откройте `:local`. Если вы добавили репозиторий на диск во время работы GitMate, откройте `:workspaces`, выберите область и нажмите `s`. Подробнее о нескольких копиях и переносе папок в разделе [Рабочие области](workspace.md).

## Подключение источника

Закройте GitMate перед правкой `config.yaml`. В примере ниже указаны две рабочие области и оба сервиса. Сохраните свои пути к рабочим областям, добавьте только нужные сервисы и замените пример адреса GitLab.

```yaml
version: 1
workspaces:
  - name: work
    path: ~/GIT/work
    default: true
  - name: personal
    path: ~/GIT/personal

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

Для загрузки каталога и [избранного](starred.md) GitMate использует токены API. Для чтения звёздочек с GitHub дайте fine-grained токену пользовательское разрешение **Starring** на чтение. Операции Clone, Fetch и Pull используют учётные данные системного Git. Для `ssh` загрузите ключ в SSH-агент. Для `https` настройте менеджер учётных данных Git для работы без интерактивного запроса.

## Первая загрузка каталога

```sh
gitmate check-config
gitmate
```

`check-config` проверяет локальные настройки. Чтобы проверить доступ к API и получить проекты, нажмите `r` в каталоге. В панели **[2]** видно состояние каждого источника. Удалённые проекты появятся после первого успешного обновления. GitMate сопоставит уже найденные копии с проектами по адресам `origin`.

## Клонирование репозитория

1. Нажмите `/`, введите часть имени и нажмите `Enter`. Отметьте репозиторий пробелом. Курсор останется на этой строке.
2. Нажмите `c`. Если рабочих областей несколько, выберите нужную стрелками `↑` или `↓` и нажмите `Enter`.
3. Выберите вариант пути или нажмите `e` и введите относительный путь. Дерево папок обновляется по мере ввода. Для перехода между секциями используйте `Tab`.
4. Проверьте путь. Перейдите на кнопку клонирования и нажмите `Enter` или щёлкните по ней мышью. Следите за ходом операции в панели **[4] Операции**.
5. Нажмите на вкладку **Локальные** или введите `:local` и нажмите `Enter`. Перейдите к локальной копии и нажмите `e`, чтобы открыть её в редакторе.

[Рабочие области и пути](workspace.md) · [Горячие клавиши](keyboard-shortcuts.md) · [Решение проблем](troubleshooting.md)
