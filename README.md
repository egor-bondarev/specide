# Spec IDE

Self-hosted веб-редактор спецификаций поверх обычных `.md` в git. Аналитик пишет в WYSIWYG, в репозиторий попадает чистый markdown; ветки, выборочный коммит, push и pull доступны прямо в браузере.

Архитектура и план версий: [docs/decisions/0005-go-backend.md](docs/decisions/0005-go-backend.md). Прежний прототип на NestJS и Next.js сохранён в ветке `legacy-ts`, его решения описаны в ADR 0001–0004.

## Состояние

Версия 0.1: API только для чтения. Сервер держит зеркало remote-репозитория и отдаёт список веток, список `.md`-файлов ветки и содержимое файла. Авторизации ещё нет.

## Запуск

Нужны Go 1.27+ и git.

```sh
make run
```

По умолчанию сервер открывает сам этот репозиторий как remote и слушает `127.0.0.1:8080`:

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

Контракт API — [api/openapi.yaml](api/openapi.yaml). Серверный код и Go-клиент для тестов генерируются из него:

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
make test   # все тесты с детектором гонок
make fuzz   # фаззинг проверки путей, 30 секунд
```

Тесты не ходят в сеть: remote — временный bare-репозиторий, хелперы в [internal/testutil](internal/testutil).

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
| `api` | OpenAPI, конфиги генератора, коллекция Bruno |
