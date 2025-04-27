# p2p-crypto — кросс-спред спот (Binance / Bybit / KuCoin / OKX)

Сканер ищет направленный спред по одному символу между площадками: купить по ask на одной бирже, продать по bid на другой. Веб-UI (`spread-ui`) показывает таблицу, время в «коридоре» и график исторических **close** по двум биржам.

## Сборка и запуск

```bash
go build -o bin/spread-scanner ./cmd/spread-scanner
go build -o bin/spread-ui ./cmd/spread-ui
go build -o bin/tg-bot ./cmd/tg-bot
go build -o bin/fcarry-trader ./cmd/fcarry-trader
./bin/spread-scanner -out cross_spread.json
./bin/spread-ui
```

**Telegram-бот** (`tg-bot`): в `.env` задайте `TELEGRAM_BOT_TOKEN`, запустите `./bin/tg-bot`. Команды `/ping`, `/myid` (покажет user id и chat id для `TELEGRAM_CHAT_ID`). Опционально `TELEGRAM_ALLOWED_USER_IDS` — только перечисленные пользователи получают ответы.

**Сигналы в Telegram** (вместе с `spread-ui`): в `.env` укажите `TELEGRAM_BOT_TOKEN`, `TELEGRAM_CHAT_ID`, затем включите каналы `TELEGRAM_SIGNAL_SPOT` и/или `TELEGRAM_SIGNAL_FUTURES` (`1` / `true`). Пороги: `TELEGRAM_SIGNAL_SPOT_MIN_EDGE_PCT`, `TELEGRAM_SIGNAL_FUT_MIN_EDGE_PCT` (или общий `TELEGRAM_SIGNAL_MIN_EDGE_PCT`). Повторное уведомление по той же связке возможно после схлопывания edge ниже `TELEGRAM_SIGNAL_*_EXIT_EDGE_PCT` (по умолчанию exit = enter). Фоновый цикл использует тот же интервал, что и UI (`SCAN_UI_POLL_SEC`); при открытой вкладке биржи опрашиваются и из браузера — допустимая избыточная нагрузка для локального хобби.

- **Спот:** главная страница UI (`/`) — кросс-спред + график close. Опционально пятая площадка **`dex`** (DefiLlama `coingecko:*` цены в USD, синтетический bid/ask для сравнения с CEX; включение `SCAN_DEX_LLAMA=1` в `.env`, см. `.env.example`).
- **USDT-M перпы:** страница **`/futures.html`** — кросс по bid/ask, **funding**, коридор; `GET /api/futures-scan`. График **close перпа** по выбранной строке: `GET /api/futures-klines` (Binance FAPI / Bybit linear / KuCoin futures / OKX SWAP).
- **Funding carry:** страница **`/funding.html`** — пары «лонг перп здесь / шорт перп там» с максимальной разницей ставок funding, базисом по mid и **временем следующего funding по МСК** (из публичных API бирж); `GET /api/funding-carry-scan`. Опционально коридор по `carry_funding_pct` и запись в файл (см. `.env.example`).

Веб-интерфейс: общие **вкладки** (спот / перпы / funding), **тёмная и светлая тема** (кнопка ◐, запоминается в браузере), панель **⚙** — видимость колонок; **фильтры** по символу и min edge/carry; **сортировка** по клику на заголовок столбца; график — **логарифмическая ось Y** (опция), интервал и часть настроек сохраняются в `localStorage`. Параметры URL: `?theme=light`, `?interval=4h`, `?symbol=BTC`, `?minEdge=0.1`, `?minCarry=0.05`, `?log=1`.

Переменные окружения — см. `.env.example` (в т.ч. `BINANCE_FAPI_BASE`, `KUCOIN_FAPI_BASE`, `OKX_API_BASE`, `SCAN_FUT_SKIP_KUCOIN`, `SCAN_FUT_SKIP_OKX`, блок funding carry).

## Коридор по edge (реализовано)

Время «в коридоре» считается не просто по факту строки в выдаче, а пока **edge по связке** удовлетворяет порогам:

- `SCAN_CORRIDOR_MIN_EDGE_PCT` — **вход** в коридор: при первом тике с `best_edge_pct >=` этого значения начинается отсчёт.
- `SCAN_CORRIDOR_EXIT_EDGE_PCT` — **выход** (опционально): коридор сбрасывается, когда `best_edge_pct` стал **ниже** этого значения; пока edge ≥ exit, отсчёт продолжается (гистерезис относительно входа). Если переменная не задана, выход совпадает с входом (без гистерезиса).

Если `SCAN_CORRIDOR_MIN_EDGE_PCT` **не задан**, используется `-∞` (по сути старое поведение: достаточно попадания связки в список результатов сканера).

Отдельно от этого можно позже добавить учёт **смены лучшего маршрута** (`best_direction`) между тиками — в текущей версии не считается.

## Идеи для анализа рынка коридоров (дорожная карта)

1. **Коридор по edge и гистерезис** — см. выше (сделано). Опционально: стабильность `best_direction`.
2. **Ликвидность** — notional по стакану на N уровнях / минимальный объём до «съедания» edge.
3. **Мини-история edge** — последние N тиков по связке в памяти или SQLite, мини-график коридора по edge, не только close-свечи.
4. **Алерты** — webhook/Telegram при edge > X% дольше T минут или при резком схлопывании.
5. **Фильтры качества** — минимальный 24h volume, чёрный список тикеров, метрики задержки ответа API.
6. **Визуализация** — на графике втора ось с edge % или mid/bid-ask вместо одного close.
7. **Экспорт** — CSV/JSONL снимков и истории коридоров для разбора offline.
