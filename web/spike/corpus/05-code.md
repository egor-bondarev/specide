# Примеры кода

Запрос:

```http
GET /api/v1/limits HTTP/1.1
Authorization: Bearer <token>
```

Альтернативные ограждения:

~~~sql
SELECT * FROM limits WHERE client_id = :id;
~~~

Код с отступом:

    curl -X POST https://example.com/payments

Инлайн с обратной кавычкой внутри: `` a`b ``.
