# Проверяемые шаги

- [x] T001 Перенести серверные пакеты по карте из `plan.md`. Сравнить `go test ./...` до и после переноса.
- [x] T002 В `internal/server/mini_test.go` воспроизвести отсутствие `POST /api/budget/categories` и отказ при передаче `comment` в `POST /api/budget/entries`.
- [x] T003 Применить `migrations/20261217155244_budget_categories_comments.sql`, проверить `up/down/up` и права из `docs/permissions.sql`.
- [x] T004 Реализовать создание и сортировку в `internal/domain/service/categories`, `internal/infrastructure/persistence/categories.go` и `internal/server/server_categories.go`. Проверить конфликт, доступ второго участника, порядок.
- [x] T005 Обновить `expenses.go`, `server.go`, `mini.go` и `internal/server/telegram` для комментариев и названий. Проверить повторы, отмену и отчёты.
- [x] T006 Проверить Spec Kit, формат, `go vet ./...`, `golangci-lint run ./...`, `go test -race -count=1 ./...` с PostgreSQL и сборку `./cmd/api`.
- [x] T007 Запустить локальный сервер, открыть отдельный интерактивный макет и проверить переключение, создание категории и покупку.
- [x] T008 Проверить выбор готовой иконки, запись в PostgreSQL, чтение вторым участником и сохранение в макете после перезагрузки.
