# Библиотека общего кода

Репозиторий содержит пакеты общего кода проектов OverSpace.

* [`lifecycle`](./lifecycle/README.md) — интерфейс остановки компонентов.
* [`lifecycle/service`](./lifecycle/service/README.md) — запуск, остановка и перезапуск управляемых компонентов.
* [`server`](./server/README.md) — HTTP-сервер с управляемой остановкой и асинхронным обслуживанием слушателей.
* [`utils/config`](./utils/config/README.md) — поиск, чтение и создание конфигурационных файлов TOML.
* [`utils/log`](./utils/log/README.md) — интерфейсы и адаптеры журналирования.
* [`utils/opts`](./utils/opts/README.md) — функциональные опции.

Проверка из корня модуля: `go test ./...`.

[Журнал изменений](./CHANGELOG.md).
