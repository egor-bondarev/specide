# Spec IDE

Self-hosted веб-редактор спецификаций поверх обычных `.md` в git. Аналитик пишет в WYSIWYG, в репозиторий попадает чистый markdown; ветки, выборочный коммит, push и pull доступны прямо в браузере.

Архитектура и план версий: [docs/decisions/0005-go-backend.md](docs/decisions/0005-go-backend.md). Прежний прототип на NestJS и Next.js сохранён в ветке `legacy-ts`, его решения описаны в ADR 0001–0004.

## Состояние

Версия 0.2.1: только чтение. Сервер держит зеркало remote-репозитория, отдаёт API и встроенный веб-интерфейс: выбор ветки, дерево `.md`-файлов, документ в визуальном режиме (Milkdown) и в режиме Markdown, свойства из frontmatter, переходы по ссылкам между спеками. Почему Milkdown — ADR 0005, раздел «Round-trip markdown». Авторизации ещё нет.

## Запуск

Нужны Go 1.27+, git, Node.js 22+ и pnpm 10.

```sh
make run
```

Команда собирает фронт, встраивает его в бинарник и запускает сервер на `127.0.0.1:8080`. По умолчанию remote — сам этот репозиторий. Интерфейс: http://127.0.0.1:8080.

Разработка фронта с горячей перезагрузкой: сервер на `:8080` плюс

```sh
make dev-web
```

Vite на http://127.0.0.1:5173 проксирует `/api` на Go.

API напрямую:

```sh
curl -s localhost:8080/api/branches
curl -s 'localhost:8080/api/files?branch=main'
curl -s 'localhost:8080/api/file?branch=main&path=README.md'
```

Конфигурация через окружение:

| Переменная | По умолчанию | Назначение |
|---|---|---|
| `SPECIDE_REMOTE_URL` | обязательна (`make run` подставляет этот репозиторий) | SSH- или HTTPS-адрес remote, либо локальный путь |
| `SPECIDE_SSH_KEY_PATH` | ключи пользователя сервера | Приватный ключ для SSH-remote |
| `SPECIDE_DATA_DIR` | `data` | Зеркало, позже клоны пользователей и база |
| `SPECIDE_LISTEN` | `127.0.0.1:8080` | Адрес HTTP-сервера |
| `SPECIDE_FETCH_INTERVAL` | `1m` | Как часто зеркало забирает изменения remote |

## Контракт и Bruno

Контракт API — [api/openapi.yaml](api/openapi.yaml). Из него генерируются серверный код, Go-клиент для тестов и TypeScript-типы фронта:

```sh
make generate
```

Коллекция Bruno лежит в [api/bruno](api/bruno). Её можно открыть в приложении Bruno или прогнать против запущенного сервера:

```sh
make bruno
```

Тест `api/contract_test.go` падает, если для операции из `openapi.yaml` нет запроса в коллекции или запрос вызывает несуществующую операцию.

## Тесты

```sh
make test   # Go-тесты с детектором гонок, проверка типов и тесты фронта
make fuzz   # фаззинг проверки путей, 30 секунд
```

Go-тесты не ходят в сеть: remote — временный bare-репозиторий, хелперы в [internal/testutil](internal/testutil).

## Spike редактора

Стенд проверяет, как WYSIWYG-кандидаты (TipTap, Milkdown, MDXEditor) сохраняют markdown при открытии и сохранении без правок, с отдельным слоем сохранения исходника и без него:

```sh
make spike
SPIKE_CORPUS=/path/to/specs make spike   # добавить реальные спеки
```

Отчёт пишется в [web/spike/report.md](web/spike/report.md), сериализованные файлы — в `web/spike/out/`.

## Устройство

| Путь | Что там |
|---|---|
| `cmd/specide` | Точка входа, `specide serve` |
| `internal/config` | Конфигурация из окружения |
| `internal/httpapi` | Сгенерированный роутинг и хендлеры |
| `internal/apiclient` | Сгенерированный клиент для тестов |
| `internal/gitservice` | Вызов git CLI, зеркало, проверка имён веток |
| `internal/pathguard` | Проверка путей из запросов |
| `internal/testutil` | Тестовые хелперы |
| `internal/webui` | Встраивание и раздача собранного фронта |
| `api` | OpenAPI, конфиги генератора, коллекция Bruno |
| `web` | React + Vite; `web/src/markdown` — frontmatter, ссылки и слой сохранения исходника; `web/spike` — стенд round-trip |
