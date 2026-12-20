# Библиотека общего кода

Репозиторий содержит пакеты общего кода проектов OverSpace.

* [`lifecycle`](./lifecycle/README.md) — интерфейс остановки компонентов.
* [`lifecycle/service`](./lifecycle/service/README.md) — запуск, остановка и перезапуск управляемых компонентов.
* [`proxy/server`](./proxy/server/README.md) — основной сервер приложения.
* [`proxy/simple`](./proxy/simple/README.md) — простой обработчик HTTP-прокси и пример сервера.
* [`proxy/handlers/forward`](./proxy/handlers/forward/README.md) — пересылка HTTP-запросов и WebSocket Upgrade.
* [`proxy/handlers/tunnel`](./proxy/handlers/tunnel/README.md) — TCP-туннели через HTTP CONNECT.
* [`proxy/utils`](./proxy/utils/README.md) — проверка и нормализация адресов прокси.
* [`utils/log`](./utils/log/README.md) — интерфейсы и адаптеры журналирования.
* [`utils/opts`](./utils/opts/README.md) — функциональные опции.

Проверка из корня модуля: `go test ./...`.
