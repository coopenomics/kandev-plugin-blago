# Tasks

## 1. Документация репозитория и правила OpenSpec

- [x] 1.1 Создать корневой `AGENTS.md` в `kandev-plugin-blago`: структура репозитория, сборка/тесты (`go test ./...`), формат коммитов `[<BLAGO-ID>][@ant] <тип>: <действие> — <зачем>`, правила OpenSpec (инкрементальное ведение `openspec/specs/`, обновление спецификаций при быстрых правках в том же PR, архив `openspec/changes/archive/` не читается по умолчанию, lowercase kebab-case для имён изменений OpenSpec).

## 2. Доработка синхронизации задач для workflow OpenSpec

- [x] 2.1 В `internal/tasks_bridge.go` выделить `isAutoInjectedWorkflowPrompt` и расширить `extractCleanUserMessage`, чтобы игнорировать автопромпты этапов workflow «По спецификации (OpenSpec → Прод)» («Спецификация», «Дев (PR + CI)», «Аудит», «Тестнет», «Прод»).
- [x] 2.2 В `internal/tasks_bridge.go` выделить `formatDefaultIssueDescription(comp *Component, wfName string) string` и использовать его в `PrepareComponentTask`, `OpenOrCreateComponentTask` и `maybeAutoTitleComponentTask` вместо жёсткой подписи `(быстрая разработка)`.

## 3. Тестирование и проверка

- [x] 3.1 Добавить в `internal/tasks_bridge_test.go` unit-тесты для workflow «По спецификации (OpenSpec → Прод)»: режим 1:1 в `PrepareComponentTask`, маппинг всех этапов (`Backlog`, `Спецификация`, `Дев (PR + CI)`, `Аудит`, `Тестнет`, `Прод`, `Готово`) в `mapKandevTransitionToBlago`, фильтрация автопромптов этапов в `extractCleanUserMessage` и `formatDefaultIssueDescription`.
- [x] 3.2 Проверить `openspec validate --strict` и прогнать `go test ./internal -run 'Test(PrepareComponentTask|MapKandevTransitionToBlago|ExtractCleanUserMessage|FormatDefaultIssueDescription)'` (выполнено в полном `go test -v ./...` в GitHub Actions CI).
- [x] 3.3 Открыть Pull Request в `coopenomics/kandev-plugin-blago`, привязать PR к задаче Kandev и дождаться зелёного CI.
