<p align="center">
  <a href=".media/GitMate-F-terminal-light.png#gh-light-mode-only"><img src=".media/GitMate-F-terminal-light.png" alt="Логотип GitMate" width="700"></a>
  <a href=".media/GitMate-F-terminal-dark.png#gh-dark-mode-only"><img src=".media/GitMate-F-terminal-dark.png" alt="Логотип GitMate" width="700"></a>
</p>

[English](README.md) · **Русский**

Терминальный интерфейс для поиска, клонирования, организации и синхронизации Git-репозиториев в GitLab и GitHub.

[Быстрый старт](docs/ru/getting-started.md) · [Горячие клавиши](docs/ru/keyboard-shortcuts.md) · [Настройка](docs/ru/configuration.md) · [Лицензия MIT](LICENSE)

## Что такое GitMate?

GitMate объединяет проекты с нескольких серверов GitLab и из нескольких учётных записей GitHub в одном каталоге. В нём отображаются источник проекта, путь к локальной копии, текущая ветка и состояние репозитория. Операции Clone, Fetch и Pull можно выполнять для одного или нескольких выбранных репозиториев.

![Дерево проектов и ход операций в деморежиме GitMate](.media/GitMate-demo.png)

Запустите `gitmate demo --language ru`, чтобы посмотреть интерфейс на вымышленных проектах. Деморежим работает без токенов, не читает пользовательский каталог и не выполняет операции Git. Для выхода нажмите `q`.

Вкладка **Проекты** показывает структуру групп на сервере, а **Локальные** — структуру папок на диске. В примере ниже репозиторию назначена категория `work`, а из локального пути исключён префикс `acme/platform`.

```text
Проекты      gitlab/acme/platform/services/billing
Локальные    ~/GIT/work/services/billing
```

При разработке интерфейса использованы идеи из проектов [Lazygit](https://github.com/jesseduffield/lazygit) и [K9s](https://github.com/derailed/k9s). ❤️

## Установка

### Homebrew

Репозиторий GitMate одновременно служит tap для Homebrew. На macOS и Linux подключите его один раз, указав полный URL. Установка через Homebrew доступна с первого стабильного релиза. Если в [Casks](Casks) ещё нет `gitmate.rb`, соберите программу из исходников по инструкции ниже.

```sh
brew tap dvragulin/gitmate https://github.com/dvragulin/gitmate.git
brew install --cask dvragulin/gitmate/gitmate
gitmate --version
```

Для обновления выполните `brew update`, затем `brew upgrade --cask dvragulin/gitmate/gitmate`.

### Сборка из исходников

Понадобятся Git, Make и Go 1.23 или новее. Последняя команда добавит собранную программу в `PATH` текущего сеанса терминала.

```sh
git clone https://github.com/dvragulin/gitmate.git
cd gitmate
make build
export PATH="$PWD/bin:$PATH"
```

## Быстрый старт

```sh
gitmate init
```

1. Откройте `config.yaml` в каталоге, указанном в выводе команды `init`. Настройте [источник GitLab или GitHub](docs/ru/getting-started.md) и сохраните токен в переменной окружения, имя которой указано в `token_env`.
2. Проверьте конфигурацию командой `gitmate check-config`, затем запустите `gitmate`.
3. Нажмите `r` для обновления каталога. При запуске GitMate отображает сохранённые данные. Источники с устаревшими данными обновляются в фоне. Для новых источников первое автоматическое обновление по умолчанию запускается через 15 минут.
4. Нажмите `/`, введите имя проекта и нажмите `Enter`. Выделите репозиторий пробелом, нажмите `c` и проверьте путь перед подтверждением клонирования.

На главном экране `?` открывает справку по клавишам, `:` — список команд, `q` завершает работу. Чтобы включить русский интерфейс, откройте `:settings`, выберите **Language → Русский** и сохраните изменения сочетанием `Ctrl+S`.

## Документация

| Руководство | Содержание |
| --- | --- |
| [Начало работы](docs/ru/getting-started.md) | Установка, обновление, подключение источника и первое клонирование |
| [Горячие клавиши](docs/ru/keyboard-shortcuts.md) | Навигация, выделение групп, мышь и меню действий |
| [Рабочая папка](docs/ru/workspace.md) | Категории, предпросмотр путей, перенос и удаление локальных копий |
| [Поиск и команды](docs/ru/search.md) | Синтаксис запросов, фильтры и список команд |
| [Синхронизация](docs/ru/synchronization.md) | Discovery, Fetch, Pull, отслеживание веток и обозначения состояний |
| [Настройка](docs/ru/configuration.md) | Источники, расписание, внешние программы и локальные файлы |
| [Оформление](docs/ru/appearance.md) | Темы, цвета, колонки и сочетания клавиш |
| [Решение проблем](docs/ru/troubleshooting.md) | Ошибки загрузки проектов, проблемы с доступом и прерванные операции |
| [Разработка](docs/ru/development.md) | Устройство приложения, тесты и проверка сборки |
