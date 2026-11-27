# Discord Mute Sync

Приватный групповой список мутов для Discord Desktop. Прототип плагина Vencord открывает общую панель для выбранного пользователя. Записи синхронизируются по WebSocket. Участники применяют личные муты в Discord и при необходимости подтверждают их вручную.

[English](README.md) · [Установка и приглашения](INSTALLATION.md) · [Архитектура](ARCHITECTURE.md) · [Результаты тестов](TEST_RESULTS.md) · [Готовность к выпуску](RELEASE_READINESS.md)

Для локальной проверки выполните `make test` и `make build`. Для запуска по HTTPS настройте `.env` и выполните `docker compose up -d --build`. Сервер распространяется по MIT, плагин Vencord по GPL-3.0-or-later.
