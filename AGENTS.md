# AGENTS.md — `kandev-plugin-blago`

Go-плагин Kandev (компонент Благороста `#79`), связывающий проекты, компоненты, задачи, артефакты, чаты/звонки и учёт времени Мастера между Kandev и Благоростом.

## Структура репозитория

- `main.go` — точка входа плагина (`pluginsdk.Serve`).
- `manifest.yaml` — манифест плагина, версия, `actions`, `agent_tools`, события и UI-страница `/blago`.
- `internal/plugin.go` — роутер `HandleAction`, `InvokeAgentTool`, `OnEvent` и фоновая синхронизация.
- `internal/tasks_bridge.go` — запуск и привязка задач компонентов, автозаголовок, синхронизация статусов и удаления задач между Kandev и Благоростом.
- `internal/store.go` — локальная БД SQLite (`task_links`, `component_tasks`, `master_time_logs`, `master_shifts`, `master_schedules` и др.).
- `internal/time_tracker.go`, `internal/schedule.go` — смены, расписание и учёт времени Мастера.
- `internal/transport.go`, `internal/auth.go`, `internal/parser.go`, `internal/context_store.go` — сериализованный транспорт `blago` CLI, авторизация и чтение контекста.
- `ui/bundle.js` — собранный UI-бандл страницы `/blago`.
- `openspec/` — спецификации поведения (`openspec/specs/`) и активные изменения (`openspec/changes/`).
- `.github/workflows/build.yml` — CI (тесты, сборка `linux/amd64` с `CGO_ENABLED=0`, публикация релиза и вебхук деплоя).

## Сборка, тесты и коммиты

- `go.mod` использует локальный `replace github.com/kdlbs/kandev/pluginsdk => ../conveyor/pluginsdk`.
- Полный прогон `go test -v ./...` и сборка бинарника выполняются в GitHub Actions CI (`.github/workflows/build.yml`, Go 1.26.0); если `go` установлен локально, для быстрой проверки запускай точечные тесты `go test ./internal -run '<TestPattern>'`.
- Работай в отдельной ветке от `main` (`feat/<BLAGO-ID>-<slug>` или `fix/<BLAGO-ID>-<slug>`). Не пушь напрямую в `main`.
- Формат коммитов: `[<BLAGO-ID>][@ant] <тип>: <действие> — <зачем>`. Все коммиты по пунктам `tasks.md` оформляй под один общий `BLAGO-ID` задачи без создания подзадач в Благоросте.
- Новые PR открываются на GitHub (`coopenomics/kandev-plugin-blago`); для задачи Kandev привязывай URL PR через `manage_task_change_request_kandev`.

## Правила работы с OpenSpec (`openspec/`)

1. **Инкрементальное ведение спецификаций.** `openspec/specs/<domain>/spec.md` описывает актуальный контракт поведения доменов плагина. Новые домены добавляются постепенно по мере задач, а не разовой документирующей кампанией.
2. **Архив не читается по умолчанию.** Папку `openspec/changes/archive/` не читай без явного запроса владельца — источником истины служат только `openspec/specs/` и текущее активное изменение в `openspec/changes/<change-name>/`.
3. **Именование изменений.** OpenSpec CLI (`openspec new change`) требует строчный `kebab-case`, поэтому директория изменения именуется строчными буквами (`openspec/changes/5e3-19-openspec-pilot/`), а в заголовках Kandev и коммитах Git сохраняется верхний регистр `BLAGO-ID` (`[5E3-19][@ant]`).
4. **Язык и валидация.** Тексты артефактов пишутся на русском языке; структурные заголовки (`## ADDED Requirements`, `## MODIFIED Requirements`, `## REMOVED Requirements`, `### Requirement:`, `#### Scenario:`, `**WHEN**`, `**THEN**`) и нормативные слова `SHALL` / `MUST` сохраняются на английском. Перед открытием PR и перед слиянием обязательно выполняй `openspec validate --all --strict`.
5. **Чек-лист `tasks.md`.** Внутренний пошаговый чек-лист хранится только в Git внутри папки изменения, отмечается по мере выполнения в PR и не синхронизируется в Благорост как подзадачи.
6. **Обновление при быстрых правках.** Если задача идёт по короткому маршруту (без отдельного этапа спецификации) и меняет внешнее поведение домена, уже описанного в `openspec/specs/<domain>/spec.md`, обнови соответствующую спецификацию в том же PR.
7. **Архивация на этапе «Аудит».** После прохождения ревью и зелёного CI выполни `openspec archive <change-name>` прямо в ветке PR, проверь `openspec validate --all --strict` и включи перенос дельты в `openspec/specs/` в тот же PR до слияния в `main`.
