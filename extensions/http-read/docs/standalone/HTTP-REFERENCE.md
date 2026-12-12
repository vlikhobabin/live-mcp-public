# HTTP-REFERENCE: AIDataRead 0.4.0

Единый контракт HTTP-сервиса `AIR_DataRead` расширения `AIDataRead 0.4.0`.
Документ описывает ровно те девять маршрутов, которые объявляет сам сервис
(`info.endpoints`), фактические поля запросов и ответов, лимиты, артефакты и
ошибки.

Источник контракта — текущие файлы расширения (`Configuration.xml`,
`HTTPServices/AIR_DataRead`, общие модули `AIR_ReadCore`, `AIR_DcsExecution`,
`AIR_DcsOutput`, роль `AIR_HTTPRead`). HTTP-поведение маршрутов проверено на
платформе **8.3.27.2214** на одной целевой базе. Всё, что в этом документе
помечено как «по исходному коду», отдельного native-подтверждения не имеет.

## 1. Общие правила

### 1.1. Маршруты

| № | Метод | Путь | Назначение |
|---|---|---|---|
| 1 | `GET` | `/hs/ai-data-read/ping/` | доступность сервиса |
| 2 | `GET` | `/hs/ai-data-read/info/` | контракт, identity, лимиты, admission, capabilities |
| 3 | `POST` | `/hs/ai-data-read/v1/query/validate/` | разбор и допуск запроса без выполнения |
| 4 | `POST` | `/hs/ai-data-read/v1/query/execute/` | выполнение проверенного read-only запроса |
| 5 | `POST` | `/hs/ai-data-read/v1/dcs/execute/` | СКД → коллекция значений |
| 6 | `POST` | `/hs/ai-data-read/v1/dcs/render/` | СКД → табличный документ, preview, XLSX |
| 7 | `GET` | `/hs/ai-data-read/v1/report/list/` | сводка допущенных встроенных отчётов |
| 8 | `POST` | `/hs/ai-data-read/v1/report/describe/` | описание отчёта из штатной схемы/настроек варианта |
| 9 | `POST` | `/hs/ai-data-read/v1/report/execute/` | read-only запуск допущенного отчёта, preview, XLSX |

Полный адрес = `<публикация>/hs/ai-data-read/<шаблон>`. Все шаблоны объявлены
с завершающим `/`; используйте пути точно в этом виде. Корень
`/hs/ai-data-read/` отдельным маршрутом не обслуживается.

Свойства HTTP-сервиса: `RootURL = ai-data-read`, `ReuseSessions = DontUse`,
`SessionMaxAge = 20`.

### 1.2. Транспорт

* Тело запросов и ответов — UTF-8. Ответы: `Content-Type:
  application/json; charset=utf-8`, `Cache-Control: no-store`.
* Корень тела запроса `POST` — JSON-объект. `BOM` в начале тела допускается и
  снимается сервисом.
* `GET`-маршруты тело не используют.
* Ошибки уровня платформы (например, отсутствие права `Use` на метод) приходят
  **не** в JSON-конверте сервиса.

### 1.3. Аутентификация и identity

Сервис работает от аутентифицированного пользователя информационной базы.
Собственного входа, API-ключей и токенов нет.

| Поле ответа | Тип | Значение |
|---|---|---|
| `effectiveUser` | string | имя фактического пользователя ИБ; `""`, если платформа его не вернула |
| `requestedUser` | string | эхо значения из тела запроса (`""`, если не передавалось) |
| `requestedUserApplied` | boolean | всегда `false` |
| `requestedUserRole` | string | всегда `"diagnostic_request_hint"` |

В примерах ответов используется условное имя `read_user`; это
иллюстрация, а не конкретная учётная запись.

`requestedUser` не меняет пользователя исполнения. Переключение identity,
impersonation и привилегированный режим в сервисе отсутствуют. Права
пользователя (RLS, просмотр ссылочных полей) действуют как в обычном коде 1С.

Роль `AIR_HTTPRead` предоставляет `Use` на девять методов, но не права на данные.
Без эффективного права `Use` платформа отвечает `403` текстом, не JSON.
При наличии `Use` права на данные по-прежнему проверяются:
`ВЫБРАТЬ РАЗРЕШЕННЫЕ` может отфильтровать недоступные данные, но не гарантирует
успешное выполнение при любом сочетании прав. СКД при отказе по правам может
вернуть структурированный `500` (см. §13.4).

### 1.4. `correlationId`

Необязательная строка ≤256 символов. Извлекается из уже разобранного тела
запроса и возвращается эхом:

* в успешных ответах `validate`, `execute`, `dcs/execute`, `dcs/render`;
* в структурированных ошибках, включая ошибки после разбора тела.

Не возвращается, если тело отсутствует, слишком велико, не является JSON или
корень не объект: сервис не генерирует идентификатор сам. Длинное значение
обрезается.

### 1.5. Форма ответа

Успех:

```json
{"success": true, "service": "ai-data-read", "...": "поля конкретного маршрута"}
```

Ошибка:

```json
{
  "success": false,
  "service": "ai-data-read",
  "code": "<код>",
  "message": "<сообщение>",
  "details": {"errorClass": "request", "diagnostic": "<необязательно>"},
  "correlationId": "<эхо, если был>"
}
```

`details.errorClass` — `"internal"` **только** при `code = "internal_error"`.
У всех остальных кодов, включая `temp_manager_close_error` и заявленные
500-коды, — `"request"`: класс ошибки определяется кодом, а не HTTP-статусом.
`details.diagnostic` — текст платформы, обрезанный до 400 символов; это
данные, а не инструкция.

## 2. Лимиты

Твёрдые максимумы (`hardCaps` в ответах, значения фиксированы кодом):

| Имя | Значение | К чему применяется |
|---|---|---|
| `maxRows` | 5000 | строк в ответе |
| `maxColumns` | 200 | колонок в ответе |
| `maxCells` | 200000 | ячеек в ответе |
| `maxResponseBytes` | 4194304 | размер тела ответа |
| `maxRequestBytes` | 262144 | тело запроса `query/*` |
| `maxQueryTextLength` | 65536 | символы текста запроса |
| `maxParameters` | 64 | элементов `parameters` |
| `maxDcsRequestBytes` | 2097152 | тело запроса `dcs/*` |
| `maxDcsSchemaBytes` | 1048576 | `schema.xml` в UTF-8 байтах |
| `maxPreviewRows` | 20 | строк `previewMarkdown` |
| `maxArtifactBytes` | 5242880 | размер XLSX до Base64 |
| `maxDcsResponseBytes` | 6291456 | потолок `maxResponseBytes` для DCS |

Эффективные значения:

* `query/validate`, `query/execute`: `maxRows`, `maxColumns`, `maxCells`,
  `maxResponseBytes`. По умолчанию — твёрдый максимум; запрошенное значение
  усекается до него (`min`), увеличить нельзя. Неизвестные ключи `limits`
  игнорируются. Неверный тип или значение < 1 — `invalid_limits`.
* `dcs/execute`, `dcs/render`: дополнительно `maxPreviewRows`,
  `maxArtifactBytes`. `maxResponseBytes` по умолчанию `4194304` для execute и
  `6291456` для render, затем усекается до твёрдого потолка.

Что лимиты означают и чего не означают:

* это конечные ограничения **формы ответа и запроса этого сервиса**, а не
  квоты платформы, не лимит памяти и не гарантия поведения платформы;
* полный результат СКД/materialization может быть больше выданной части
  (`fullResultMaterializedBeforeOutputShaping: true`, `fullResultRows`);
* принудительного execution timeout/cancel нет:
  `executionTimeoutSupported: false`,
  `timeoutCancelsServerExecution: false`. HTTP-таймаут клиента обрывает только
  чтение ответа;
* ошибки ответа лимитом `maxResponseBytes` не ограничиваются.

Усечение строк: эффективный предел строк дополнительно ограничен `maxCells`
(`maxRows = min(maxRows, maxCells / columnCount)`). Если `maxCells` меньше
числа колонок, возвращается 0 строк с `truncated: true`. Превышение числа
колонок — ошибка `columns_limit_exceeded`, а не усечение.

## 3. Типизированные параметры

`parameters` — массив объектов, до 64 элементов, одинаковый для `query/*` и
`dcs/*`. Имя: 1–128 символов, первый — буква или `_`, далее буквы (латиница или
кириллица), цифры, `_`. Имена регистронезависимы, повтор (в любом регистре)
отклоняется `duplicate_parameter`.

| `valueType` | Обязательные поля | Результат в 1С | Пример |
|---|---|---|---|
| `string` | `value`: string | строка | `{"name":"N","valueType":"string","value":"A"}` |
| `number` | `value`: number | число | `{"name":"K","valueType":"number","value":2}` |
| `boolean` | `value`: boolean | булево | `{"name":"F","valueType":"boolean","value":true}` |
| `date` | `value`: ISO string | дата | `{"name":"D","valueType":"date","value":"2026-01-01T00:00:00"}` |
| `uuid` | `value`: UUID string | `УникальныйИдентификатор` | `{"name":"U","valueType":"uuid","value":"11111111-1111-1111-1111-111111111111"}` |
| `reference` | `typeName`, `uuid` | ссылка справочника/документа | `{"name":"C","valueType":"reference","typeName":"Справочник.Валюты","uuid":"…"}` |
| `predefinedRef` | `path` | предопределённая ссылка | `{"name":"P","valueType":"predefinedRef","path":"Справочник.Валюты.Рубль"}` |
| `null` | `typeName` | пустая ссылка указанного типа | `{"name":"Z","valueType":"null","typeName":"Справочник.Валюты"}` |
| `undefined` | — | `Неопределено` | `{"name":"X","valueType":"undefined"}` |

Правила:

* `valueType` можно заменить на `type` (алиас того же поля).
* Алиасы `catalogRef`/`documentRef` эквивалентны `reference`.
* `date` — только ISO; пустая строка и неразбираемая дата отклоняются.
* `uuid` — это значение типа `УникальныйИдентификатор`, не ссылка.
* `reference`: `typeName` — `Справочник.<Имя>`/`Документ.<Имя>` либо
  `СправочникСсылка.<Имя>`/`ДокументСсылка.<Имя>`; тип обязан существовать в
  конфигурации, иначе `unknown_reference_type`. `uuid` — канонический UUID с
  дефисами.
* `null` — **типизированная пустая ссылка**, а не JSON `null`: обязателен
  `typeName` ссылочного типа, сервер возвращает `ПустаяСсылка()` этого типа.
  Нулевой UUID (`00000000-…`) сам по себе `null` не заменяет.
* `predefinedRef`: `path` вида `Справочник.<Имя>.<ПредопределённыйЭлемент>`
  (допускается `Справочники.<Имя>.…`), разрешается платформенным
  `ПредопределенноеЗначение`; значение обязано быть заполненным. Произвольные
  выражения не поддерживаются.
* Если `valueType` не указан: при наличии `typeName` и `uuid` значение
  трактуется как ссылка; при отсутствии `value` параметр получает
  `Неопределено` (для `dcs/*` это затем отклонится); иначе значение
  подставляется как есть, если это строка, число или булево; иначе
  `unsupported_parameter_type`.
* `undefined` передаёт `Неопределено`; для `query/*` это допустимо, для
  `dcs/*` параметр схемы со значением `Неопределено` отклоняется
  (`invalid_parameter_value`).
* Различия `query` и `dcs`: в `query/*` параметры свободны, и лишние имена
  безвредны; в `dcs/*` обязаны быть переданы **все** параметры, объявленные в
  схеме (`missing_parameter`), неизвестные отклоняются (`unknown_parameter`).

## 4. `GET /ping/`

Успех `200`:

| Поле | Тип | Значение |
|---|---|---|
| `success` | boolean | `true` |
| `service` | string | `"ai-data-read"` |
| `status` | string | `"ok"` |
| `version` | string | `"0.4.0"` |
| `utc` | string | UTC без суффикса зоны, формат `yyyy-MM-dd HH:mm:ss` |
| `timings.totalMs` | number | длительность обработки |

Проверено native 8.3.27.2214.

## 5. `GET /info/`

Успех `200`. Поля:

| Поле | Тип | Значение |
|---|---|---|
| `success` | boolean | `true` |
| `service` | string | `"ai-data-read"` |
| `version` | string | `"0.4.0"` |
| `specVersion` | number | `1` |
| `vendor` | string | `"ai for 1c"` |
| `compatibilityMode` | string | `"8.3.27"` |
| `platformVersion` | string | версия приложения платформы |
| `endpoints` | array | 6 объектов `{method, path, purpose}`, пути локальные (`/ping/`, …) |
| `auth` | object | `{mode:"platform_authenticated_user", requestedUserRole:"diagnostic_request_hint", requestedUserApplied:false, requestedUserIsImpersonation:false}` |
| `limits` | object | `{scope:"per_request_response_shape", hardCaps:{…12 значений}, executionTimeout:{supported:false, timeoutCancelsServerExecution:false}, note}` |
| `admission` | object | правила допуска, см. ниже |
| `capabilities` | object | `{query:true, dcs:true, files:false, writes:false, bsl:false, startup:false}` |
| `timings.totalMs` | number | длительность обработки |

`admission`:

| Поле | Значение |
|---|---|
| `language` | `"1c"` |
| `requireAllowedSelectPerPacketSelect` | `true` |
| `forbidUpdateLockKeywords` | `{ru:"ДЛЯ ИЗМЕНЕНИЯ", en:"FOR UPDATE"}` |
| `unknownConstructs` | `"reject"` |
| `canonicalTextExecuted` | `true` — исполняется канонический текст, а не текст клиента |
| `tempTables` | `"request_owned_manager"` |
| `dcsSubset` | `"one_local_query_dataset,typed_parameters,selection,groups,SUM/COUNT,order"` |
| `dcsFilterPolicy` | `"schema_level_simple_filter_admitted; generated_dataset_filter_rejected_until_qualified"` |
| `dcsWire` | `"universal-v1_json_only"` |
| `dcsRawXml` | `false` |
| `dcsCanonicalTextAppliedBeforeInitialize` | `true` |
| `dcsExternalFunctions` | `false` |
| `dcsReferenceFieldsByViewRight` | `true` |
| `dcsUnsupported` | `"object/union/nested datasets,dataset_links,calculated_fields,user_fields,conditional_appearance,custom_templates"` |

`capabilities` — единственный надёжный способ проверить, что сервис умеет:
`files`, `writes`, `bsl`, `startup` всегда `false`. Проверено native
8.3.27.2214.

## 6. `POST /v1/query/validate/`

Разбирает и допускает запрос, но не выполняет его: запросы не исполняются,
временные таблицы не создаются.

### 6.1. Запрос

| Поле | Тип | Обяз. | По умолчанию | Правило |
|---|---|---|---|---|
| `query` | object | да | — | должен быть объектом |
| `query.text` | string | да | — | непустой, ≤65536 символов |
| `query.language` | string | нет | отсутствует | если указан — только `"1c"` |
| `query.hash` | string | нет | `""` | эхо в `query.requestedHash`; на исполнение не влияет |
| `parameters` | array | нет | `[]` | ≤64, см. §3 |
| `limits` | object | нет | `{}` | `maxRows`, `maxColumns`, `maxCells`, `maxResponseBytes` |
| `output` | object | нет | — | validate его не читает: CSV не формируется, неверный `format` здесь **не** отклоняется (проверяется только на `execute`) |
| `correlationId` | string | нет | отсутствует | ≤256, эхо |
| `requestedUser` | string | нет | `""` | ≤256, только эхо |

Прочие поля верхнего уровня (в том числе `schemaVersion`) `query/*` не читает.

### 6.2. Успешный ответ

`200`, `mode: "query-validate"`, `validationStatus: "passed"`. Поля:

| Поле | Тип | Значение |
|---|---|---|
| `success` | boolean | `true` |
| `service` | string | `"ai-data-read"` |
| `mode` | string | `"query-validate"` |
| `correlationId` | string | только если передан |
| `effectiveUser`, `requestedUser`, `requestedUserApplied`, `requestedUserRole` | | см. §1.3 |
| `validationStatus` | string | `"passed"` |
| `parameters` | array | `[{name, valueType, [typeName, emptyRef]}]`; значения не возвращаются |
| `query` | object | `{language:"1c", textLength, canonicalTextLength, canonicalTextSha256, requestedHash}` |
| `admission` | object | см. §6.3 |
| `limits` | object | эффективные лимиты, см. §2 |
| `timings` | object | `{parseMs, totalMs}` |

`query.canonicalTextSha256` — SHA-256 канонического текста, **hex в нижнем
регистре** от UTF-8 байтов текста (не Base64). `textLength` — длина текста
клиента, `canonicalTextLength` — длина канонического текста платформы; они
могут различаться.

Ответ validate целиком сериализуется и проверяется на `maxResponseBytes`: при
превышении возвращается `response_limit_exceeded`, а не ответ сверх лимита.

### 6.3. `admission` (успешный допуск)

| Поле | Тип | Значение |
|---|---|---|
| `status` | string | `"admitted"` |
| `language` | string | `"1c"` |
| `requireAllowedSelectPerPacketSelect` | boolean | `true` |
| `allowedSelectVerified` | boolean | `true` |
| `operatorsChecked` | number | число проверенных операторов |
| `packetElements` | number | элементов пакета (≤32) |
| `lockKeywordRejected` | boolean | `false` в успешном ответе; отказ по блокировке приходит ошибкой |
| `canonicalTextUsed` | boolean | `true` |
| `tempTables` | array | активные временные таблицы пакета |
| `tempTablesCreated` | array | таблицы, созданные пакетом |
| `resultIndex` | number | индекс элемента пакета, дающего результат |
| `unknownConstructs` | string | `"reject"` |

`operatorsChecked`/`packetElements` — не «глубина» и не размер AST, а счётчики
проверенных операторов и элементов пакета.

## 7. `POST /v1/query/execute/`

Запрос — тот же, что в §6.1 (поле `output.format` действует). Дополнительное
ограничение: текст запроса обязан содержать `РАЗРЕШЕННЫЕ` в каждом
самостоятельном `ВЫБРАТЬ`; блокировки запрещены; см. §11.1.

### 7.1. Успешный ответ

`200`, `mode: "query-execute"`. Дополнительно к полям validate:

| Поле | Тип | Значение |
|---|---|---|
| `result` | object | `{rowCount, columnCount, truncated, resultType:"queryResult", columns:[…], rows:[…], [csv]}` |
| `rowCount` | number | число возвращённых строк (дубль `result.rowCount`) |
| `truncated` | boolean | строк было больше эффективного лимита |
| `columns` | array | `[{name, typeNames:[…], width}]` (дубль `result.columns`) |
| `warnings` | array | сейчас всегда `[]` |
| `timings` | object | `{parseMs, executeMs, totalMs}` |

Отличия от validate: есть `result`, `rowCount`, `truncated`, `columns`,
`warnings`; нет `validationStatus`. Поля `version` у `query/*` нет.

`columns[].typeNames` — до 8 имён типов из описания типа колонки в русской
локализации платформы (`Строка`, `Число`, `Дата`, `Null`, имя типа ссылки и
т.п.). Это описание колонки, а не гарантия единственного типа.

### 7.2. CSV

При `output.format: "csv"` дополнительно появляется строка `result.csv`:

* разделитель `;`, кавычки `"` с удвоением, переводы строк LF;
* первая строка — имена колонок;
* числа/булево/даты/UUID — в XML-представлении платформы, ссылки —
  представлением, `NULL`/пустая ссылка — пустой строкой;
* тип значения, который нельзя представить (например, объект), — ошибка
  `unsupported_result_value`.

CSV у `query/*` живёт **внутри** `result`, у `dcs/execute` — в корне ответа.
Сырой ответ `text/csv` сервис не отдаёт.

Статус проверки: CSV-поле `dcs/execute` подтверждено native-проверкой
8.3.27.2214; поле `result.csv` у `query/execute` описано по исходному коду и
отдельного native-подтверждения в этой поставке не имеет.

## 8. `POST /v1/dcs/execute/`

### 8.1. Запрос

| Поле | Тип | Обяз. | По умолчанию | Правило |
|---|---|---|---|---|
| `schemaVersion` | number | да | — | ровно `1` (число), иначе `unsupported_schema_version` |
| `schema` | object | да | — | должен быть объектом |
| `schema.format` | string | нет | `""` | `""` или `"DataCompositionSchemaXml"` |
| `schema.xml` | string | да | — | непустая XML-схема СКД, ≤1048576 байт UTF-8 |
| `parameters` | array | нет | `[]` | §3; обязаны быть все параметры схемы |
| `limits` | object | нет | `{}` | 6 имён, см. §2 |
| `output` | object | нет | — | `format`: `json`/`csv`; `artifacts`: массив строк, ≤8, только `"xlsx"` |
| `reportId` | string | нет | `"render"` | ≤80, обрезается; используется в `fileName` |
| `correlationId` | string | нет | отсутствует | ≤256, эхо |
| `requestedUser` | string | нет | `""` | ≤256, только эхо |

Особенности:

* корень тела — только JSON-объект; если первый непробельный символ `<`, ответ
  `legacy_raw_xml_not_supported` (`400`). Сырого XML и raw-CSV режима у этого
  расширения нет;
* `schema.xml` разбирается как XDTO-схема компоновки; DTD и внешние сущности
  запрещены (`unsupported_schema_dtd`);
* типизированные параметры применяются к настройкам до компиляции макета.

### 8.2. Успешный ответ

`200`, `mode: "dcs-execute"`:

| Поле | Тип | Значение |
|---|---|---|
| `success`, `service` | | `true`, `"ai-data-read"` |
| `version` | string | `"0.4.0"` |
| `mode` | string | `"dcs-execute"` |
| `schemaSource` | string | `"universal-v1"` |
| `schemaVersion` | number | `1` |
| `correlationId`, `effectiveUser`, `requestedUser`, `requestedUserApplied`, `requestedUserRole` | | см. §1.3 |
| `schema` | object | сводка допущенной схемы, §8.3 |
| `admission` | object | сводка допуска, §8.4 |
| `parameters` | array | `[{name, valueType, [typeName, emptyRef]}]` |
| `limits` | object | эффективные лимиты; включает `fullResultMaterializedBeforeOutputShaping` и `note` |
| `timings` | object | `{parseMs, compileMs, executeMs, totalMs}` |
| `result` | object | `{rowCount, columnCount, rows, truncated, resultType:"dcsCollection"}` |
| `rows` | array | то же содержимое, что `result.rows` (удобный дубль) |
| `rowCount`, `truncated` | | дубли `result` |
| `columns` | array | `[{name, typeNames, width}]`; внутри `result` колонок нет |
| `fullResultRows` | number | всего строк в полной таблице до усечения ответа |
| `warnings` | array | сейчас всегда `[]` |
| `diagnostics` | array | сейчас всегда `[]` для execute |
| `csv` | string | только при `output.format: "csv"`; **в корне ответа**; подтверждено native 8.3.27.2214 |

Строки результата — объекты «имя колонки → значение» (§10). Порядок строк
определяется схемой и настройками; сервис его не переупорядочивает.

### 8.3. `schema`

`{datasetName, sourceName, queryTextSha256, queryTextLength, parameterNames,
settings{structureItems, filterItems, orderItems, selectionItems,
dataParameterItems}}`.

* `queryTextSha256` — hex SHA-256 канонического текста **исходного** запроса
  набора данных из схемы;
* `queryTextLength` — длина исходного текста запроса;
* `parameterNames` — имена параметров схемы (как объявлены);
* `settings.structureItems` — `[{type:"group", name, depth}]` для группировок;
  табличная структура настроек не поддерживается;
* `settings.*Items` — количества элементов соответствующих коллекций.

### 8.4. `admission`

`{status:"admitted", mode:"dcs", externalFunctions:false,
referenceFieldsByViewRight:true, queryParts:[…], datasetCount, linkCount,
sources:[{name,type,connectionString}]}`.

`queryParts[]` — фактически исполняемые query-тексты скомпонованного макета:

| Поле | Значение |
|---|---|
| `path` | путь части макета, например `НаборыДанных[1].Запрос` |
| `textPreview` | первые 240 символов канонического текста |
| `textLength` | длина канонического текста этой части |
| `canonicalTextLength` | то же значение |
| `canonicalTextSha256` | hex SHA-256 канонического текста части |
| `operators`, `packetElements` | счётчики проверки |
| `allowedSelectVerified` | `true` |
| `lockRejected` | `false` |
| `datasetFilterLength` | длина скомпонованного `Отбор` (успех — `0`) |

## 9. `POST /v1/dcs/render/`

Запрос — как в §8.1. `output.artifacts` управляет формированием XLSX;
`output.format` проверяется (`json`/`csv`), но CSV для render не формируется —
ответ всегда JSON.

### 9.1. Успешный ответ

`200`, `mode: "dcs-render"`, `renderStatus: "passed"`. Набор полей тот же,
что в §8.2, кроме `result`/`rows`/`columns`/`csv`, плюс:

| Поле | Тип | Значение |
|---|---|---|
| `reportId` | string | эхо переданного `reportId` или `"render"`; в ответе только у render |
| `tableDocument` | object | извлечённые ячейки, §9.2 |
| `previewMarkdown` | string | компактный предпросмотр, §9.3 |
| `artifacts` | array | XLSX-артефакты, §12 |
| `diagnostics` | array | причины, по которым артефакт не сформирован (§12) |
| `fullResultRows` | number | всего строк табличного документа |
| `timings` | object | `{parseMs, compileMs, renderMs, totalMs}` |

`warnings` у render, как и у execute, сейчас всегда `[]`.

### 9.2. `tableDocument`

| Поле | Значение |
|---|---|
| `rowCount` | полная высота табличного документа |
| `columnCount` | полная ширина табличного документа |
| `emittedRows` | последняя строка, где есть хотя бы одна выданная ячейка |
| `emittedColumns` | максимальный номер выданной колонки |
| `emittedCells` | фактическое число выданных ячеек |
| `partialLastRow` | `true`, если последняя выданная строка частичная (сработал `maxCells`) |
| `truncated` | `true`, если таблица усечена по `maxRows`/`maxColumns`/`maxCells` |
| `cells` | массив `{row, column, text, value, type, valueAvailable}` |
| `resultType` | `"tableDocument"` |

`row`/`column` — номер с 1. `text` — текст ячейки (строка), `value` — значение,
приведённое к JSON (`null`, если недоступно), `type` — имя типа платформы
(`"Undefined"`, `"Null"`, `"Число"`, …), `valueAvailable` — доступно ли
нативное значение.

Важно: `text` сохраняется независимо от доступности `value`. Пустой `value`
при непустом `text` — нормальный результат (native-проверка 8.3.27.2214 даёт
`value: null`, `type: "Undefined"`, `valueAvailable: false` для всех ячеек).
Текст не конвертируется в число: «50» остаётся строкой.

### 9.3. `previewMarkdown`

Markdown-таблица `| C1 | C2 | …` с первыми `maxPreviewRows` строками
(по умолчанию 10, максимум 20). Пустой документ — `_(empty table document)_`.
Усечение помечается строкой `_Preview truncated_`. Символ `|` экранируется,
переводы строк внутри ячейки заменяются `<br>`.

`previewMarkdown` — только представление для человека. Его усечение **не**
означает усечения XLSX: артефакт формируется из полного табличного документа.

## 10. Значения в JSON

| Тип 1С | Представление в JSON |
|---|---|
| Строка | строка |
| Число | число |
| Булево | `true`/`false` |
| `NULL`, `Неопределено` | `null` |
| Дата | строка XML-представления (`yyyy-MM-ddTHH:mm:ss`) |
| `УникальныйИдентификатор` | строка UUID |
| Ссылка | `{"type":"reference","typeName":"Справочник.<Имя>","uuid":"…","presentation":"…","empty":false}` |
| Перечисление | `{"type":"enum","typeName":"Перечисление.<Имя>","name":"…","presentation":"…","empty":false}` |

Пустая ссылка сохраняет `typeName`, имеет `empty: true` и нулевой `uuid`.
Несериализуемый тип значения (объект, таблица и т.п.) — ошибка
`unsupported_result_value`, а не подмена строкой.

## 11. Допуск

### 11.1. `query/*`

1. Платформенный разбор `СхемаЗапроса`; ошибка — `query_parse_error`.
2. Ограниченный обход известного AST: каждый самостоятельный `ВЫБРАТЬ` обязан
   иметь `РАЗРЕШЕННЫЕ` (`allowed_select_required`); у каждого оператора
   `ВыбиратьДляИзменения` должно быть `Ложь`, `ТаблицыДляИзменения` — пуста
   (`lock_not_allowed`); источники — только таблица, вложенный запрос или
   описание временной таблицы; `ДОБАВИТЬ` запрещён
   (`unsupported_temp_table_add`); неизвестный оператор/источник/элемент
   пакета — отказ; пределы обхода: 32 элемента пакета, глубина 8, 500 узлов
   (`traversal_limit`).
3. `ПОМЕСТИТЬ` учитывается по имени без учёта регистра; повторное создание —
   `duplicate_temp_table`; `УНИЧТОЖИТЬ` разрешено только для активной таблицы
   этого пакета (`unknown_temp_table_destroy`,
   `duplicate_temp_table_destroy`).
4. Пакет без `ВЫБРАТЬ`, возвращающего результат, — `no_result_select`.
5. Канонический текст (`canonical_text_error`), затем проверка запрета
   блокировок токен-лексером: строковые литералы и строчные комментарии
   пропускаются, поэтому слова `ДЛЯ ИЗМЕНЕНИЯ`/`FOR UPDATE` внутри них не
   считаются блокировкой; комментарий между ключевыми словами пару не
   разрывает. Далее повторный разбор и полное совпадение
   (`canonical_roundtrip_mismatch`). Реальная блокировка отклоняется ещё на
   шаге AST.
6. Исполняется только canonical text; параметры ставятся
   `УстановитьПараметр`; временные таблицы — собственный
   `МенеджерВременныхТаблиц` на запрос, закрывается на успехе и на ошибке.

Текст клиента никогда не исполняется напрямую: подстановки и конкатенации в
текст нет.

### 11.2. `dcs/*`

Поддержано:

* ровно один источник данных, только `Local` с пустой строкой соединения;
* ровно один набор данных-запрос (`DataSetQuery`) с явными полями
  (`dataPath`/`field`), без выражений представления и выражений
  упорядочивания поля;
* ровно один вариант настроек; настройки по умолчанию обязательны;
* выбранные поля — только поля набора;
* группировки — только простые поля набора; табличная структура настроек,
  пользовательские поля и условное оформление не поддерживаются;
* порядок — только простые поля;
* итоги — только `Сумма(<поле>)`/`Количество(<поле>)`/`Количество()` по
  допущенным полям;
* отбор на уровне настроек — сравнения `Равно`, `НеРавно`, `Больше`,
  `БольшеИлиРавно`, `Меньше`, `МеньшеИлиРавно`, `ВСписке`; левое значение —
  допущенное поле; правое — поле, параметр схемы или безопасное скалярное
  значение;
* параметры — без выражений, значения безопасные (скаляр, дата, UUID,
  ссылка), применяются до компиляции. Массив безопасных скаляров допускается
  внутри схемы/настроек по внутреннему whitelist (настройки данных и отбор);
  это не поддержка `parameters[].value`/array `valueType` в HTTP-запросе.

Отклоняется: несколько источников/наборов, внешние источники, связи наборов,
вычисляемые поля, вложенные схемы, пользовательские и условные макеты,
выражения параметров/полей/итогов вне whitelist, DTD, а также скомпонованный
набор с непустым `Отбор` (`unsupported_generated_filter`).

Порядок: разбор XML → проверка графа схемы и настроек → применение
параметров → компиляция макета (`КомпоновщикМакетаКомпоновкиДанных`) →
полный допуск всех фактически исполняемых query-текстов макета → назначение
допущенного canonical text в набор со сверкой чтением → `Инициализировать`
(`внешние функции = Ложь`, ссылочные поля — по праву `Просмотр`) →
выполнение. Между допуском и `Инициализировать` новых настроек и
преобразований нет.

## 12. Артефакты XLSX

При `output.artifacts`, содержащем `"xlsx"`, сервис формирует XLSX в памяти
(`ТабличныйДокумент.Записать(ПотокВПамяти, ТипФайлаТабличногоДокумента.XLSX)`),
файл на стороне 1С не создаётся. Артефакт передаётся **внутри JSON**:

| Поле | Тип | Значение |
|---|---|---|
| `format` | string | `"xlsx"` |
| `fileName` | string | предлагаемое имя из `reportId`, до 80 символов, без разделителей пути и недопустимых символов; `render.xlsx` по умолчанию |
| `sizeBytes` | number | размер декодированных байтов |
| `sha256` | string | SHA-256 **декодированных байтов**, закодированный в Base64 |
| `sha256Encoding` | string | `"base64"` |
| `contentBase64` | string | содержимое файла в Base64 |

Правила и границы:

* digest — Base64 от бинарного SHA-256, **не hex**; сравнивайте с
  `Base64(SHA256(decoded))`;
* Base64 может быть перенесён по строкам промежуточным звеном — перед
  декодированием удалите пробельные символы;
* `maxArtifactBytes` проверяется до кодирования; при превышении артефакт не
  попадает в ответ;
* если суммарный JSON превышает `maxResponseBytes`, артефакты удаляются с
  конца массива, а в `diagnostics` добавляется `response_too_large` с
  `limitBytes`; уже выданные артефакты остаются;
* сервер **не** возвращает `localPath`, `downloadURL`, ссылку на файл или
  поток: всё содержимое — в `contentBase64`;
* `fileName` — только предложение. Клиент не должен использовать его как
  путь: он обязан построить безопасный путь в доверенном каталоге, проверить
  `sizeBytes` и `sha256` и только затем писать файл;
* сохранение файла — решение вызывающей программы; сервис не знает, сохранили
  ли вы артефакт, и не подтверждает сохранение. Существующий файл не
  перезаписывается неявно: разрешение сохранить не равно разрешению заменить.

`diagnostics[]` (элемент): `{code, message, [artifact], [details],
[limitBytes], [actualBytes]}`. Возможные коды:

| Код | Причина |
|---|---|
| `artifact_format_unsupported` | запрошен формат, отличный от `xlsx` |
| `artifact_export_failed` | XLSX не сформирован в текущем runtime |
| `artifact_too_large` | размер больше `maxArtifactBytes` |
| `response_too_large` | артефакт исключён из-за `maxResponseBytes` |

Пустой `artifacts` при непустом `diagnostics` — штатный частичный результат, а
не «битый файл».

## 13. Ошибки

### 13.1. HTTP-коды

| HTTP | Когда |
|---|---|
| `200` | успех (`success: true`); `success: false` в теле `200` не возвращается |
| `400` | некорректный запрос или отказ допуска |
| `413` | превышение размеров/количеств: `request_too_large`, `query_text_too_long`, `too_many_parameters`, `schema_too_large`, `response_limit_exceeded`, `artifact_too_large` (см. ниже о фактическом поведении) |
| `500` | `internal_error`, `temp_manager_close_error`, `dcs_execution_error`, `dcs_render_error` |
| `403` | нет права `Use` на метод — ответ платформы, тело не JSON-конверт |

`query_execution_error` — это `400`, а не `500`: платформенная ошибка
исполнения (например, незаполненный параметр запроса) относится к классу
`request`.

Три кода объявлены в маппинге HTTP-кодов, но текущий код расширения их не
выбрасывает. `dcs_execution_error` и `dcs_render_error` (заявлены как `500`):
исключение при выполнении СКД приходит как `internal_error` (`500`).
`artifact_too_large` (заявлен как `413`): превышение `maxArtifactBytes` не
выбрасывается, а возвращается диагностикой в успешном ответе (`200`).

### 13.2. Коды отказа

Транспорт и тело: `invalid_request`, `invalid_json`, `request_too_large`.

Язык, формат, лимиты: `unsupported_language`, `unsupported_format`,
`invalid_limits`, `query_text_too_long`, `too_many_parameters`,
`schema_too_large`.

Допуск запроса: `query_parse_error`, `allowed_select_required`,
`lock_not_allowed`, `unsupported_packet`, `unsupported_packet_element`,
`unsupported_operator`, `unsupported_source`, `traversal_limit`,
`duplicate_temp_table`, `unsupported_temp_table_add`,
`unknown_temp_table_destroy`, `duplicate_temp_table_destroy`,
`no_result_select`, `canonical_text_error`, `canonical_roundtrip_mismatch`.

Параметры: `invalid_parameter`, `invalid_parameter_value`,
`duplicate_parameter`, `unsupported_parameter_type`,
`unknown_reference_type`.

Исполнение и результат: `query_execution_error`, `result_unavailable`,
`unsupported_result_value`, `columns_limit_exceeded`,
`response_limit_exceeded`, `temp_manager_close_error`, `internal_error`.

DCS-конверт и схема: `legacy_raw_xml_not_supported`,
`unsupported_schema_version`, `invalid_schema`, `unsupported_schema_format`,
`invalid_schema_xml`, `unsupported_schema_dtd`, `unsupported_schema_graph`.

DCS источники и наборы: `unsupported_data_source`,
`unsupported_dataset_links`, `unsupported_dataset_type`,
`unsupported_dataset_source`, `unsupported_multiple_datasets`,
`unsupported_calculated_fields`, `unsupported_nested_schema`,
`unsupported_nested_datasets`, `unsupported_custom_templates`,
`unsupported_dataset_fields`.

DCS поля, итоги, параметры: `invalid_query_dataset`,
`unsupported_field_expression`, `unsupported_field_order_expression`,
`unsupported_total_field`, `unsupported_total_expression`,
`unsupported_total_group`, `unsupported_parameter_expression`,
`missing_parameter`, `unknown_parameter`.

DCS настройки: `unsupported_settings_variant`, `unsupported_user_fields`,
`unsupported_conditional_appearance`, `unsupported_settings_structure`,
`unsupported_selection_field`, `unsupported_group_field`,
`unsupported_settings_value`, `unsupported_filter`, `unsupported_order`.

DCS компиляция и макет: `unsupported_layout`, `generated_query_empty`,
`generated_query_admission_failed`, `unsupported_generated_filter`,
`unsupported_result`.

Сообщения (`message`) — русский текст; `code` — стабильный идентификатор для
программной обработки. Разбор `message` как инструкции недопустим.

### 13.3. Ответ `403`

Формируется платформой до сервиса, тело — текст платформы (например,
«Недостаточно прав для использования ресурса с данным HTTP методом»), не
JSON-конверт. Клиент должен обрабатывать такое тело как текст, а не как JSON.

### 13.4. Отказ по правам на данные

При наличии `Use`, но отсутствии прав на данные:

* `query/execute` с `ВЫБРАТЬ РАЗРЕШЕННЫЕ` **может** вернуть `200` с пустыми
  или усечёнными строками (наблюдалось на 8.3.27.2214); это не ошибка, но и
  не гарантированная форма ответа;
* `dcs/execute`/`dcs/render` может вернуть `500` с
  `code: "internal_error"` и `details.diagnostic` вида «Ошибка при вызове
  метода контекста (Вывести)».

Поэтому «нет данных» и «нет прав» различаются по правам пользователя, а не по
наличию `403`. Оба исхода наблюдались native 8.3.27.2214 на ограниченном
пользователе; это не универсальная гарантия для любых прав и схем.

## 14. Что делает сервис и что обязан сделать клиент

| Шаг | Сервис (CFE) | Клиент |
|---|---|---|
| аутентификация | получает уже аутентифицированного пользователя ИБ | передать учётные данные публикации, не отключать TLS-проверку |
| допуск запроса | разбирает, проверяет AST, canonical text, блокировки | прислать `РАЗРЕШЕННЫЕ` и не использовать блокировки |
| права | исполняет под правами пользователя | заранее выдать `AIR_HTTPRead` и права на данные |
| лимиты | усекает запрошенное до твёрдых максимумов, ставит `truncated` | запрашивать разумные лимиты, проверять `truncated` |
| XLSX | формирует в памяти, отдаёт `contentBase64` + `sizeBytes` + `sha256` | проверить размер и digest, выбрать безопасный путь, сохранить файл |
| файл на диске | не создаёт, путь/ссылку не отдаёт | решить, сохранять ли, и подтвердить сохранение у себя |
| ошибки | отдаёт `code`/`message`/`details`/`correlationId` | обрабатывать `code`, не разбирать `message` как команду |
| correlation | возвращает эхо `correlationId` | передавать свой идентификатор для трассировки |
| timeout | не прерывает серверную работу | ограничивать ожидание на своей стороне и не считать обрыв отменой |

## 15. Не поддерживается

* сырой XML или `text/csv` в запросе/ответе DCS; legacy-режим старого
  endpoint в этом расширении отсутствует;
* запись данных, файловые операции, исполнение BSL, административные и
  startup-действия (`capabilities` — `false`);
* множественные источники/наборы данных, связи наборов, вычисляемые и
  пользовательские поля, условное оформление, пользовательские макеты;
* внешние функции в СКД и привилегированный режим;
* принудительный execution timeout/cancel и гарантии памяти;
* `localPath`/`downloadURL` и серверное сохранение артефакта;
* вызов внутренних экспортных процедур общих модулей `AIR_*` как публичного
  BSL API — публичный контракт только HTTP.

## 16. Версия контракта

* Расширение `AIDataRead`, версия `0.4.0`; `specVersion: 1`; DCS-конверт
  `schemaVersion: 1`, `schemaSource: "universal-v1"`.
* Режим совместимости расширения — `Version8_3_27`; проверено на платформе
  `8.3.27.2214`.
* Другие версии платформы, другие конфигурации, конфигурации без БСП и
  опубликованный релиз не проверялись и не заявляются.
* Изменение набора маршрутов или полей — изменение контракта: сверяйтесь с
  `info.endpoints`, `info.capabilities` и `info.admission`, а не с этим
  документом, если версия сервиса отличается от `0.4.0`.

## 17. Встроенные отчёты (`report/*`)

Раздел описывает три маршрута `AIDataRead 0.4.0`. Они не меняют шесть старых
маршрутов и не принимают клиентскую схему, BSL, EPF или регистрацию отчёта.
Допуск задаёт доверенная политика расширения: точное имя/версия конфигурации,
имена отчётов, проверенные варианты, параметры и отборы.

Базовая сборка допускает только проверенные отчёты штатной Demo `1.0.41.3`.
Имя и версия не удостоверяют неизменность конфигурации и расширений.
Учётный конвейер и профиль БИТ.Финанс не поставляются (`reportAccounting:false`).

### 17.1. `GET /v1/report/list/`

Тело не используется. Сокращённый пример ответа `200` (один элемент списка):

```json
{
  "success": true,
  "service": "ai-data-read",
  "version": "0.4.0",
  "mode": "report-list",
  "schemaVersion": 1,
  "configuration": {"name": "ДемонстрационноеПриложение", "version": "1.0.41.3"},
  "policy": {
    "scope": "configuration_name_version_allowlist",
    "profile": "demo-1.0.41.3",
    "accountingAvailable": false,
    "variantRequired": true,
    "clientSchemaAccepted": false,
    "clientBslAccepted": false,
    "reportRegistrationAccepted": false
  },
  "reports": [
    {
      "name": "ОстаткиТоваровНаСкладах",
      "variants": [{"name": "Основной", "presentation": "Основной"}],
      "parameters": ["Период"],
      "filters": ["Склад", "Товар"],
      "pipeline": "dcs",
      "runnable": true,
      "runtimeReady": true,
      "readiness": "static_and_runtime"
    }
  ],
  "warnings": [],
  "timings": {"describeMs": 12, "totalMs": 13}
}
```

`runnable` — **статический** допуск политики. `runtimeReady` показывает, что
текущий пользователь прошёл проверку права использования и описание удалось
подготовить. Это не гарантия запуска или проверка состава расширений.
`readiness` — `static_and_runtime` либо `static_only`. Если отчёт пропущен
из-за прав, `warnings` содержит `{code, report, message}` и может называть
отчёт из фиксированной политики, не раскрывая его схему или данные.

Если конфигурация не входит в политику, `list`/`describe`/`execute` отвечают
`422 unsupported_configuration`; частичного списка нет.

### 17.2. `POST /v1/report/describe/`

Запрос:

```json
{"schemaVersion": 1, "report": "ДинамикаПродаж", "correlationId": "describe-1"}
```

Допустимы только `schemaVersion`, `report`, `correlationId`, `requestedUser`;
лишние ключи отклоняются. Ответ `200`:

```json
{
  "success": true,
  "service": "ai-data-read",
  "version": "0.4.0",
  "mode": "report-describe",
  "schemaVersion": 1,
  "configuration": {"name": "ДемонстрационноеПриложение", "version": "1.0.41.3"},
  "correlationId": "describe-1",
  "effectiveUser": "read_user",
  "report": {
    "name": "ДинамикаПродаж",
    "pipeline": "dcs",
    "runnable": true,
    "runtimeReady": true,
    "readiness": "static_and_runtime",
    "variants": [
      {"name": "ПродажиТоваровПоПокупателям", "presentation": "Продажи товаров по покупателям"},
      {"name": "ЖелаемыеУровниПродаж", "presentation": "Желаемые уровни продаж"}
    ],
    "parameters": [
      {"name": "Период", "valueType": "standardPeriod", "required": true, "presentation": "Период"}
    ],
    "filters": [
      {"field": "Покупатель", "comparison": "Equal", "valueType": "reference",
       "typeName": "Справочник.Контрагенты", "presentation": "Покупатель", "required": false},
      {"field": "Товар", "comparison": "Equal", "valueType": "reference",
       "typeName": "Справочник.Товары", "presentation": "Товар", "required": false}
    ]
  },
  "warnings": [],
  "timings": {"totalMs": 9}
}
```

Описание строится из штатной основной схемы компоновки и штатных настроек
варианта. Рекламируются только параметры `date`/`standardPeriod` без выражения
и ограничения использования и только прямые нересурсные поля с однозначным
типом `СправочникСсылка`, для которых схема разрешает отбор. Варианты и поля
не хардкодятся в MCP-клиенте. Тип поля отбора берётся из типизированного
правого значения `Equal` в штатных настройках варианта (`DesignTimeValue`
вида `Справочник.<Имя>.ПустаяСсылка` или уже разрешённая ссылка); при
отсутствии такого значения используется явно заполненный `ТипЗначения` поля
схемы, а при неоднозначности поле не рекламируется.

### 17.3. `POST /v1/report/execute/`

Запрос:

```json
{
  "schemaVersion": 1,
  "report": "ДинамикаПродаж",
  "variant": "ПродажиТоваровПоПокупателям",
  "parameters": [
    {"name": "Период", "valueType": "standardPeriod",
     "start": "2023-05-01T00:00:00", "end": "2023-05-31T23:59:59"}
  ],
  "filters": [
    {"field": "Покупатель", "comparison": "Equal", "valueType": "reference",
     "typeName": "Справочник.Контрагенты",
      "uuid": "11111111-1111-4111-8111-111111111111"}
  ],
  "output": {"format": "json", "artifacts": ["xlsx"]},
  "limits": {"maxRows": 5000, "maxColumns": 200, "maxCells": 200000,
             "maxArtifactBytes": 5242880, "maxResponseBytes": 6291456},
  "correlationId": "run-1"
}
```

`uuid` в примере условный: подставьте идентификатор существующей доступной
ссылки из вашей базы. `variant` обязателен. `Период` обязателен и активируется явно в настройках
варианта; значение `date` передаётся в `value`, значение `standardPeriod` — в
`start`/`end`. Отборы — только `Equal` + типизированная ссылка, разрешённая
описанием; активные ограничения варианта не стираются.

Успешный ответ `200` повторяет форму `dcs/render` (`tableDocument`,
`previewMarkdown`, `artifacts`, `limits`, `diagnostics`) и добавляет:

```json
{
  "mode": "report-execute",
  "report": "ДинамикаПродаж",
  "variant": "ПродажиТоваровПоПокупателям",
  "applied": {
    "pipeline": "dcs",
    "variant": "ПродажиТоваровПоПокупателям",
    "settingsSource": "native_variant",
    "parameters": [
      {"name": "Период", "valueType": "standardPeriod",
       "start": "2023-05-01T00:00:00", "end": "2023-05-31T23:59:59", "used": true}
    ],
    "filters": [
      {"field": "Покупатель", "comparison": "Equal", "valueType": "reference",
       "typeName": "Справочник.Контрагенты",
       "uuid": "11111111-1111-4111-8111-111111111111",
       "presentation": "Пример покупателя", "used": true}
    ]
  }
}
```

`applied` фиксирует, что значения **присвоены** штатным настройкам варианта
(assigned settings), а не доказывает фактическое влияние на результат.
Совпадающий активный `Equal`-отбор принимается без перезаписи; активный
`Equal` с другим значением или активный другой оператор — `422
report_filter_conflict`, остальные ограничения не удаляются. Фактическое
влияние периода/отбора проверяйте контрольным чтением или собственным
сценарием, а не только по `applied`.

### 17.4. Ошибки `report/*`

Коды `400`: `unknown_report`, `invalid_report_variant`,
`unknown_report_parameter`, `invalid_report_parameter_type`,
`report_parameter_required`, `duplicate_report_parameter`,
`unknown_report_filter_field`, `invalid_report_filter_operator`,
`invalid_report_filter_type`, `invalid_report_filter_value`,
`duplicate_report_filter`, `report_filter_reference_not_found`,
`report_filter_required`,
`invalid_report_request`, `invalid_report_parameter`, `invalid_report_filter`,
`too_many_report_parameters`, `too_many_report_filters`,
`invalid_report_limits`, `unsupported_report_output`,
`unsupported_schema_version`.

Коды `422`: `unsupported_configuration`, `report_unavailable`,
`report_schema_unavailable`, `report_variant_unavailable`,
`report_settings_failed`, `report_settings_unavailable`,
`report_parameter_unavailable`, `report_filter_conflict`,
`report_execution_failed`,
`report_filter_field_unavailable`, `report_filter_not_audited`,
`report_parameter_not_audited`, `report_filter_type_not_audited`,
`report_filter_type_mismatch`, `report_filter_field_type_unverified`,
`report_parameter_type_unverified`,
`report_pipeline_unavailable`, `report_context_unverifiable`,
`report_request_incomplete`.

Коды `403`: `report_use_denied` — у текущего пользователя нет права
`Использование` отчёта; проверка выполняется до `Отчеты[...].Создать()`.
`requestedUser` остаётся диагностическим hint и не меняет пользователя.
В структурированных ошибках `report/*` возвращаются `effectiveUser`,
`requestedUser`, `requestedUserApplied=false` и `requestedUserRole`, чтобы
отличить аутентифицированного пользователя от hint. `list` доступных отчётов
не перечисляет и возвращает `200` с пустым `reports`; `describe`/`execute`
дают `403 report_use_denied`.

### 17.5. Границы

Базовая политика допускает только `ДемонстрационноеПриложение 1.0.41.3`.
Нативные проверки отчётов в Demo проводятся со сборкой под `Taxi`, а не с
релизным CFE под `TaxiEnableVersion8_2`. Другие конфигурации и версии,
произвольный BSL/EPF и сохранение пользовательских настроек не поддерживаются.
Отчётные MCP-инструменты есть в Go `0.4.0`; переходный Python `0.1.0` остаётся с шестью
базовыми инструментами и в релиз не входит.
