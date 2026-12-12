# HTTP-примеры: curl

Переносимые команды для шести базовых маршрутов `AIDataRead 0.4.0`; отчётные маршруты — §17 HTTP-REFERENCE. Секретов в файле
нет: адрес и учётные данные берутся из переменных окружения.

```bash
# Адрес публикации без завершающего "/" и учётная запись с ролью AIR_HTTPRead
# и правами на данные. Пароль в файле не хранится: `curl -u "$AIDR_USER"`
# запрашивает его интерактивно.
export AIDR_BASE="https://1c.example.local/base"
export AIDR_USER="<учётная запись>"
```

> Для неинтерактивного запуска (CI) передайте учётные данные способом,
> принятым в вашем окружении (например, файл с правами 0600 и
> `--netrc-file`, или `-u "$AIDR_USER:$AIDR_PASS"` с паролем, подставленным
> из хранилища секретов). Не храните пароль в репозитории, истории команд и
> открытых переменных окружения.
>
> Используйте HTTPS. Не добавляйте `curl -k`/`--insecure`: это отключает
> проверку сертификата сервера.

## 1. Доступность

```bash
curl -sS -u "$AIDR_USER" -w '\nHTTP %{http_code}\n' \
  "$AIDR_BASE/hs/ai-data-read/ping/"
```

## 2. Контракт и ограничения

```bash
curl -sS -u "$AIDR_USER" "$AIDR_BASE/hs/ai-data-read/info/"
```

## 3. Проверка запроса без выполнения

```bash
curl -sS -u "$AIDR_USER" \
  -H 'Content-Type: application/json; charset=utf-8' \
  --data-binary @query-validate.request.json \
  "$AIDR_BASE/hs/ai-data-read/v1/query/validate/"
```

## 4. Выполнение запроса (JSON)

```bash
curl -sS -u "$AIDR_USER" \
  -H 'Content-Type: application/json; charset=utf-8' \
  --data-binary @query-execute.request.json \
  "$AIDR_BASE/hs/ai-data-read/v1/query/execute/"
```

CSV вместо строк JSON: замените в теле `"output": {"format": "json"}` на
`"output": {"format": "csv"}` — CSV придёт строкой в `result.csv`.

## 5. СКД в коллекцию значений

```bash
curl -sS -u "$AIDR_USER" \
  -H 'Content-Type: application/json; charset=utf-8' \
  --data-binary @dcs-execute.request.json \
  "$AIDR_BASE/hs/ai-data-read/v1/dcs/execute/"
```

## 6. СКД в табличный документ + XLSX

```bash
curl -sS -u "$AIDR_USER" \
  -H 'Content-Type: application/json; charset=utf-8' \
  --data-binary @dcs-render.request.json \
  "$AIDR_BASE/hs/ai-data-read/v1/dcs/render/"
```

Ответ выводится на stdout целиком (редирект не нужен). В нём:
`artifacts[0].contentBase64` — XLSX в Base64, `artifacts[0].sizeBytes` — размер
декодированных байтов, `artifacts[0].sha256` — SHA-256 этих байтов,
закодированный в Base64 (`sha256Encoding: "base64"`).

Проверку и сохранение выполняет вызывающая программа, а не оболочка:
удалите пробельные символы из Base64, декодируйте, сверьте длину с
`sizeBytes` и вычислите SHA-256 декодированных байтов — он должен совпасть с
`sha256`. Сохраняйте файл только после этого, только в доверенный каталог и не
перезаписывая существующий файл без отдельного разрешения. Готовый разбор и
сохранение: [AIDataRead_DcsXlsx.bsl](../bsl/AIDataRead_DcsXlsx.bsl).

Если `artifacts` пуст — смотрите `diagnostics[].code`
(`artifact_too_large`, `artifact_export_failed`, `response_too_large`,
`artifact_format_unsupported`). Это штатный частичный результат.

## Ожидаемые HTTP-коды

| Код | Значение |
|---|---|
| `200` | успех (`success: true`) |
| `400` | некорректный запрос или отказ допуска |
| `413` | превышен размер запроса/ответа/артефакта по лимиту ответа |
| `403` | нет права `Use` на метод (ответ платформы, не JSON-конверт) |
| `500` | внутренняя ошибка, в том числе отказ платформы при нехватке прав на данные |

Пример ошибки: [../json/error.response.sample.json](../json/error.response.sample.json).
