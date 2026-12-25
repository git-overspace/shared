# Библиотека общего кода

Репозиторий содержит пакеты общего кода проектов OverSpace.

* [`lifecycle`](./lifecycle/README.md) — интерфейс остановки компонентов.
* [`lifecycle/service`](./lifecycle/service/README.md) — запуск, остановка и перезапуск управляемых компонентов.
* [`server`](./server/README.md) — HTTP-сервер с управляемой остановкой и асинхронным обслуживанием слушателей.
* [`proxy/simple`](./proxy/simple/README.md) — простой обработчик HTTP-прокси и пример сервера.
* [`proxy/selective`](./proxy/selective/README.md) — обработчик HTTP-прокси с правилами маршрутизации по адресу назначения.
* [`proxy/handlers/forward`](./proxy/handlers/forward/README.md) — пересылка HTTP-запросов и WebSocket Upgrade.
* [`proxy/handlers/tunnel`](./proxy/handlers/tunnel/README.md) — TCP-туннели через HTTP CONNECT.
* [`proxy/utils`](./proxy/utils/README.md) — проверка и нормализация адресов прокси.
* [`utils/config`](./utils/config/README.md) — поиск, чтение и создание конфигурационных файлов TOML.
* [`utils/log`](./utils/log/README.md) — интерфейсы и адаптеры журналирования.
* [`utils/opts`](./utils/opts/README.md) — функциональные опции.

Проверка из корня модуля: `go test ./...`.
