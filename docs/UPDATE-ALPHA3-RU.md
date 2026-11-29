# Обновление Debian 12 AMD64 до v0.1.0-alpha.3

Пакет предназначен для существующего сервиса `mute-sync.service`. Alpha.3 использует схему SQLite и протокол плагина Alpha.2. Windows-установщик Alpha.2 можно продолжать использовать. Caddy и `/etc/mute-sync/config` оставьте без правок.

## Подготовка

Перенесите `mute-sync-server-linux-amd64` и `SHA256SUMS` в один каталог на Debian. Выполните команды на сервере из этого каталога. Запускайте процедуру в согласованное окно обслуживания.

```sh
set -eu
sha256sum -c SHA256SUMS
sudo systemctl is-active mute-sync.service
backup=$(sudo mktemp -d /var/backups/mute-sync-alpha3.XXXXXX)
sudo cp -p /usr/local/bin/mute-sync-server "$backup/mute-sync-server.alpha2"
sudo cp -p /etc/mute-sync/config "$backup/config"
sudo env MUTE_DB=/var/lib/mute-sync/mute.sqlite \
  /usr/local/bin/mute-sync-server backup "$backup/mute.sqlite"
printf 'Backup: %s\n' "$backup"
```

Запишите путь к копии. Команда `backup` создаёт согласованный снимок работающей SQLite, включая сохранённые изменения WAL. Если установлен `sqlite3`, дополнительно проверьте снимок командой `sudo sqlite3 -readonly "$backup/mute.sqlite" 'PRAGMA integrity_check;'`. Ожидаемый ответ — `ok`.

## Замена бинарника

```sh
staged=$(sudo mktemp /usr/local/bin/.mute-sync-server.alpha3.XXXXXX)
sudo install -o root -g root -m 0755 mute-sync-server-linux-amd64 "$staged"
sudo mv -T "$staged" /usr/local/bin/mute-sync-server
sudo systemctl restart mute-sync.service
sudo systemctl is-active mute-sync.service
curl --fail --silent --show-error http://127.0.0.1:8080/healthz
curl --fail --silent --show-error https://az-mutesync.duckdns.org/healthz
```

Проверьте вход в панель администратором группы `friends` и обычным участником. Администратор увидит **Invite members**, введёт действующий пароль группы и нажмёт **Generate invitation** и **Copy invitation**. Передайте сообщение только нужному получателю. У приглашения роль `member`, срок 24 часа и одна активация. После копирования панель очищает подготовленный текст. При ошибке сервиса посмотрите `sudo journalctl -u mute-sync.service -n 50 --no-pager`.

## Откат

Подставьте записанный путь `backup`. Штатный откат меняет только бинарник и сохраняет новые записи, принятые после обновления.

```sh
backup=/var/backups/mute-sync-alpha3.ПОДСТАВЬТЕ_СВОЙ_КАТАЛОГ
staged=$(sudo mktemp /usr/local/bin/.mute-sync-server.rollback.XXXXXX)
sudo install -o root -g root -m 0755 "$backup/mute-sync-server.alpha2" "$staged"
sudo mv -T "$staged" /usr/local/bin/mute-sync-server
sudo systemctl restart mute-sync.service
curl --fail --silent --show-error http://127.0.0.1:8080/healthz
```

Восстанавливайте снимок SQLite только при повреждении текущей базы или по отдельному решению. Сначала остановите сервис, сохраните текущую SQLite и её файлы `-wal` и `-shm` отдельно. Затем восстановите проверенный снимок с прежними владельцем и правами и запустите сервис. Такой откат теряет операции после создания снимка.
