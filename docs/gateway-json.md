# JSON в Gateway

Для JSON DTO используется easyjson v0.9.0. Перед конкретной структурой ставится
`//easyjson:json`; поля описываются обычными тегами `json`. Структуры только для
query-параметров и внутренние модели размечать не нужно. Для aliases генерация
выполняется у исходного типа, например ErrorResponse в httpresponse.

Из корня репозитория:

```sh
make generate
go test ./services/gateway/...
```

Команда автоматически находит размеченные файлы DTO. Файлы `*_easyjson.go`
создаются рядом с исходниками, сохраняются в git и не редактируются вручную.
Генерация использует версию Go из `go.mod` и стандартный набор экспериментов,
чтобы результат совпадал с окружением CI. При необходимости Go загрузит нужный toolchain.
После изменения полей нужно повторить `make generate`. Генерация protobuf
остаётся в отдельных целях `make proto-*`.

HTTP-запросы читаются через easyjson.Unmarshal, ответы — через общий
httpresponse.WriteJSON. WebSocket использует тот же сериализатор и easyjson
для разбора команд. Для произвольных значений без интерфейса easyjson.Marshaler
сохраняется encoding/json.

UpdateProfileRequest и запросы создания/изменения OnlineConf используют
`//easyjson:skip` и собственные методы в nullable_json.go. Внутри они применяют
encoding/json: здесь важно отличать отсутствующее поле от явно переданного null.
Автоматический декодер easyjson пропускает null до обработки поля.

Для обычных DTO включён disallow_unknown_fields. Ограничение easyjson v0.9.0:
неизвестное поле со значением null также пропускается. WebSocket и webhook
ЮKassa допускают дополнительные поля, как и до перехода на easyjson.

Проверки в dto/unit_tests и httpresponse/unit_tests покрывают формат ответов,
null, ошибки разбора, команды WebSocket и уведомления ЮKassa. Makefile и CI
исключают protobuf, easyjson, моки и каталоги тестов из отчёта покрытия через
scripts/filter-coverage.py.
