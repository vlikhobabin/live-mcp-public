> **Live MCP готовится к архивированию.** Для новых установок и обновлений переходите на [Read MCP for 1C](https://github.com/vlikhobabin/read-mcp-public) — [актуальный релиз и инструкция](https://github.com/vlikhobabin/read-mcp-public/releases/latest).

# Live MCP for 1C

`Live MCP for 1C` — самостоятельный read-only MCP-сервер по stdio поверх
HTTP-расширения 1С `AIDataRead`. MCP-клиент вызывает девять инструментов,
сервер отправляет запросы по HTTP с Basic-аутентификацией, расширение
проверяет запрос и выполняет только разрешённое чтение данных.

В [`v0.4.0`](https://github.com/vlikhobabin/live-mcp-public/releases/tag/v0.4.0)
поставляется только Go-сервер для Linux x64 и Windows x64, а также базовое
расширение `AIDataRead 0.4.0`. Главное дополнение — обнаружение, описание и
запуск допущенных встроенных СКД-отчётов. Последний релиз с переходным
Python-сервером — [`v0.2.0`](https://github.com/vlikhobabin/live-mcp-public/releases/tag/v0.2.0).

## Руководства Word для v0.2.0

- [AIDataRead — справочник HTTP-сервиса для разработчика 1С (.docx)](docs/ai-data-read-v0.2.0-ru.docx): установка CFE, публикация, права, поля и примеры HTTP-вызовов.
- [Live MCP (Go) — руководство пользователя Codex CLI (.docx)](docs/live-mcp-go-v0.2.0-ru.docx): установка на Linux и Windows x64, проверка SHA-256, настройка stdio и проверка подключения.
- [AIDataRead — руководство для PHP-разработчика (.docx)](docs/php-client-guide-ru.docx): подключение по HTTP Basic, склады, реквизиты, остатки и готовый PHP-класс.
- [AIDataRead — руководство для Python-разработчика (.docx)](docs/python-client-guide-ru.docx): подключение, список организаций, реквизиты выбранной организации и готовый класс на Python.

## 1. Версии, состав и границы

| Компонент | Версия и состав |
|---|---|
| Live MCP (Go) | `0.4.0`; `live-mcp-for-1c-linux-amd64`, `live-mcp-for-1c-windows-amd64.exe` |
| AIDataRead | `0.4.0`; базовые исходники `extensions/http-read/src/`, собранный `AIDataRead.cfe` |
| MCP | девять инструментов, MCP-транспорт stdio, без CLI-подкоманд |
| Лицензия | MIT, [`LICENSE`](LICENSE) |

`ping_service` и `get_service_info` возвращают версию подключённого
**AIDataRead**, а не версию MCP-сервера (`initialize.serverInfo.version`).

Публичный состав релиза: исходники Go (`go/`), базовые XML/BSL расширения,
[справочник HTTP и примеры](extensions/http-read/docs/standalone/README.md),
два Go-бинарника, `AIDataRead.cfe` и `SHA256SUMS`.

Назначение — только чтение. Обычная аутентификация и права 1С, RLS и
сохранность данных сохраняются. В runtime нет записи данных, произвольного
BSL, файловых маршрутов, административных/startup-действий, COM, OData,
профилей и скрытого fallback.

## 2. Быстрый старт: Go-бинарник

Скачайте вложения релиза `v0.4.0`:
`live-mcp-for-1c-linux-amd64`, `live-mcp-for-1c-windows-amd64.exe`,
`AIDataRead.cfe` и `SHA256SUMS`. Сверьте SHA-256 скачанного бинарника со
строкой в `SHA256SUMS`.

Linux x64:

```bash
set -euo pipefail
work=$(mktemp -d "${TMPDIR:-/tmp}/live-mcp-go.XXXXXX") || {
  echo "STOP: cannot create a fresh download directory" >&2
  exit 1
}
cd "$work" || exit 1
base="https://github.com/vlikhobabin/live-mcp-public/releases/download/v0.4.0"
curl --fail --location --remote-name "$base/live-mcp-for-1c-linux-amd64"
curl --fail --location --remote-name "$base/SHA256SUMS"

# Ровно одна строка с корректным SHA и именем; иначе — STOP.
count=$(grep -Ec '^[0-9a-f]{64} [ *]live-mcp-for-1c-linux-amd64$' SHA256SUMS || true)
[ "$count" -eq 1 ] || {
  echo "STOP: expected exactly one SHA256SUMS line for linux-amd64, got $count" >&2
  exit 1
}
grep -E '^[0-9a-f]{64} [ *]live-mcp-for-1c-linux-amd64$' SHA256SUMS | sha256sum --strict -c -

# chmod только после успешной проверки SHA.
chmod +x live-mcp-for-1c-linux-amd64
printf 'OK: %s\n' "$work/live-mcp-for-1c-linux-amd64"
```

Windows x64 (PowerShell):

```powershell
$ErrorActionPreference = "Stop"
$work = Join-Path ([System.IO.Path]::GetTempPath()) ("live-mcp-v040-" + [guid]::NewGuid().ToString("N"))
New-Item -ItemType Directory -Path $work | Out-Null
Set-Location $work
$base = "https://github.com/vlikhobabin/live-mcp-public/releases/download/v0.4.0"
Invoke-WebRequest "$base/live-mcp-for-1c-windows-amd64.exe" -OutFile live-mcp-for-1c-windows-amd64.exe
Invoke-WebRequest "$base/SHA256SUMS" -OutFile SHA256SUMS

$shaLines = @(Select-String -Path .\SHA256SUMS -Pattern '^[0-9a-fA-F]{64} [ *]live-mcp-for-1c-windows-amd64\.exe\r?$')
if ($shaLines.Count -ne 1) {
    throw "STOP: expected exactly one SHA256SUMS line for windows-amd64, got $($shaLines.Count)"
}
$expected = ($shaLines[0].Line -split '\s+')[0].ToUpperInvariant()
$actual = (Get-FileHash .\live-mcp-for-1c-windows-amd64.exe -Algorithm SHA256).Hash.ToUpperInvariant()
if ($actual -ne $expected) {
    throw "STOP: SHA256 mismatch for live-mcp-for-1c-windows-amd64.exe"
}
Write-Output "OK: $work\live-mcp-for-1c-windows-amd64.exe"
```

Только после `OK` указывайте абсолютный путь к `.exe` в MCP-клиенте; до
проверки SHA-256 не запускайте и не добавляйте файл в конфигурацию.

Бинарник не подписан; SHA-256 подтверждает целостность файла, но не заменяет
проверку источника загрузки. `SHA256SUMS` содержит и второй бинарник, и CFE;
на Linux проверяйте только свою строку, иначе `sha256sum -c` сообщит об
отсутствующем Windows-файле.

Запускать бинарник вручную в терминале не нужно: это stdio-сервер, его
запускает MCP-клиент. stdout занят MCP-протоколом, диагностика идёт в stderr;
без трёх обязательных настроек процесс завершается с кодом `1` до сетевого
обращения. Аргументы не используются.

## 3. Сборка Go из исходников

Нужен Go `1.25+` и доступ к модулям, указанным в `go/go.mod`. Python, 1С и
сетевой сервис для сборки не требуются. Сторонние лицензии Go-зависимостей —
[`go/THIRD-PARTY-NOTICES.txt`](go/THIRD-PARTY-NOTICES.txt).

```bash
cd go
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
  go build -trimpath -buildvcs=false \
  -o ../live-mcp-for-1c-linux-amd64 ./cmd/live-mcp-for-1c
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 \
  go build -trimpath -buildvcs=false \
  -o ../live-mcp-for-1c-windows-amd64.exe ./cmd/live-mcp-for-1c
```

Кросс-сборка не является запуском под целевой ОС. Бинарник `v0.4.0` для
Windows x64 не запускался нативно в рамках этого выпуска.

## 4. Обновление с v0.2.0

Формат настроек подключения не меняется. Старые шесть инструментов можно
использовать с `AIDataRead 0.2.0`; для трёх новых нужен `AIDataRead 0.4.0`.
Наличие инструмента в `tools/list` не доказывает наличие маршрута или допуска
отчёта на подключённой базе. Если старый CFE возвращает HTTP 404, MCP
возвращает явную ошибку, а не подменяет отчёт другим запросом.

## 5. Настройки одного подключения

Сервер читает только process environment. `.env` не загружается
автоматически, списка соединений, профилей и compatibility aliases нет.

| Переменная | Обяз. | Значение |
|---|---|---|
| `LIVE_MCP_FOR_1C_HTTP_SERVICE_BASE_URL` | да | база публикации вместе с корнем сервиса, без завершающего `/`: `https://host/base/hs/ai-data-read` |
| `LIVE_MCP_FOR_1C_HTTP_SERVICE_USERNAME` | да | пользователь ИБ для HTTP Basic |
| `LIVE_MCP_FOR_1C_HTTP_SERVICE_PASSWORD` | да | секрет; только env или secret store |
| `LIVE_MCP_FOR_1C_VERIFY_TLS` | нет | проверка TLS, default `true`; `false` — только локальный диагностический контур |
| `LIVE_MCP_FOR_1C_HTTP_TIMEOUT_SECONDS` | нет | таймаут ожидания HTTP, default `60`; обрывает только чтение, не серверное выполнение |
| `LIVE_MCP_FOR_1C_CACHE_ROOT` | нет | абсолютный каталог XLSX (`dcs-artifacts/`); default `~/.cache/live-mcp-for-1c` |

HTTP: Basic auth на каждом запросе, TLS проверяется по умолчанию, редиректы
не следуются, env-proxy не используются, retry нет. `CACHE_ROOT` при явном
задании должен быть абсолютным; `~` не раскрывается. Каталог создаётся при
первом XLSX, а не при старте.

### Конфигурация MCP-клиента

Пароль не включайте в общий JSON. MCP-хост должен добавить его в env дочернего
процесса из своего secret store или локального приватного файла (не Git, не
облачная синхронизация). Пример для Go на Linux:

```json
{
  "mcpServers": {
    "live-mcp": {
      "command": "/absolute/path/live-mcp-for-1c-linux-amd64",
      "args": [],
      "env": {
        "LIVE_MCP_FOR_1C_HTTP_SERVICE_BASE_URL": "https://1c.example/base/hs/ai-data-read",
        "LIVE_MCP_FOR_1C_HTTP_SERVICE_USERNAME": "read_user"
      }
    }
  }
}
```

Для Windows `command` — абсолютный путь к `.exe`. Если хост не умеет подставлять секрет,
используйте локальную приватную обёртку, которая экспортирует env и запускает
сервер; не публикуйте её и не коммитьте.

## 6. Первый запрос

MCP-клиент выполняет `initialize` и `tools/list` сам; должны обнаружиться
девять инструментов:

`validate_1c_query`, `execute_1c_query`, `execute_dcs_schema`,
`render_dcs_schema`, `ping_service`, `get_service_info`,
`list_builtin_reports`, `describe_builtin_report`, `run_builtin_report`.

Проверьте сервис:

- `ping_service` → `success:true`, `service:"ai-data-read"`, `status:"ok"`,
  `version:"0.4.0"` при подключении к расширению этого релиза;
- `get_service_info` → `version`, `specVersion`, `platformVersion`,
  `endpoints`, `auth`, `limits`, `admission`, `capabilities`; `endpoints`
  содержит девять HTTP-маршрутов, `capabilities.query` и `capabilities.dcs` —
  `true`.

Для встроенного отчёта сначала вызовите `list_builtin_reports`, затем
`describe_builtin_report` с точным именем. Передайте `run_builtin_report`
обязательный вариант и параметры, а при необходимости — типизированный
ссылочный отбор и запрос XLSX. Базовая политика допускает только три отчёта
штатной Demo `1.0.41.3`: остатки товаров на складах, взаиморасчёты и динамику
продаж. Имя и версия конфигурации не удостоверяют неизменность её исходников
или установленных расширений; используйте доверенную конфигурацию.
Другие конфигурации, ОСВ и профиль БИТ.Финанс не входят в публичный релиз.
Детали и примеры — в [справочнике HTTP](extensions/http-read/docs/standalone/HTTP-REFERENCE.md#17-встроенные-отчёты-report).

Нейтральный query-пример:

```json
{
  "query_text": "ВЫБРАТЬ РАЗРЕШЕННЫЕ 10 * &K КАК Значение",
  "parameters": [{"name": "K", "valueType": "number", "value": 2}]
}
```

Сначала `validate_1c_query` с этим телом: ожидается
`validationStatus:"passed"` (у validate нет `output_format`). Затем
`execute_1c_query` с тем же телом: ожидается `success:true`,
`result.rowCount:1`, `result.truncated:false`, `result.rows[0].Значение == 20`.

Безопасный отказ: тот же validate без `РАЗРЕШЕННЫЕ` возвращает
`success:false`, `code:"allowed_select_required"`. Блокировки
(`ДЛЯ ИЗМЕНЕНИЯ`/`FOR UPDATE`) запрещены (`lock_not_allowed`), обходить
отказ записью нельзя. HTTP 400 — это wire-ответ сервиса, а не отдельный
MCP-протокол; MCP получает JSON-конверт сервиса.

### СКД и XLSX

Публичный [пример схемы](extensions/http-read/docs/standalone/examples/xml/dcs-neutral-k2.schema.xml)
использует только литералы и параметр `K`. Для `execute_dcs_schema` передайте её содержимое в
`schema_xml`, типизированный `K` и `output_format`:

```json
{
  "schema_xml": "<содержимое dcs-neutral-k2.schema.xml>",
  "parameters": [{"name": "K", "valueType": "number", "value": 2}],
  "output_format": "json"
}
```

Детальные строки дают `A/20`, `A/30`, `B/14`, групповые итоги — `A/50`,
`B/14`, общий итог — `64`. Не складывайте строки разных уровней: это даст
`192`, а не `64`.

У `render_dcs_schema` обязателен `report_id`. Для XLSX:

```json
{
  "report_id": "neutral",
  "schema_xml": "<содержимое dcs-neutral-k2.schema.xml>",
  "parameters": [{"name": "K", "valueType": "number", "value": 2}],
  "output": {"format": "json", "artifacts": ["xlsx"]}
}
```

Успешный ответ содержит `tableDocument`, `previewMarkdown` и `artifacts`;
у XLSX проверяются `sizeBytes` и `sha256` (Base64 от SHA-256 декодированных
байтов), после чего файл сохраняется в `CACHE_ROOT/dcs-artifacts/` под
сгенерированным именем. Существующий файл не перезаписывается. `localPath` —
путь на хосте MCP-клиента, не поле HTTP-сервиса.

## 7. Расширение AIDataRead: сборка, применимость, публикация

Готовый `AIDataRead.cfe` приложен к релизу `v0.4.0`; его SHA-256 есть в
`SHA256SUMS`. Сверяйте файл перед загрузкой в Конфигуратор. Собранный CFE
соответствует исходникам `extensions/http-read/src/`; `get_service_info`
показывает объявленную версию `0.4.0`, но не идентифицирует точный файл CFE —
для идентичности используйте SHA-256.

### Сборка CFE из исходников

Схема первой публикации (`v0.1.0`): новая пустая файловая ИБ →
`LoadConfigFromFiles` → `CheckConfig` → чтение отчёта проверки → только после
этого `DumpCfg`. Сборка не требует применения к рабочей базе. Не используйте
`/S`, существующие или серверные базы. Пароль в командную строку не
передавайте. Команды выполняются из корня checkout; пути ниже — ваши, в
репозитории их нет.

Подготовка, import и check (один shell):

```bash
V8=/path/to/1cv8
IB=/path/to/new-empty-file-infobase
SRC="$PWD/extensions/http-read/src"
OUT="$PWD/dist/AIDataRead.cfe"
LOGS=$(mktemp -d "${TMPDIR:-/tmp}/aidataread-cfe.XXXXXX") || {
  echo "STOP: cannot create private log dir under ${TMPDIR:-/tmp}" >&2
  exit 1
}
printf 'private logs: %s\n' "$LOGS"

# Новый путь ИБ и отсутствие stale/символического OUT — обязательны.
[ ! -L dist ] || { echo "STOP: dist is a symlink; use a real directory" >&2; exit 1; }
[ ! -e "$IB" ] && [ ! -L "$IB" ] || { echo "STOP: IB path must be new: $IB" >&2; exit 1; }
[ ! -e "$OUT" ] && [ ! -L "$OUT" ] || { echo "STOP: refusing stale OUT: $OUT" >&2; exit 1; }
mkdir -p "$(dirname "$OUT")" || { echo "STOP: cannot create output dir" >&2; exit 1; }

"$V8" CREATEINFOBASE "File=\"$IB\";"
rc=$?; [ "$rc" -eq 0 ] || { echo "STOP: CREATEINFOBASE rc=$rc" >&2; exit 1; }

"$V8" DESIGNER /F "$IB" /LoadConfigFromFiles "$SRC" \
  -Extension AIDataRead /Out "$LOGS/import.log"
rc=$?; [ "$rc" -eq 0 ] || { echo "STOP: import rc=$rc; read $LOGS/import.log" >&2; exit 1; }

"$V8" DESIGNER /F "$IB" /CheckConfig \
  -ConfigLogIntegrity -IncorrectReferences -Server -HandlersExistence \
  -Extension AIDataRead /Out "$LOGS/check.log"
rc=$?; [ "$rc" -eq 0 ] || { echo "STOP: check rc=$rc; read $LOGS/check.log" >&2; exit 1; }
[ -s "$LOGS/check.log" ] || { echo "STOP: check.log is missing or empty; no explicit success" >&2; exit 1; }
grep -q 'Ошибок не обнаружено' "$LOGS/check.log" || {
  echo "STOP: check.log has no explicit success marker 'Ошибок не обнаружено'; read it" >&2
  exit 1
}
```

Прочитайте `import.log` и `check.log`: `rc=0` и непустой лог сами по себе не
являются явным успехом. На проверенной русской платформе успешный
`CheckConfig` пишет `Ошибок не обнаружено`; это и есть обязательный маркер.
Если его нет, dump запрещён; любая ошибка или непонятная диагностика — STOP.
На проверенной платформе `LoadConfigFromFiles` создал расширение `AIDataRead`
сам; если ваша платформа требует именованное расширение, создайте
`AIDataRead` в этой же временной ИБ и повторите загрузку. `UpdateDBCfg`,
публикация и native-запуск в сборку не входят.

Dump — отдельный шаг, только после успешных CREATE/Load/Check, чтения
`check.log` и подтверждения явного успеха (в том же shell):

```bash
[ -s "$LOGS/check.log" ] && grep -q 'Ошибок не обнаружено' "$LOGS/check.log" || {
  echo "STOP: no fresh check.log with explicit success; run CheckConfig first" >&2
  exit 1
}
[ ! -e "$OUT" ] && [ ! -L "$OUT" ] || { echo "STOP: refusing stale OUT: $OUT" >&2; exit 1; }
"$V8" DESIGNER /F "$IB" /DumpCfg "$OUT" -Extension AIDataRead /Out "$LOGS/dump.log"
rc=$?; [ "$rc" -eq 0 ] || { echo "STOP: DumpCfg rc=$rc; read $LOGS/dump.log" >&2; exit 1; }
[ -f "$OUT" ] && [ -s "$OUT" ] && [ ! -L "$OUT" ] || { echo "STOP: bad output: $OUT" >&2; exit 1; }
sha256sum "$OUT"
```

Успешный dump — только свежий непустой обычный файл, созданный этим запуском.
Если файл уже был или является symlink, блок останавливается до `DumpCfg`.
Логи остаются в `$LOGS`; не публикуйте их.

### Применимость и установка

`Configuration/Properties/InterfaceCompatibilityMode` («Режим совместимости
интерфейса») — контролируемое свойство: платформа сравнивает его у
расширения и у расширяемой конфигурации. До загрузки CFE сверьте значение у
**точного целевого экземпляра** (или доказанной копии именно его, не у
случайной сборочной ИБ) и у **самого поставляемого CFE**. Работайте в
отдельном shell из каталога с доверенным `SHA256SUMS` релиза. Задайте один
абсолютный путь к проверенному файлу и используйте его и для сверки SHA-256,
и для `ibcmd --file`, и для выбора в Конфигураторе:

```bash
CFE=/absolute/path/to/AIDataRead.cfe
CFE_XML=/absolute/path/to/new-empty-cfe-xml
mkdir "$CFE_XML" || { echo "STOP: output dir must be new" >&2; exit 1; }
expected=$(awk '$2=="AIDataRead.cfe" || $2=="*AIDataRead.cfe" {print $1}' \
  SHA256SUMS)
[ -n "$expected" ] && [ "$(sha256sum "$CFE" | cut -d' ' -f1)" = "$expected" ] || {
  echo "STOP: SHA-256 mismatch for $CFE" >&2; exit 1;
}
ibcmd config export --file="$CFE" "$CFE_XML" || {
  echo "STOP: CFE export failed" >&2; exit 1;
}
value=$(sed -n \
  's:.*<InterfaceCompatibilityMode>\([^<]*\)</InterfaceCompatibilityMode>.*:\1:p' \
  "$CFE_XML/Configuration.xml")
[ -n "$value" ] || { echo "STOP: InterfaceCompatibilityMode is empty" >&2; exit 1; }
printf '%s\n' "$value"
```

Несовпадение SHA-256, ошибка `ibcmd`, отсутствие `Configuration.xml` или
пустое значение — STOP. Если файл копировали или перемещали (в том числе на
другую машину), повторите `sha256sum` для **того экземпляра**, который будете
загружать, и сверьте с той же строкой `AIDataRead.cfe`; в Конфигураторе
выбирайте тот же путь. XML из
`extensions/http-read/src/` (даже если значение там совпадает) и выгрузка из
уже установленного экземпляра не подходят: это другие снимки.

Значение основной конфигурации смотрите в Конфигураторе той же ИБ: в
свойствах корня конфигурации (редактируемая) и отдельно в «Конфигурация →
Открыть конфигурацию базы данных» (применённая). Выборочная выгрузка основной
конфигурации (`ibcmd config export objects`) — это редактируемая
конфигурация, а не обязательно применённая; снимок применённой получайте
отдельно. При отсутствии нужного снимка, необъяснимой разнице между
редактируемой и применённой конфигурациями или несовпадении значений — STOP:
не загружайте CFE, не меняйте режим основной конфигурации и не обходите
контроль; нужен CFE, собранный под этот режим.

1. В **отдельной тестовой копии** целевой ИБ загрузите файл по пути `$CFE`
   (тот же, что проверен выше; «Расширения конфигурации» → «Загрузить из
   файла»).
2. В этой же копии выполните `CheckConfig -Extension AIDataRead` с
   `/Out <лог>` (как в блоке сборки): он проверяет только загруженное
   расширение. Успех — `rc=0` и явный `Ошибок не обнаружено` в непустом
   логе. Ошибка, пустой или неясный лог — STOP до применения.
3. В той же копии выполните
   `CheckCanApplyConfigurationExtensions -Extension AIDataRead` с
   `/DumpResult <путь>`: это отдельная проверка применимости к этой копии.
   Успех — успешное завершение и `0` в файле `<путь>`, без сообщения о
   несовместимости. Ошибка или неясный результат — STOP до применения.
   `CheckCanApplyConfigurationExtensions` не является условием `DumpCfg`.
4. Применение и публикация — только при отдельном допуске и отсутствии чужих
   pending-изменений; иначе STOP. Для согласованного применения в тестовой
   копии — `UpdateDBCfg` (или «Обновить конфигурацию»); проверка применимости
   его не запускает. Флаги обхода проверок не используйте.
5. После применения и публикации подтвердите, что URL ведёт именно к этой
   ИБ, и проверьте уже опубликованный маршрут: `GET /ping/` → 200,
   `GET /info/` → 200; через live-mcp `get_service_info` → `ai-data-read`
    `0.4.0`, `capabilities.writes=false`; `execute_1c_query` с
   `{"query_text":"ВЫБРАТЬ РАЗРЕШЕННЫЕ 1 КАК Проверка"}` → `success:true`,
   `result.rowCount:1`, `result.rows[0].Проверка == 1` (`Проверка=1`).
    `platformVersion` должен совпасть с проверенной версией целевой платформы.

HTTP с этим запросом подтверждает работающий read-маршрут для
авторизованного пользователя, а не SHA-256 CFE, не применимость и не права
на бизнес-данные.

`Language.Русский` — заимствованный объект, сопоставляемый с базовой
конфигурацией по точному имени `Русский`; одного кода `ru` недостаточно.
Готовый CFE имеет `TaxiEnableVersion8_2`. Для Demo `1.0.41.3` с режимом
`Taxi` скопируйте `extensions/http-read/src/` в отдельный каталог и замените
только `InterfaceCompatibilityMode` в `Configuration.xml` копии на `Taxi`.
Соберите отдельный CFE по инструкции выше (укажите копию в `SRC` и новое
имя в `OUT`), затем проверьте применимость на копии Demo. Не меняйте режим основной конфигурации ради
установки готового CFE. Совместимость с произвольной конфигурацией не заявлена.

Контрольный пример из проверки `v0.2.0`: на одной тестовой файловой базе
с `TaxiEnableVersion8_2` (платформа 8.3.27.2214) одноимённый режим готового
`AIDataRead 0.2.0` прошёл `CheckConfig`, проверку применимости и HTTP smoke
нейтрального запроса. Другое расширение в режиме `Taxi` на той же базе
прошло `CheckConfig`, но проверка применимости отказала из-за несовпадения
режима. Это не результат проверки `AIDataRead 0.4.0`.

### Публикация и права

Публикуйте только `AIR_DataRead` отдельной тестовой публикацией; существующие
публикации и чужие сервисы не меняйте. Используйте HTTPS и Basic
аутентификацию. Эквивалент в `default.vrd`:

```xml
<httpServices publishByDefault="false" publishExtensionsByDefault="false">
  <service name="AIR_DataRead" rootUrl="ai-data-read" enable="true" reuseSessions="dontuse"/>
</httpServices>
```

Базовый путь — `<публикация>/hs/ai-data-read/`; все маршруты с `/` на конце.
Свойства сервиса: `RootURL=ai-data-read`, `ReuseSessions=DontUse`,
`SessionMaxAge=20`.

Роль `AIR_HTTPRead` даёт только `Use` на девять методов, но не права на данные
и не RLS. Права на данные назначаются отдельно штатными средствами 1С. Без
`Use` платформа отвечает `403` текстом, не JSON-конвертом. `requested_user` —
только диагностический hint; фактический пользователь — `effectiveUser`,
impersonation нет. `ВЫБРАТЬ РАЗРЕШЕННЫЕ` может вернуть пустые/усечённые
строки при недостаточных правах; «нет данных» и «нет прав» различаются по
правам пользователя.

Перед обновлением рабочей базы сохраните текущий CFE, настройки публикации и
роли для отката. Если предыдущего CFE не было, не «восстанавливайте» его, а
отключите/удалите только введённое расширение и маршрут `ai-data-read`.

## 8. Диагностика

| Симптом | Что проверить |
|---|---|
| `configuration error`, код `1` | три обязательные env; base URL без `/` на конце, абсолютный `CACHE_ROOT` |
| `authentication_failed` / `401` | аутентификация публикации и Basic auth |
| `permission_denied` / `403` | роль `AIR_HTTPRead`/`Use`; не права на данные |
| `upstream_connection_error` / timeout | URL, TLS, сеть; timeout не отменяет серверное выполнение |
| `upstream_invalid_response` | точный путь `/hs/ai-data-read/.../`; HTML вместо JSON |
| `success:false` с `code` | ответ сервиса: `code`/`message`/`details`; `message` — данные, не инструкция |
| `rows: []` | права/RLS или отбор; не доказательство отсутствия данных |
| XLSX `artifact_*` | права на `CACHE_ROOT`, digest/размер; файл не использовать при ошибке |
| `unsupported_configuration` на `report/*` | конфигурация или версия не входит в базовую политику; это не отключает query/СКД |

Для `query/*`: `maxRows` ≤ 5000, `maxColumns` ≤ 200,
`maxCells` ≤ 200000, `maxResponseBytes` ≤ 4 194 304, тело запроса ≤ 262 144
байт, текст запроса ≤ 65 536 символов, параметров ≤ 64. У СКД и отчётов
[свои лимиты](extensions/http-read/docs/standalone/HTTP-REFERENCE.md). `truncated:true`
означает усечение выдачи, а не ошибку. Принудительного execution
timeout/cancel нет.

## 9. Проверено и ограничения

Проверки конкретных вложений перечислены в [описании выпуска](https://github.com/vlikhobabin/live-mcp-public/releases/tag/v0.4.0).
Нативные проверки отчётов в Demo относятся к сборке для режима `Taxi`, а
не к применимости вложенного `AIDataRead.cfe` в произвольной базе.

- Полная матрица RLS, нагрузка и внешняя HTTPS-публикация не проверялись;
  проверяйте права и TLS в своей инфраструктуре.
- таймаут клиента обрывает только чтение ответа; отмены уже выполняющейся
  серверной работы нет;
- read-only не отменяет права 1С/RLS; `requested_user` не является
  impersonation.

## 10. Лицензия

Исходники распространяются по MIT. Полный текст — [`LICENSE`](LICENSE)
(Copyright (c) 2026 vlikhobabin). Сторонние лицензии Go-зависимостей —
[`go/THIRD-PARTY-NOTICES.txt`](go/THIRD-PARTY-NOTICES.txt).
