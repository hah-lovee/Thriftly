

> **Статус:** v2 — исправления после ревью v1. Подробности в разделе 10.  
> **Назначение:** единый источник для frontend и последующей OpenAPI 3.1-спецификации.  
> **Изменения:** см. историю в конце файла.

## Содержание

1. Общие правила
2. Коды ошибок
3. Доменные модели (публичные DTO)
4. Эндпоинты MVP
5. Сценарии и ограничения для frontend
6. Вне подтверждённого списка MVP
7. CORS
8. Открытые вопросы
9. Сверка с реализацией
10. История изменений

---

## 1. Общие правила

### 1.1. Формат обмена

- Тело запросов и ответов — JSON (`Content-Type: application/json`), если для эндпоинта не указано иное.
- **Стиль имён в JSON — `camelCase`**: `productId`, `priceKopecks`, `isAdmin`, `shipmentId`.
- Идентификаторы сущностей — строки UUID, например `018f3c2a-7b1e-7c4d-9a2f-3e5b6c7d8e9f`.
- **Цена — `priceKopecks`, `int64`, строго `> 0`.** Никаких рублей и дробей.
- **Даты и время — RFC 3339 / ISO 8601 в UTC**, например `2026-11-30T14:30:03Z`.
- **Массивы никогда не `null`:** пустой список всегда `[]` (`items`, `photos`). Строковые поля тоже не `null`: `production` и `description` — всегда строки, возможно пустые. Единственное исключение, где `null` разрешён, помечено явно (`user.username`).
- Роль и идентификатор пользователя **никогда** не принимаются из тела или query-параметров.

### 1.2. Авторизация и идентификация

|Режим|Заголовки|Статус|
|---|---|---|
|Dev|`X-Telegram-ID: 123456789` (обязательный); `X-Telegram-Username: durov` (необязательный)|реализуется в первом срезе|
|Prod|`Authorization: tma <initData>` (Telegram Mini Apps)|не реализовано, зафиксировано на будущее|

- Все маршруты `/api/*` требуют авторизации. Публичных маршрутов нет (кроме служебного `GET /healthz`).
- Клиентские операции доступны любому авторизованному пользователю.
- Админские операции — только пользователю с `isAdmin = true`.
- Публичной регистрации администратора нет; админом пользователя делает владелец (флаг в базе).
- Отсутствие/невалидность заголовка → `401 unauthorized`.
- Не админ на админском маршруте → `403 forbidden`.
- Пользователь создаётся автоматически при первом запросе. `username` обновляется при каждом входе, если пришёл; он может отсутствовать у пользователя Telegram.

В dev фронт берёт данные из `window.Telegram.WebApp.initDataUnsafe.user` и кладёт в заголовки. В prod — строка `initData` в `Authorization`.

**Проверить при реализации:** префикс `tma` для заголовка принят в документации Telegram Mini Apps; сверить с актуальным текстом.

### 1.3. Формат ошибки

```json
{
  "error": {
    "code": "product_already_booked",
    "message": "Товар уже забронирован"
  }
}
```

- `code` — стабильный, машиночитаемый, для ветвления на фронте.
- `message` — человекочитаемый, для показа пользователю.
- `500` — всегда `internal` / «Внутренняя ошибка», без деталей. Детали — в лог.

### 1.4. Пагинация и сортировка

Query: `?limit=20&offset=0`

- `limit` — default `20`, max `100`.
- `offset` — default `0`, `>= 0`.
- Некорректные значения → `400 invalid_request`.

Ответ:

```json
{ "items": [ ... ], "hasMore": true }
```

- `total` **не возвращается** — избегаем `COUNT(*)` на каждой ленте.
- Форма списка **везде `items`** — единый конверт.
- Реализация `hasMore`: запрашивать `limit + 1` строк, отдавать `limit`; лишняя строка означает, что есть продолжение.

Порядок элементов (должен быть стабильным, иначе страницы будут пересекаться):

|Список|Сортировка|
|---|---|
|`GET /api/products`|дата завоза — новые сверху; при равенстве — по `id`|
|`GET /api/bookings/my`|`deadline` по убыванию, затем `id` (срок брони постоянный, поэтому порядок совпадает с порядком создания)|
|`GET /api/bookings`|`deadline` по возрастанию (самые срочные первыми), затем `id`|

---

## 2. Коды ошибок

|HTTP|code|Когда|
|--:|---|---|
|400|`invalid_request`|Битый JSON, отсутствуют обязательные поля, невалидные query|
|400|`product_invalid`|`ErrProductInvalid`|
|400|`booking_invalid`|`ErrBookingInvalid`|
|401|`unauthorized`|Нет/невалидный заголовок авторизации|
|403|`forbidden`|Не админ / чужая бронь|
|404|`product_not_found`|`ErrProductNotFound`|
|404|`shipment_not_found`|`ErrShipmentNotFound`|
|404|`booking_not_found`|`ErrBookingNotFound`|
|409|`product_already_sold`|`ErrProductAlreadySold`|
|409|`product_already_booked`|`ErrProductAlreadyBooked`|
|409|`product_invalid_status_transition`|`ErrProductInvalidStatusTransition`|
|409|`product_not_sold`|`ErrProductNotSold`|
|409|`booking_invalid_status_transition`|`ErrBookingInvalidStatusTransition`|
|409|`booking_not_expired`|`ErrBookingNotExpired`|
|409|`booking_deadline_passed`|`ErrBookingDeadlinePassed`|
|500|`internal`|Всё остальное|

Тексты `message` на русском; для `product_not_found` — «Товар не найден», для `shipment_not_found` — «Завоз не найден», для `booking_not_found` — «Бронь не найдена».

---

## 3. Доменные модели (публичные DTO)

### 3.1. Product

```json
{
  "id": "018f3c2a-7b1e-7c4d-9a2f-3e5b6c7d8e9f",
  "name": "Кожаная куртка",
  "priceKopecks": 500000,
  "production": "Италия",
  "description": "Чёрная кожаная куртка",
  "status": "available",
  "photos": ["https://cdn.example.com/p/1.jpg"],
  "shipmentId": "018f3c2b-0000-7000-8000-000000000001"
}
```

- `priceKopecks: int64`, строго `> 0`.
- `status`: `available` | `booked` | `sold`. **Вычисляется** сервером: `sold=true` → `sold`; иначе есть активная бронь → `booked`; иначе `available`.
- `photos: []` — пустой массив, если нет фото.
- Внутренний `isSold` **не отдаётся**.
- `shipmentId` — UUID завоза.

### 3.2. Booking — базовый DTO (клиент; также ответ на действия)

```json
{
  "id": "018f3c2c-1111-7000-8000-000000000002",
  "productId": "018f3c2a-7b1e-7c4d-9a2f-3e5b6c7d8e9f",
  "status": "pending",
  "deadline": "2026-12-01T14:30:03Z"
}
```

- `status`: `pending` | `confirmed` | `rejected` | `cancelled` | `expired` | `fulfilled`.
- **Клиенту в `/api/bookings/my` отдаются настоящие статусы** (не схлопываются). Схлопывание `rejected/cancelled/expired` → «не забронирован» относится только к **статусу товара** (раздел 3.1), не к истории своих броней.
- `deadline` — один на всю бронь, не пересчитывается.
- Этот же DTO возвращается в ответах на `POST /api/products/{id}/bookings`, `cancel`, `confirm` и `reject`.

### 3.3. Booking — административный DTO (только в списке `GET /api/bookings`)

```json
{
  "id": "018f3c2c-1111-7000-8000-000000000002",
  "status": "pending",
  "deadline": "2026-12-01T14:30:03Z",
  "user": {
    "id": "018f3c2d-2222-7000-8000-000000000003",
    "telegramId": 123456789,
    "username": "durov"
  },
  "product": {
    "id": "018f3c2a-7b1e-7c4d-9a2f-3e5b6c7d8e9f",
    "name": "Кожаная куртка",
    "priceKopecks": 500000,
    "status": "booked"
  }
}
```

- `user.username: string | null` — единственное поле, где `null` допустим.
- `product` вложен, чтобы фронт не делал N+1.
- После `confirm`/`reject` админ получает базовый DTO (3.2); интерфейс обновляет список повторным запросом.

### 3.4. Shipment

```json
{
  "id": "018f3c2b-0000-7000-8000-000000000001",
  "date": "2026-11-30T14:30:03Z"
}
```

- `date` — **RFC 3339 UTC** (момент времени, как `time.Time` в домене).

### 3.5. User (для `/api/me`)

```json
{ "id": "018f3c2d-2222-7000-8000-000000000003", "telegramId": 123456789, "isAdmin": false }
```

---

## 4. Эндпоинты MVP

### 4.1. `GET /api/me`

- **Доступ:** авторизованный.
- **Назначение:** текущий пользователь (создаётся автоматически при первом входе).
- **200** → `User` (3.5).
- **Ошибки:** `401`, `500`.

### 4.2. `POST /api/shipments`

- **Доступ:** админ.
- **Тело:**

```json
{ "date": "2026-11-30T14:30:03Z" }
```

- **201** → `Shipment` (3.4).
- **Ошибки:** `400 invalid_request`, `401`, `403`, `500`.

### 4.3. `POST /api/shipments/{id}/products`

- **Доступ:** админ.
- **Path:** `id` — UUID завоза.
- **Тело:**

```json
{ "name": "Кожаная куртка", "priceKopecks": 500000, "production": "Италия", "description": "Чёрная кожаная куртка" }
```

- **201** → `Product` (3.1), `status: "available"`, `photos: []`.
- **Ошибки:** `400 invalid_request` | `product_invalid`, `401`, `403`, `404 shipment_not_found`, `500`.

### 4.4. `POST /api/products/{id}/photos`

- **Доступ:** админ.
- **Назначение:** загрузка фото. **Вне первого среза MVP**, контракт фиксирует форму на будущее.
- **Тело:** `multipart/form-data`, поле `file`.
- **201**

```json
{ "url": "https://cdn.example.com/p/1.jpg" }
```

- **Ошибки:** `400 invalid_request`, `401`, `403`, `404 product_not_found`, `500`.
- **TODO (при реализации):** допустимые MIME-типы, лимит размера.

### 4.5. `GET /api/products`

- **Доступ:** авторизованный (все).
- **Query:** `limit`, `offset`.
- **200**

```json
{
  "items": [ Product, Product ],
  "hasMore": true
}
```

- **Ошибки:** `400 invalid_request` (битые query), `401`, `500`.

### 4.6. `GET /api/products/{id}`

- **Доступ:** авторизованный.
- **200** → `Product`.
- **Ошибки:** `401`, `404 product_not_found`, `500`.

### 4.7. `POST /api/products/{id}/bookings`

- **Доступ:** любой авторизованный пользователь (администратор тоже может создать заявку).
- **Тело:** не требуется. Пользователь определяется из заголовков авторизации.
- **201** → `Booking` (3.2), `status: "pending"`, `deadline` — момент создания + срок брони, заданный на сервере.
- **Ошибки:** `401`, `404 product_not_found`, `409 product_already_booked` | `product_already_sold`, `500`.

### 4.8. `GET /api/bookings/my`

- **Доступ:** авторизованный.
- **Query:** `limit`, `offset`.
- **200**

```json
{ "items": [ Booking ], "hasMore": false }
```

- **Ошибки:** `400 invalid_request`, `401`, `500`.

### 4.9. `POST /api/bookings/{id}/cancel`

- **Доступ:** автор брони.
- **Тело:** не требуется.
- **200** → `Booking` (3.2) с `status: "cancelled"`.
- **Правила:** отмена допустима из `pending` и `confirmed` независимо от времени.
- **Ошибки:** `401`, `403 forbidden` (чужая бронь), `404 booking_not_found`, `409 booking_invalid_status_transition`, `500`.

### 4.10. `GET /api/bookings`

- **Доступ:** админ.
- **Query:** `limit`, `offset`, опционально `status` (значение из 3.2).
- **200**

```json
{ "items": [ AdminBooking ], "hasMore": true }
```

- **Ошибки:** `400 invalid_request`, `401`, `403`, `500`.

### 4.11. `POST /api/bookings/{id}/confirm`

- **Доступ:** админ.
- **Тело:** не требуется.
- **200** → `Booking` (3.2) с `status: "confirmed"`.
- **Правила:** переход только `pending` → `confirmed`; просроченную заявку подтвердить нельзя.
- **Ошибки:** `401`, `403`, `404 booking_not_found`, `409 booking_invalid_status_transition` | `booking_deadline_passed`, `500`.

### 4.12. `POST /api/bookings/{id}/reject`

- **Доступ:** админ.
- **Тело:** не требуется (причина отклонения в MVP не передаётся).
- **200** → `Booking` (3.2) с `status: "rejected"`.
- **Правила:** переход только `pending` → `rejected`; просроченную заявку отклонить нельзя.
- **Ошибки:** `401`, `403`, `404 booking_not_found`, `409 booking_invalid_status_transition` | `booking_deadline_passed`, `500`.

---

## 5. Сценарии и ограничения для frontend

1. **Статус товара вычисляемый.** Фронт показывает `status` из API, не вычисляет сам.
2. **Одна активная бронь на товар.** Даже если UI показал «свободен», сервер вернёт `409 product_already_booked` при гонке.
3. **Дедлайн важен.** `pending`/`confirmed` не гарантируют активность после `deadline`; ровно в момент дедлайна бронь ещё активна, просроченной она становится строго после.
4. **История броней сохраняется.** `rejected/cancelled/expired/fulfilled` не удаляются; клиент видит их в `/api/bookings/my` с настоящими статусами.
5. **Роль и user ID — только из контекста.** Передать чужой `userId` нельзя.
6. **Клиент не видит личность другого бронирующего.** В клиентских DTO `user` отсутствует; в административном — есть.
7. **Списки можно листать только вперёд по `offset`;** `hasMore = false` означает конец.

---

## 6. Вне подтверждённого списка MVP

| Возможность                       | Состояние                                           |
| --------------------------------- | --------------------------------------------------- |
| Админ отменяет бронь              | Решено не делать в MVP; вернуться по запросу        |
| Продажа товара (`Fulfill`/`Sell`) | В домене, маршрут не согласован                     |
| Отмена продажи (`UnSell`)         | В домене, маршрут не согласован                     |
| Избранное (add/remove/list)       | В ролевой модели, маршруты не согласованы           |
| Регистрация клиента               | Не нужна: пользователь создаётся при первом запросе |
| Регистрация админа                | Публичной нет                                       |
| Фоновое истечение броней          | Системный сценарий, HTTP-маршрута нет               |

Не добавлять в фронт-клиент до согласования.

---

## 7. CORS

Применяется к группе `/api/*` при деплое. В dev с прокси-фронтом может не понадобиться, но политика фиксируется заранее.

```
Access-Control-Allow-Origin: <origin из конфига, не "*">
Access-Control-Allow-Methods: GET, POST, OPTIONS
Access-Control-Allow-Headers: Content-Type, X-Telegram-ID, X-Telegram-Username, Authorization
Access-Control-Allow-Credentials: false
Access-Control-Max-Age: 600
```

- Список разрешённых origins берётся из конфига (dev: адрес локального фронта, prod: домен фронта). Явный список безопаснее, чем `*`; `*` не используем.
- Заголовки авторизации нестандартные, поэтому браузер перед запросом шлёт preflight: `OPTIONS /api/*` → `204 No Content`, и все используемые заголовки должны быть перечислены в `Allow-Headers`.
- `Allow-Credentials: false` — авторизация заголовком, не cookie.

---

## 8. Открытые вопросы

### Backend

- [ ] Точные `binding`-теги DTO (сверить с реализацией).
- [ ] Формат `POST /products/{id}/photos` при реализации (MIME, лимит).

### Продуктовые

- [ ] Длительность дедлайна: задаётся конфигурацией (`BOOKING_TTL`), значение по умолчанию согласовать с владельцами магазина.
- [ ] Состав фильтров админской очереди (сейчас только `status`).
- [ ] Нужна ли причина отклонения в запросе (сейчас нет).
- [ ] Как клиент видит `fulfilled` (после появления продажи).

---

## 9. Сверка с реализацией (перед «утверждено»)

- [ ] `writeError`: коды `product_invalid`, `booking_invalid`; удалить `user_not_found`; добавить `ErrShipmentNotFound` → `404 shipment_not_found`.
- [ ] `writeError`: тексты «Товар не найден», «Завоз не найден», «Бронь не найдена».
- [ ] `users`: миграция `username text null`; `Identity` и `UserStore.GetOrCreateByTelegramID` получают `username`; в dev — необязательный заголовок `X-Telegram-Username`.
- [ ] Репозиторий: `ListBookings` возвращает элементы с пользователем и товаром (для админского DTO); `UpdateBooking` может возвращать обычную бронь.
- [ ] После согласования — OpenAPI 3.1 + генерация клиента.

---

## 10. История изменений

- **v1** — зафиксированы: camelCase, `priceKopecks`, пагинация `limit/offset` + `hasMore`, конверт `items`, DTO без `isSold` (только `status`), `photos` в DTO, `shipmentId`, `200` на действия с бронью, настоящие статусы в `/api/bookings/my`, клиентский и админский DTO брони, `GET /api/me`, `X-Telegram-ID` (dev), коды `product_invalid`/`booking_invalid`, `user_not_found` удалён, даты RFC 3339 UTC, UUID в примерах, `users.username`, политика CORS.
- **v2** — убран `createdAt` из всех DTO (нет в домене и базе); добавлена сортировка списков (1.4); код `shipment_not_found` для несуществующего завоза; из ошибок `cancel` убран `booking_deadline_passed`, в `reject` добавлен; админский DTO брони только в списке, а ответы на `confirm`/`reject` — базовый DTO; `X-Telegram-Username` и `username` в `Identity`; правило «массивы не `null`»; префикс `Authorization: tma`; создание заявки доступно любому авторизованному; исправлено обоснование CORS; `hasMore` через `limit + 1`; открытые вопросы обновлены.