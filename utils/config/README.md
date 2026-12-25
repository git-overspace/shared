# Конфигурационные файлы

Пакет читает и создаёт конфигурационные файлы TOML. `Load(&cfg, filename)` заполняет переданную структуру, сохраняя значения полей, которых нет в файле. Неизвестные ключи отклоняются. `Save(&cfg, filename)` создаёт недостающие каталоги и записывает новый файл, не перезаписывая существующий. `Encode` и `Decode` работают с байтами и принимают кодировщик или декодировщик формата.

По умолчанию имена полей записываются в `snake_case`; тег `mapstructure` позволяет задать другое имя. Тег `comment` добавляет комментарий к полю или секции при сохранении. Длительности задаются строками вида `"10s"`, а поля типа `*url.URL` — строками URL.

В имени файла `~/` означает домашний каталог. В строковых настройках с именем, оканчивающимся на `_path`, префикс `./` означает каталог конфигурационного файла, а `~/` — домашний каталог.

## Поиск файла

`Filename(appName)` сначала проверяет `.<appName>/config.toml` в текущем каталоге, затем следующие пути по порядку:

| Система | Пути после текущего каталога |
| --- | --- |
| Linux | `~/.<appName>/config.toml`, `~/.config/<appName>/config.toml`, `/etc/<appName>/config.toml` |
| macOS | `~/Library/Application Support/<appName>/config.toml`, `/Library/Application Support/<appName>/config.toml` |
| Windows | `%APPDATA%\<appName>\config.toml`, `%LOCALAPPDATA%\<appName>\config.toml`, `%PROGRAMDATA%\<appName>\config.toml` |

Если файла нет, функция возвращает путь для создания в пользовательском каталоге: `~/.config` на Linux, `~/Library/Application Support` на macOS или `%APPDATA%` на Windows.
