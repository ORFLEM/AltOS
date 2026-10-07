# DARKSIDE_RESEARCH_REQUIREMENTS.md
# Вся информация, которую нужно собрать/решить участнику darkside (трек DISTRO)
# Основано на DISTRO.md, AGENTS.md, STRUCTURE.md и PM.md (ветка orflem, коммит 6d9d268 от 2026-10-07)
# Статус: заполняется по мере исследования. Последнее обновление — 2026-10-07.

---

## 0. СТАТУС ИССЛЕДОВАНИЯ

| Раздел | Тема | Статус |
|--------|------|--------|
| §1.1 | NixOS/nix (store, поколения) | ⬜ не начато |
| §1.2 | NixOS/nixpkgs (модульная система) | ⬜ не начато |
| §1.3 | dnf5 / libdnf5 | ✅ структура каталогов + ⚠ поведение целевых модулей задокументировано без кода (§1.3) |
| §1.4 | libsolv + rpm | ✅ структура каталогов + ⚠ поведение fsm/cpio/psm/rpmscript задокументировано без кода (§1.4) |
| §1.5 | ALT: mkimage, gear, hasher, mkimage-profiles | ✅ базово собрано (GitHub-мирообразы) |
| §1.5 | Sisyphus: формат репо, repodata | ✅ проверено на живых зеркалах |
| §1.5 | Ximper (Etersoft) | ✅ собрано: сборка = apt+mkimage, рантайм = eepm; **перехода на dnf5 НЕТ** |
| §1.5 | alterator | ⚠ частично: инсталлятор Ximper построен на alterator (без чтения самого alterator, Anubis) |
| §1.6 | Ответы на чек-лист + сверка имён пакетов `configuration.alt` | ⚠ частично (2 из 4; п.2 — eepm+генератор RPM-MD; пакеты сверены с p11/Sisyphus 2026-10-07) |

**Блокеры доступа:**
- `git.altlinux.org` / `en.altlinux.org` — бот-защита Anubis (PoW). Используем GitHub-мирообразы `altlinux/*`.
- `libdnf5/solver` — не существует как каталог: солвер лежит в `libdnf5/solv/solver.cpp`.
- GitHub-мирообраз `altlinux/mkimage` не обновлялся с 2021 г. — актуальный исходник только на git.altlinux.org.
- **Расхождение документов (новое, 2026-10-07):** `AGENTS.md` (ветка darkside) всё ещё описывает libdnf5 как используемую
  библиотеку и hash как `sha256(rpm)`, а `PM.md` (ветка orflem, 6d9d268) — Go-стек, dnf5 как референс,
  hash = H(всех входов). См. §2.4; нужна синхронизация у владельца.
- **Расхождение №2 (2026-10-07):** AGENTS.md/STRUCTURE.md утверждают «переход ALT-дистрибутивов на DNF5
  по примеру Ximper Linux» — **не подтверждается** (§1.5): Ximper остался на apt-rpm в сборке,
  пакетные операции — через eepm (dnf5 лишь backend epm). Поднять у владельца.
- **Nix-прототип недоступен:** в этом репозитории нет `lib/lang/` и `tests/` (см. `git ls-files`);
  путь `~/altnix` из AGENTS.md §9 **больше не существует** (уточнено владельцем 2026-10-07) —
  команда проверки прототипа невалидна. Прототип живёт у orflem: запросить копию/ссылку либо
  воспроизводить поведение по описаниям PM.md/AGENTS.md.

---

## 1. ИССЛЕДОВАТЕЛЬСКИЙ ТРЕК (приоритет №1)

### Цель
По каждому репозитории/теме ответить на три вопросы:
- **Что переиспользуем как есть**
- **Что оборачиваем/адаптируем**
- **Что пишем с нуля**

Результат — отчёт, который кормит этапы C (alt-pm) и D (сборка дистрибутива).

### Порядок изучения: публичный API (заголовки) → реализация

---

### 1.1 NixOS/nix — https://github.com/NixOS/nix
**Референс «логики nix»: store, поколения, hash**

| Каталог | Что изучать | Вопросы к darkside |
|---------|-------------|-------------------|
| `src/libstore` | пути store, валидация hash, GC, построение closure — образец для `/alt/store` | Как строится путь в store? Формат БД установленных путей? Алгоритм GC? |
| `src/libexpr` | лексер/парсер языка (bison/flex) — референс для своего парсера `.alt` | (ориентировочно — основной парсер делает orflem) |
| `src/libfetchers` | входы/каналы — референс для `flake.alt` inputs | Как работают fetcher'ы? |
| `src/nix` | CLI: `profile`, `build`, generations | Как устроены generations и переключение профилей? |
| `doc/manual` | как описана семантика — образец для своей документации | Структура документации |

> ⬜ Статус: не начато. Пока приоритет — ALT-сторона (§1.3–1.5).

---

### 1.2 NixOS/nixpkgs — https://github.com/NixOS/nixpkgs
**Модульная система NixOS**

| Каталог | Что изучать | Вопросы к darkside |
|---------|-------------|-------------------|
| `lib/modules.nix`, `lib/types.nix`, `lib/options.nix` | модульная система: слияние опций, типы, умолчания — образец для `lib/options/` (этап B, трек PM) | Как работает слияние опций? Система типов? |
| `nixos/modules` | раскладка системной конфигурации на модули | Как организованы модули? |
| `nixos/lib` | `eval-config.nix` — входная точка вычисления системы | Как происходит eval всей системы? |

> ⬜ Статус: не начато (частично зона orflem — этап B).

---

### 1.3 rpm-software-management/dnf5 — https://github.com/rpm-software-management/dnf5
**Основной источник механики alt-pm. Начинать с `include/libdnf5` (публичное API)**

#### ФАКТЫ (структура собрана через GitHub API, 2026-10-06)

**Публичное API `include/libdnf5/`:**
`advisory, base, common, comps, conf, logger, module, plugin, repo, rpm, transaction, utils` + `defs.h`, `version.hpp`, `sdbus_compat.hpp`.

**Реализация `libdnf5/`:**
`advisory, base, common, comps, conf, logger, module, plugin, repo, **solv**, rpm, system, transaction, utils`.

> ⚠ Вместо ожидаемого `solver/` — каталог **`solv/`**, внутри:
> `pool.cpp/hpp` (пул пакетов), `solver.cpp/hpp` (постановка задачи libsolv),
> `reldep_parser.cpp` (парсинг Requires/Provides), `id_queue.hpp`,
> `solv_map.hpp`, `vendor_change_manager.cpp`.

**`libdnf5/repo/` (работа с репозиториями):**
`librepo.cpp` (обёртка над librepo — скачивание метаданных), `repo.cpp`, `repo_sack.cpp` (набор репо),
`solv_repo.cpp` (загрузка repodata в пул libsolv), `repo_downloader.cpp`, `package_downloader.cpp`,
`repo_cache.cpp`, `repo_pgp.cpp` (проверка подписи repomd), `repo_query.cpp`, `repo_config_override.cpp`.

**`libdnf5/rpm/` (работа с RPM):**
`package.cpp` / `package_query.cpp` / `package_sack.cpp` (NEVRA-модель, запросы),
`rpm_signature.cpp` (проверка подписей), `checksum.cpp`, `nevra.cpp`, `reldep.cpp`,
`transaction.cpp` (выполнение транзакции через librpm), `solv/` (маппинг RPM→solv),
`versionlock_config.cpp`.

**`include/libdnf5/rpm/` (публичное, есть не всё):**
`arch, checksum, nevra, package, package_query, package_sack, package_set, reldep, rpm_signature,
transaction_callbacks, versionlock_config`.
> ⚠ `transaction.hpp` в `rpm/` НЕТ — транзакции вынесены в `include/libdnf5/transaction/`.

**`libdnf5/transaction/` (история/откаты):**
`transaction.cpp`, `transaction_history.cpp` (запрос истории), `transaction_sr.cpp/hpp` (сериализация
состояния — вероятно, JSON — основа для `dnf5 history undo`), `offline.cpp` (offline-транзакции —
кандидат для механики «активации поколения»), `db/` (хранилище истории), `transaction_merge.cpp`.

> ⚠ **Уточнение (PM.md, ветка orflem, 6d9d268, 2026-10-07):** libdnf5 в сборку alt-pm **не входит** — это
> референс, поведение изучаем снаружи; верхний слой (repodata, транзакции, history) пишем сами на Go.
> «Переиспользуем как есть» ниже читать как «изучаем как образец». Через cgo переиспользуются только
> C-библиотеки: librpm, libsolv, libzstd, liblzma.

#### Вывод «переиспользуем / оборачиваем / пишем с нуля»
- **Переиспользуем как есть:** `libdnf5` целиком как библиотека (C++): repo-загрузку, solv-солвер,
  transaction/history, rpm-обёртку. Это готовая механика для alt-pm.
- **Оборачиваем:** `RepoSack` + `TransactionHistory` под свои конфиги каналов (`flake.alt` inputs);
  `offline.cpp`-подход — под активацию поколений; сериализацию `transaction_sr` — под manifest.
- **Пишем с нуля:** слой `/alt/store` (распаковка payload без установки в FHS — см. §1.4),
  симлинки-активация, поколения — в `libdnf5` этого нет (там RPM-семантика установки в систему).

| Вопрос | Ответ |
|--------|-------|
| Какие функции экспортируются? | См. `include/libdnf5/*` выше; C++ API, не C. |
| Форматы primary.xml, filelists.xml? | Стандартный RPM-MD; чтение через `solv_repo.cpp` (конвертация в формат libsolv). |
| Как распаковать RPM в каталог? | **Не через libdnf5** — там установка в систему. Распаковка payload — из rpm (§1.4) или dnf5 `rpm/transaction` c chroot. ⬜ Уточнить. |
| Как работает history? | `transaction_history.cpp` + `db/` + сериализация `transaction_sr`; откат = `transaction_merge` + повтор. |
| Как задать задачу солверу? | `solv/solver.cpp` обёртка: пул из `solv_repo`, goals → `libsolv_solver_solve`. ⬜ Прочитать детально. |

#### Без кода: документация поведения целевых модулей (2026-10-07)
> Документируем **назначение и ожидаемое поведение** по структуре/публичной документации dnf5.
> Детальное чтение кода — ⬜ (в §7 «этап чтения», для отчёта). alt-pm эти модули **не вызывает**
> (референс), поведение переносим на Go.

**`libdnf5/rpm/package.cpp` (+ `rpm_signature.cpp`) — NEVRA-модель и подписи:**
- Одна единица = **RPM-пакет**: name, epoch, version, release, arch (NEVRA) + аджайлы (sticky),
  Provides/Requires/Recommends, файлы, размеры, контрольные суммы, даты, вендор/лицензия.
  → Наша модель пакета для `/alt/store` (`название-версия-иттерация@hash`, §1 архитектуры) —
  NEVRA-часть хранится внутри прозрачной части имени, hash = H(входов).
- **Проверка подписей/digest** (`rpm_signature.cpp`): проверка PGP-подписи и MD5/SHA через librpm.
  → Для alt-pm: проверку подписи RPM делаем через **librpm** (cgo) при заносе в store
  (уже подтверждено PM.md: librpm входить будет).
- Что фиксируем без кода: поле «артифакт» пакета и его подпись — вход для hash store-пути
  и для доверия каналу.

**`libdnf5/transaction/transaction_history.cpp` — история транзакций:**
- Запись транзакции: **тип (install/upgrade/downgrade/erase/distrosync/obsolete)**, набор
  пакетов «было—стало» (самостоятельный список с нейтральными идентификаторами),
  причины (user/dependency/group), время, id из БД SQLite.
- Откат-history (`dnf5 history undo/redo/rollback`) работает **на этой записи**: повтор
  транзакции в обратку/вперёд через `transaction_merge`.
- → Для alt-pm: это образец **manifest поколения** `{ rpm_txn, store_paths, config_hash,
  timestamp }` (AGENTS.md §1.5 / PM.md §2.4 п.8). Разница: у нас откатываются сразу оба слоя
  (RPM+store), а не только rpm.
- Что фиксируем без кода: схему «что мы хотим видеть в history alt-pm» — сравниваем по цели,
  а не по коду.

**`libdnf5/transaction/transaction_sr.cpp` — сериализация состояния (smart reload):**
- Дамп «состояния системы» (какие пакеты/репозитории на момент транзакции) — чтобы после
  offline-перезагрузки восстановить контекст. Для `dnf5 history` это база «состояния».
- → Для alt-pm: аналог **`generation.toml`** — сериализация поколения: конфиг, входы,
  id транзакции rpm, список store-путей. Формат (TOML в вариане PM.md §2.4 п.6) решаем сами.
- Что фиксируем без кода: минимальный набор полей поколения, который гарантирует
  согласованный откат.

**`libdnf5/transaction/offline.cpp` — отложенные (offline) транзакции:**
- Транзакция откладывается и применяется при следующей загрузке (иначе нарушает целостность
  системы при большом обновлении/перезагрузке). Механика: планировщик + применение при старте.
- → Для alt-pm: **механизм активации поколения** (симлинки + скриплеты при загрузке, §1.6 AGENTS.md)
  архитектурно то же самое: запланировать переключение → применить на следующем старте атомарно.
- Что фиксируем без кода: сценарий «сервер обновился, поколение включится при рестарте» —
  совпадает с нашей политикой активации.

**`libdnf5/solv/solver.cpp` — постановка задачи libsolv:**
- Оборачивает libsolv: собирает `pool` из репозиториев, ставит **goals** (install/remove/upgrade/
  best/upgrade...), вызывает `libsolv_solver_solve`, упаковывает результат (транзакция или
  список проблем/конфликтов).
- Плюс dnf5 добавляет абстракции над голым солвером: recomends (слабые зависимости), vendor
  policy, excludes, модули, дистапгрейды — это «политики dnf5», которых в libsolv нет.
- → Для alt-pm: этот слой **пишем сами на Go** поверх libsolv (cgo). Здесь изучаем как образец:
  какие goals и политики нужны AltOS (каналы p11/Sisyphus не смешивать → vendor/policy
  изоляция — обязательная политика).
- Что фиксируем без кода: перечень постановок задачи (install прямо, upgrade системы, откат)
  и требование «ABI канала» как политики солвера (AGENTS.md §0: каналы не смешивать).

**`dnf5/` (CLI) — как API собирается в user-facing поведение:**
- Команды: `install/remove/upgrade/distrosync/autoremove`, `repo*`, `history*`, `search`/`info`,
  `check-update`, `offline*`, `versionlock` и т.п. Каждая — тонкая обёртка над libdnf5 (Base →
  Repo → Solver → Transaction → History).
- Полезно как **готовый список функциональности alt-pm CLI** (что должно быть как минимум):
  императивные команды, история/откат, работа с репо. Devel-уровень: `dnf5` покажет, какие
  шаги минимально связывают API в рабочий поток.
- Что фиксируем без кода: маппинг «команда dnf5 → её аналог в alt-pm» — для спеки CLI (этап C).

---

### 1.4 Соседние репозитории

#### openSUSE/libsolv — https://github.com/openSUSE/libsolv
**ФАКТЫ (структура `src/` собрана):**
ядровые: `pool.c` (пул), `solver.c` (солвер), `solvable.c`, `queue.c` (очередь решений),
`rules.c` + `decision.c` (правила/принятие решений), `transaction.c` (упорядочивание установки),
`evr.c` (сравнение версий), `order.c`, `problems.c`, `policy.c` (политики, vendor channels),
`repodata.c` + `repo.c` + `repo_solv.c` (формат хранения репозиториев, .solv),
`dataiterator.h` (итератор по Provides/Requires/Filelist), `fileprovides.c`, `poolwhatprovides.c`,
`strpool.c` (строчный пул), `knownid.h` (стандартные идентификаторы зависимостей),
плюс `apk.c`, `conda.c`, `cplxdeps.c`, `suse.c` — форматы других экосистем (нет RPM — RPM в `tests/`/отдельно? ⬜).

- **Переиспользуем как есть:** солвер целиком (это и есть libsolv, уже зависимость dnf5).
- **Оборачиваем:** `pool`+`solv_map` из `libdnf5/solv` — пример, как над ним строиться.
- **Пишем с нуля:** ничего (не дублируем closure'ами — по архитектуре решает dnf5/libsolv).
> Подтверждено PM.md (2026-10-07): libsolv используется через cgo — без изменений.

#### rpm-software-management/rpm — https://github.com/rpm-software-management/rpm
**ФАКТЫ (структура собрана):**

`lib/` — ключевые файлы:
- `fsm.cc` + `fsm.hh` — **file state machine: распаковка payload в файловую систему** (главное для извлечения в `/alt/store`);
- `psm.cc` — package state machine: **выполнение скриплетов** (%pre/%post и т.д.);
- `rpmscript.cc/hh` — интерпретация самих скриплетов;
- `header.cc`, `rpmlead.cc`, `signature.cc`, `rpmvs.cc` + `rpmchecksig.cc` — чтение заголовка, лид, проверка подписей/digest;
- `cpio.cc` — payload-формат (cpio);
- `rpmdb.cc`, `rpmts.cc`, `rpmte.cc` — БД, транзакция, элемент транзакции;
- `manifest.cc` — манифесты списков пакетов (похоже на наше понятие manifest поколения);
- `order.cc` — порядок установки.

`rpmio/` — низкоуровневое I/O: `rpmio.cc` (потоки), `digest.cc` + `digest_openssl/libgcrypt`,
`rpmpgp.cc` + **`rpmpgp_sequoia.cc`** (современный бэкенд проверки PGP), `macro.cc` (RPM-макросы),
`rpmvercmp.cc` (сравнение версий), `expression.cc` (выражения в %if).

- **Переиспользуем как есть:** `librpm` как библиотеку (чтение header, проверка подписей через
  `rpmvs`/`rpmpgp_sequoia`, версии через `rpmvercmp`), формат cpio payload.
- **Оборачиваем:** `fsm`-логику — под распаковку в `/alt/store` (без rpmdb, без скриплетов);
  `rpmscript` — под политику выполнения скриплетов при активации поколения (§1 архитектуры).
- **Пишем с нуля:** свой manifest поколения, свои скриплеты-хуки активации (RPM-совместимые,
  но привязанные к FHS-симлинкам), игнор rpmdb как источника истины.
> Подтверждено PM.md (2026-10-07): `librpm`, `libzstd`, `liblzma` — через cgo; прототип распаковки (§7) — на Go.

| Вопрос | Ответ |
|--------|-------|
| Как извлечь payload без установки? | `rpm2cpio`-путь: lead + header + cpio-payload (`lib/cpio.cc`); или `fsm` в chroot. ⬜ Написать прототип распаковки в `/alt/store`. |
| Где выполняются %post/%pre? | `psm.cc` (пакетная машина состояний) → `rpmscript.cc`. В alt-pm переносим на этап **активации поколения** (политика §1.6 AGENTS.md). |
| Какие гарантии даёт rpm? | Проверка digest/подписи (`rpmvs`), порядок (`order.cc`), транзакционность rpmdb — **не нужны** (наш store атомарен поколениями). |

#### Без кода: документация поведения целевых модулей (2026-10-07)
> Документируем **назначение и ожидаемое поведение** по структуре/документации librpm.
> Детальное чтение кода — ⬜ (этап чтения в §7, для отчёта и прототипа на Go).

**`lib/fsm.cc` + `fsm.hh` — file state machine (распаковка payload в ФС):**
- Побуждает/обходит **каждый файл пакета**: распаковка (cpio), установка атрибутов
  (perms/owner), обработка `%config`/`%lang`/`%ghost`/`%doc`, хардлинки/симлинки,
  digest-проверка после записи, обновление уже существующих файлов (triggers, backup).
- Работает **уже на** экстракте из header+payload; сама не исполняет скриплеты
  (это `psm`/`rpmscript`).
- → Для alt-pm: нужна **урезанная «fsm»** — только распаковка cpio-файлов в каталог
  `/alt/store` (без rpmdb, без скриплетов, без обновления существующих ФС). Симлинки и
  скриплеты — на этап **активации поколения**. Что фиксируем без кода:
  необходимые свойства файлов (путь, mode, owner, symlink target) — их хранит
  **cpio-заголовок + header RPM**.

**`lib/cpio.cc` — payload-формат:**
- Payload RPM = **cpio-архив** (формат `newc`), идущий после lead+header. Каждая запись —
  путь, режим, uid/gid, размер, время; имена реального пути объединены с сериализованными
  атрибутами в `RPMTAG_*`-таблице (пути с префиксами вроде `./usr/...`).
- `rpm2cpio`-подход: читать lead → header → cpio-поток без записи в rpmdb.
- → Для alt-pm: **это и есть формат распаковки в store**. Прототип этапа C = свой cpio-
  ридер (header parsing + newc) на Go либо использование librpm `rpmReadPackageFile` +
  сквозной cpio. Что фиксируем без кода: минимальный ридер = lead(96 байт) + header
  (магию, определения, индексы) + cpio newc.

**`lib/psm.cc` — package state machine (жизненный цикл установки):**
- Оркестрирует **фазы транзакции**: `notinstalled → pre → unpack → post → notinstalled`
  и т.п. Состояния: до/после `%pre`, до/после `%post`, `%preun`/`%postun`/`%trigger*`/`%pretrans`/
  `%posttrans`. Держит «текущий файл», вызывает `fsm` и `rpmscript` в правильном порядке.
- Скриплеты исполняются **здесь** (через `rpmscript`), а не во время распаковки.
- → Для alt-pm: **политика скриплетов при активации поколения** (AGENTS.md §1.6: системный
  базовый слой — выполняем, userland — игнорируем/sandbox). Что фиксируем без кода:
  порядок фаз установки ALT-пакетов и где именно исполнять `%post` — при материализации
  симлинков, после того как FHS доступен.

**`lib/rpmscript.cc/hh` — интерпретация скриплетов:**
- Собственно запуск `%pre/%post/%preun/%postun/%trigger`-команд: шелл (`/bin/sh`), передача
  аргументов (например, число пакетов после установки для `%post`), подстановка
  `RPM_*`/макросов (`%{...}`), вывод в лог/поля в rpmdb.
- Через `rpmfc`/`macro` расширяет макросы (`%{_bindir}` и т.п.) для корректного пути.
- → Для alt-pm: реализация «хуков активации поколения» скриплетов **своя** (см. §1.4,
  «пишем с нуля»), но семантика (когда вызывается, что получает скриплет) — из `rpmscript`.
  Что фиксируем без кода: точки вызова скриплетов и передаваемые аргументы.

> **Что это значит для этапа C (прототип на Go):** распаковка = lead+header+cpio `newc` → store
> (нужен свой ридер или librpm); скриплеты и симлинки — **не** часть распаковки, а фаза
> активации поколения (порядок фаз из `psm`, исполнение — аналог `rpmscript`).

---

### 1.5 Источники и инфраструктура ALT (ОСНОВНОЙ ФОКУС)

#### git.altlinux.org / GitHub-мирообразы `altlinux/*`
> ⚠ Живой git.altlinux.org закрыт Anubis. Данные — с GitHub (может отставать).

**`altlinux/mkimage`** — "The tool for building images from RPM packages and image profile directory"
(master, последнее обновление GitHub-миро ~2021 — ⬜ сверить с git.altlinux.org позже):
структура: `bin/`, `tools/`, `doc/`, `examples/`, `.gear/`, Makefile + `.mk.in`-шаблоны
(`actions.mk.in`, `config-hasher.mk.in`, `config-squash.mk.in`, `targets.mk.in`, `rules.mk.in`).
- Сборка образов идёт **из RPM** через профили; hasher подключается конфигом `config-hasher.mk.in`.

**`altlinux/gear`** — "Get Every Archive from git package Repository" (master, 2024-05):
набор shell-скриптов `gear`, `gear-hsh`, `gear-hsh-build`, `gear-rpm`, `gear-update-*` (tar/cpio/zip/gem/dir),
`gear-commit`, `gear-merge`, `gear-import`, `.gear-rules`. Это **сборка пакетов из git** (gears —
каталоги исходников с правилами), обёртка над hasher/rpmbuild/mock.
- **Вывод:** gear — про пакеты (этап генерации RPM), не про образы. Для этапа D нужен скорее mkimage.

**`altlinux/hasher`** — "Safe package building technology" (master, 2025-04):
каталог `hasher/`: `hsh` (главная команда), `hsh-initroot` (создание chroot из RPM),
`hsh-mkchroot`, `hsh-install`, `hsh-run`, `hsh-rebuild`, `hsh-copy`, `hsh-rmchroot`,
`mkaptbox` (**коробка для APT внутри chroot**), `apt.conf`.
- **Ключевой факт: hasher по умолчанию работает через APT** (mkaptbox/apt.conf) — ставит RPM в chroot для сборки.
- **Вывод:** hasher — изоляция сборки в chroot. Для alt-pm оборачиваем идею chroot-изоляции,
  но наполнение делаем из `/alt/store`, а не apt. `hsh-initroot` (сборка корневой ФС из RPM) — прямой
  кандидат в методу построения базового слоя образа.

**`altlinux/mkimage-profiles`** (структура есть и в `altlinux/`, и у Ximper):
`conf.d/` (дистрибутивы), `sub.in/` (субпрофили), `features.in/` (фичи), `pkg.in/`,
`image.in/`, `lib/`, `bin/`, Makefile + `main.mk`.
QUICKSTART (перевод): нужен ALT 10.0+, mkimage, hasher; root делает `apt-get install mkimage mkimage-preinstall hasher`;
юзер — `hasher-useradd USER`; сборка: `make grub.iso`; переменные `ARCH`, `APTCONF`, `REPORT`.
README: «конфигурация, как и образ — объект постадийной сборки»; метапрофиль → индивидуальный профиль →
образ; стадии: инициализация профиля, сборка конфигурации, наполнение, сборка образа; фичи vs списки
пакетов (`*_LISTS`), `*_PACKAGES`.
`conf.d/README` (переменные пакетов, прочитан 2026-10-07): `THE_PACKAGES`/`THE_LISTS`/`THE_GROUPS`/
`THE_PACKAGES_REGEXP` (live/main), `COMMON_*` (в т.ч. в install2), `SYSTEM_PACKAGES`
(⚠ попадает в install2 — осторожно), `STAGE1`/`STAGE2`/`INSTALL2`/`BASE`/`MAIN`/`LIVE_*`,
`*_KMODULES`; подстановки `$(VAR)` (make) vs `$$(VAR)` (отложенные); цели — mixin'ы.
- **Вывод:** вся цепочка mkimage-profiles заточена под **APTCONF** (apt-rpm). Это подтверждает:
  свой RPM-MD индекс (§1.6 п.2) — не роскошь, а необходимость для dnf5-пути.

#### Устройство Sisyphus (проверено на живых зеркалах, 2026-10-06)
- **Официальное зеркало** `http://ftp.altlinux.org/pub/distributions/ALTLinux/Sisyphus/x86_64/base/`:
  `pkglist.classic.xz`, `pkglist.checkinstall.xz`, `pkglist.debuginfo.xz`, `pkglist.gostcrypto.xz`,
  `srplist.classic.xz`, `release*`, `contents_index`.
  - **`pkglist.classic.xz` — бинарный формат APT** (сериализованные RPM-заголовки, НЕ XML):
    ~550 тыс. строк при распаковке, содержит NEVRA, описания, чейнджлоги, Requires/Provides, файлы.
    Проверено распаковкой: первый пакет `0ad-0.28.0-alt3.src.rpm` c полным metadata.
- **RPM-MD repodata УЖЕ есть** на зеркале Etersoft:
  `https://updates.etersoft.ru/pub/ALTLinux/Sisyphus/x86_64/repodata/` —
  `repomd.xml` (+ `.asc` — подписан!), `primary.xml.zst`, `filelists.xml.zst`, `other.xml.zst`.
  - **Формат проверен (2026-10-07):** в repomd.xml на каждую запись — `checksum type="sha256"`
    **и** `open-checksum`+`open-size` (признак современного createrepo_c / dnf5-совместимого
    генератора), файлы `*-{primary,filelists,other}.xml.zst` с sha256-именами.
  - **Генератор НАЙДЕН (2026-10-07) — `etersoft-admin-essentials`/`etersoft-cron/`:**
    - `dnf-metadata-functions.sh` — функции `generate_dnf_metadata`, `sign_dnf_metadata`,
      `publish_dnf_metadata`, `make_dnf_primary_files`, `generate_snapshot_dnf_metadata`;
    - **инструмент: `createrepo_c`** (ALT-сборка с флагом **`--primary-files`**) с опциями
      `--update --checksum sha256 --pkglist <list> --outputdir <tmp> <repo_root>`;
      `createrepo_c --help | grep -- --primary-files` — выбор версии,
      `create_repo_from_list.sh`/korinf для APT используют `genbasedir` (см. ниже);
    - **`--primary-files`** — фича Etersoft-пути: список файловых зависимостей берётся из
      **APT-pkglist** (не из проверки всех RPM): `xz -dc pkglist.classic.xz | pkglist-query
      '[%{REQUIRENAME}\n]...'`, фильтр `^/`, sort -u → dnf резвит файловые зависимости
      БЕЗ скачивания filelists.xml;
    - **подпись repomd.xml**: detached `.asc` ключом `mirror-metadata@etersoft.ru`
      (для `repo_gpgcheck=1`); публикация атомарная (два rename: repodata→old,
      tmp→repodata);
    - покрытие: `ALTLinux/*` + `Etersoft/Sisyphus/Deferred{,BETA,DEVEL}`
      (`regenerate-deferred-dnf-metadata.sh`), миграция layout — `migrate-dnf-metadata-layout.sh`;
    - ⚠ **проверено на зеркале:** repodata есть только у **Sisyphus** и его под-бренчей;
      p10/p11/c9f2 — только pkglist (RPM-MD для них не генерится).
  - **Вывод:** наш индекс (§6 п.3) = **форк этой цепочки на Go** (createrepo_c-совместимый
    выход) либо прямой вызов `createrepo_c` (+ `apt-repo-tools` `pkglist-query`). APT-pkglist
    остаётся источником истины прямо как у Etersoft: оба мира (APT и dnf5) покрыты одним
    источником.

#### Ximper Linux (Etersoft) — «переход на dnf5» НЕ подтверждён
**ФАКТЫ (gitlab.eterfund.ru API + GitHub, 2026-10-07):**
- `ximperlinux/ximper-builder` (ветка `main`): `bin/build-distro`, `bin/deploy`, `bin/cleartmp`,
  `bin/gen-apt-conf`, `bin/gen_md5`, `bin/mki-prepare-workdir`, `bin/torrents_*`, `bin/common`.
  README: сборка образов Ximper с DE (gnome, kde, hyprland), опции `--de`, `--nvidia`, `--repos`,
  `--network`; клонирует рядом `mkimage-profiles`; запуск `./bin/build-distro [версия]`.
- **`bin/gen-apt-conf` — генерирует `apt.conf` + `sources.list`**, карта репозиториев
  (`REPO_DEFS`: deferred → `classic|Etersoft Sisyphus/Deferred` и т.д.), базы
  `NET_BASE=https://download.etersoft.ru/pub`, `LOCAL_BASE=file:/var/ftp/pub`.
- `ximperlinux/mkimage-profiles` (ветка `next`) — та же структура, что у altlinux.
- GitHub `Etersoft/XimperLinux` (main, 2024-10) — **пустой** (только `.github/`), живой код в gitlab.eterfund.ru.

**Ключевой вывод (2026-10-07): Ximper = apt-rpm (сборка) + eepm (пакетные операции), а НЕ dnf5.**

- **Сборочный конвейер — apt-овый:** `ximper-builder` генерит `apt.conf`/`sources.list`,
  работает с `mkimage-profiles` (APTCONF-привязка, §1.5 mkimage-profiles).
- **Пакетные операции в рантайме — через EPM (Etersoft EPM):** метапакет Ximper
  (`ximperlinux/ximper-metapackage`, `.gear/ximper-metapackage.spec`) требует
  `eepm eepm-repack erc eget epmgpi` — то есть штатный PM дистрибутива = **epm/eepm**,
  а не dnf5 напрямую.
- **`Etersoft/eepm`** (github.com/Etersoft/eepm, AGPL-3.0, bash, версия 3.64.x, активный):
  - фасад (обёртка) над системным PM: `distr_info` детектит дистро, `set_pm_type` выбирает
    PM; поддерживаемые бэкенды: `apt-rpm`, `yum-rpm`, `dnf-rpm`/`dnf5-rpm`, `urpm-rpm`,
    `pacman`, `zypper` и др. (список в `etc/eepm.conf` → `EPM_BACKEND`);
  - **dnf5 поддерживается как один из бэкендов:** `epm-install` при `dnf-rpm`-бэкенде
    проверяет `dnf --version | grep -qi dnf5` и переключается на `dnf5-rpm`
    (также `improve backends list, fix dnf5 support` в changelog) — т.е. их вклад в dnf5:
    **dnf5 как backend внутри epm**, а не замена apt в сборке;
  - при `%_vendor == "alt"` spec требует `apt rpm` (`Requires: apt rpm`);
  - команда `epm play` — установка пакетов с вендор-сайтов (repack deb/appimage/.run → RPM,
    см. wiki.ximperlinux.ru/ru/eepm/repack); подпакеты `eepm-repack`, `eepm-play`, `eepm-full`.
- **`ximperlinux/ximper-system-updater`** (GTK4/libadwaita, Go + gotk4, meson, `.gear/`, vendor):
  - GUI обновлений (система/ядро/Play-приложения); **клиент D-Bus-сервиса `ru.etersoft.EPM`**
    (system bus; объект `/ru/etersoft/EPM`; интерфейсы `ru.etersoft.EPM.Query`,
    `ru.etersoft.EPM.Manage`; сигналы на базовом интерфейсе);
  - структура: `backend/{dbus,eepm,ui,model,pkg,service}`,
    `service/{update,history,notification,scheduler}_service.go`,
    `store/` (Redux-подобный UI-state, НЕ пакетный store);
  - спека `.gear/ximper-system-updater.spec`: `Requires: eepm-dbus`, systemd user unit,
    автор Roman Alifanov <ximper@altlinux.org>, 0.1.0-alt1 (2026-04-10).
- **Пакет `eepm-dbus`** — D-Bus system-сервис `ru.etersoft.EPM` (обёртка epm для GUI):
  исходников **нет** ни в `Etersoft/eepm` (весь tree, grep dbus/daemon/polkit — пусто),
  ни в открытых проектах gitlab.eterfund (поиск `eepm-dbus` → пусто), ни в packages.altlinux.org
  (404 на srpm). Вероятно, живёт на git.altlinux.org (Anubis) либо в закрытом репо.
  ⬜ Запросить у orflem/владельца доступ к исходникам eepm-dbus.
- **Другие релевантные репо Ximper** (gitlab.eterfund.ru, группа `ximperlinux`, 30 проектов):
  - `installer-distro-ximper` (ветка **`sisyphus`**): `.gear/`, спека, и
    `installer-distro-ximper/{alterator-menu/, preinstall.d/, postinstall.d/, installer-steps}` —
    **инсталлятор Ximper построен на alterator** (alterator-menu + pre/postinstall-скрипты);
  - `epmgpi` (project id 756) — GTK4/Vala установщик `.rpm`-файлов
    (страницы: start/review/installing/result/unsupported);
  - `eepm-play-gui` (форки: ximperlinux, fiersik, Rirusha) — GUI над `epm play`;
  - `ximper-tools`, `ximperconf` (CLI + D-Bus, vendor godbus/dbus),
    `tuneit`, `ContenT` (DSL → Bash), `ximper-shell-{panel,dock,osd,notification-center}`,
    `ready-set-{plugins,service}`, `systemd-presets-ximper`, `installer-feature-nvidia`.
- DistroWatch (2026-03): Ximper — rolling на базе Sisyphus, «develops a custom package manager
  called EPM».

> ⚠ **Утверждение AGENTS.md/STRUCTURE.md («переход ALT-дистрибутивов на DNF5 по примеру Ximper»)
> не подтверждается:** Ximper остался на apt-rpm в сборке, в рантайме использует eepm
> (dnf5 — лишь опциональный backend epm). Поднять у владельца: либо пересмотреть формулировку,
> либо уточнить, что именно имелось в виду (может, рантайм-пакеты ставятся через epm+dnf5 на
> некоторых конфигурациях?).

#### alterator / инсталлятор ALT (по примеру Ximper)
- Сам alterator не читан: `github.com/altlinux/alterator` и `installer` — 404; живой источник
  на git.altlinux.org (Anubis).
- **Прочитан `ximperlinux/installer-distro-ximper` (ветка `sisyphus`, 2026-10-07) — полная
  картина штатной установки ALT/Ximper:**
  - спека `installer-distro-ximper.spec` (0.10-alt1, **форк `installer-distro-alt-workstation`**,
    автор Roman Alifanov): пакеты `stage2` (в live-системе) и `stage3` (в новой системе);
    ставит в `%_datadir/install2`, `Requires: installer-common-stage2`, `alterator-sysconfig`,
    `alterator-datetime`, `installer-alterator-pkg`, `alterator-vm`, `alterator-notes` (stage2);
    `alterator-grub`, `alterator-users`, `alterator-root`, `alterator-luks`,
    `alterator-net-eth` (stage3);
  - **`installer-steps` — последовательность шагов установки:** `license`, `datetime`,
    `pkg-groups`, `vm-ortodox`, `pkg-install`, `installer-preinstall`, `grub`,
    `installer-network`, `luks`, `release-notes`;
    (в 0.10 «user creation has been removed from the installation steps» — шаг юзера убран,
    видимо, после установки);
  - `alterator-menu/{section,module-order,module-expert}-list` — порядок/экспертность модулей
    GUI (system, pkg, servers, users, network);
  - `preinstall.d/80-setup-user-groups` — `roleadd users vmusers` в chroot новой системы;
  - `postinstall.d/01-remove-installer-desktop-pkgs.sh` — сносит `alterator-luks` из установленной
    системы (`rpmquery -a` → `rpmi -e`);
  - `/etc/alterator/pkg-groups.conf`: `expand-description=no` (группы пакетов без описаний).
- **Вывод:** штатная установка ALT/Ximper = **stage2 (live) → stage3 (в корне новой системы),
  все модули — alterator**, скрипты хука — `preinstall.d`/`postinstall.d`. Для AltOS это:
  либо переиспользовать эту среду (поменяв шаги на alt-pm), либо свой QML-инсталлятор
  (решение владельца §2.4 п.7), но структура шагов (`installer-steps`) — готовый шаблон
  сценария установки.

---

### 1.6 Чек-лист вопросов (обязательно покрыть в отчёте)

| № | Вопрос | Источник | Статус |
|---|--------|----------|--------|
| 1 | Как устроены `mkimage`-профили? Можно ли собрать минимальную систему без apt-rpm (чистый chroot из RPM)? | DISTRO.md §2.5 | ⚠ Частично: см. §1.5. Профили = conf.d/sub.in/features.in + `APTCONF`. **Без apt-rpm — вопрос открыт:** hasher умеет `hsh-initroot` из RPM, но наполнение профиля настроено под apt. ⬜ Прочитать `mkimage` `config-hasher.mk.in` + `bin/`. |
| 2 | Формат Sisyphus-репозитория? Генерация repodata? Что сделал Ximper для dnf5? | DISTRO.md §2.5 | ✅/⚠ Формат = бинарный APT-pkglist (§1.5); RPM-MD уже есть у Etersoft (`updates.etersoft.ru/.../repodata/`, подписан). **Ximper для dnf5: ничего принципиального — сборка осталась apt-овой, dnf5 есть лишь как backend внутри epm (`EPM_BACKEND=dnf5`); рантайм-операции — через eepm.** **Генератор RPM-MD найден (2026-10-07):** `createrepo_c` с `--primary-files` + `pkglist-query` (apt-repo-tools), скрипты `etersoft-admin-essentials/etersoft-cron/dnf-metadata-functions.sh` (§1.5). |
| 3 | Как работает `alterator`, от чего зависит? Реалистичен ли свой инсталлятор поверх alt-pm? | DISTRO.md §2.5 | ✅/⚠: сам alterator не читан (Anubis), но **полный сценарий установки Ximper прочитан** (`installer-distro-ximper`, ref=sisyphus): stage2(live)/stage3(новая система), `installer-steps`, alterator-модули, pre/postinstall-хуки (§1.5). Наш путь: либо эта среда поверх alt-pm, либо свой QML-инсталлятор (решение владельца, §2.4 п.7); `installer-steps` — шаблон сценария установки. |
| 4 | Железный слой: ядро, initrd, модули — что берёт ALT и как собирается? | DISTRO.md §2.5 | ⬜ Не начато. |

### Сверка имён пакетов `configuration.alt` с p11 / Sisyphus (2026-10-07)

Источники: p11 — `mirror.yandex.ru/altlinux/p11/branch/x86_64/RPMS.classic/` (листинг, 22627 имён);
Sisyphus — `updates.etersoft.ru/.../x86_64/repodata/` primary.xml (24395 пакетов). Избыточно точных
выводов нет — на уровне имён.

| Имя в черновике | p11 | Sisyphus | Комментарий (реальность ALT) |
|---|---|---|---|
| `base` | — (SRPM `base` = IDS «Base Analysis and Security Engine», бинарников от него в primary p11/SIS нет) | как p11 | **Метапакета «база системы» в ALT нет.** База формируется составом метапрофиля mkimage + пакетами типа `basesystem`/`installer-distro-*-stage3`. ⬜ Определить аналог. |
| `systemd` | ✅ | ✅ | Точное имя совпадает. |
| `grub` | ед. пакета нет; есть `grub-pc`, `grub-efi`, `grub-common`, `grub-common-extra`, `grub-mount`, `grub-customizer` | та же раскладка | в `bootloader.type` писать `grub-pc` (BIOS) / `grub-efi` (UEFI) |
| `pkgs.linux-zen` | ❌ нет (`linux-zen`/`kernel-image-zen`/`std-def`/`un-def` отсутствуют) | ❌ нет | Ядра в ALT **версионные**: `kernel-image-6.12`, `kernel-image-6.18` (обе ветки), Sisyphus дополнительно `kernel-image-7.1`, `-for-vm`, `-rt`, `-talos`, `-magicbook`. Модули — `kernel-modules-*`, ассоциируются суффиксом версии (LiME, drm, amneziawg, …). ⬜ Выбрать ядро (6.18 — актуальная LTS обоих веток). |
| `pkgs.sddm` | ✅ | ✅ | + `sddm-config-editor`, `sddm-kcm` |
| `NetworkManager` | ✅ (заглавная N — в ALT имя с большой) | ✅ | в `network.backend` имя регистрозависимо |
| `mkpipewire` (`pipewire-alsa/pulse/jack`) | `pipewire` ✅, `pipewire-jack` ✅; `pipewire-alsa`/`pipewire-pulse` ❌ (теперь входят в основной `pipewire`) | как p11 | extraModules: только `pipewire-jack` для alt-pm |
| `mesa` | прямого нет; `mesa-dri-drivers`, `mesa-demos`, `mesa-gears`, `mesa-info` | как p11 | драйверы = `mesa-dri-drivers` |
| `bash` | ❌ голого `bash` нет; `bash5` (актуальный), `bash4`, `bash3`, `bash-builtin-lockf`, `bash-devel` | та же | `users.<name>.shell` указывать `bash5` |
| `distrobox` | ❌ | ❌ | в Sisyphus упоминается только в правиле `ananicy` (`/etc/ananicy.d/.../distrobox.rules`), пакета нет. ⬜ Аналог/решение |
| `firefox`, `telegram-desktop`, `helix`, `btop`, `swayfx`, `fastfetch`, `yazi`, `python3`, `sudo`, `qemu`, `libvirt`, `pipewire`, `polkit`, `udev` | все ✅ | все ✅ | — |

Примечания:
- имён `kernel-image-std-def`/`kernel-image-un-def` в актуальных p11/Sisyphus больше нет — ядра переименованы в версионные;
- для индекса (§6 п.3): ключевые зависимости ядра передаются через **`kernel-modules-<версия>`** и опции модулей, а не через метапакет `linux-zen`; это упрощает dnf5-резолв (обычные RPM Requires/Provides);
- ALT-файловая разметка загрузчика (grub-pc/grub-efi) согласуется с `boot.loader` в `configuration.alt`.

---

## 2. ОТКРЫТЫЕ ВОПРОСЫ ТРЕКА DISTRO (нужны решения darkside)

### 2.1 Загрузчик и разметка (DISTRO.md §4 / AGENTS.md §7.3)

| Вопрос | Варианты | Решение darkside |
|--------|----------|------------------|
| **Загрузчик** | GRUB (ALT-штатный) ИЛИ `systemd-boot` | ⬜ Нужно выбрать |
| **Разметка диска** | GPT + отдельный ESP, **btrfs с subvolumes** ИЛИ **LVM** | ⬜ Нужно выбрать |
| **UUID разделов** | Генератор при установке ИЛИ руками в `hardware-conf.alt` | ⬜ Нужно выбрать |
| **BIOS/UEFI** | Способ установки не определён в `hardware-conf.alt` | ⬜ Нужно определить |
| **Инструмент btrfs-снапшотов** | snapper / снимки самого alt-pm / cron-скрипт — в `configuration.alt` заявлены `snapshots { frequency = 'daily'; keep = 7; }` без инструмента | ⬜ Нужно выбрать и связать с manifest/generation.toml (§2.4 п.8) |

> **Примечание:** В `hardware-conf.alt` сейчас заглушки: `device = '/dev/disk/by-uuid/'` — пустые UUID.

---

### 2.2 Известные проблемы в черновиках, касающиеся DISTRO (AGENTS.md §5)

| Проблема | Описание | Действие darkside |
|----------|----------|-------------------|
| `fileSystems` дублирование | Задаётся и в `hardware-conf.alt`, и в `configuration.alt` | Развести: факт (устройства, UUID, fsType) → `hardware-conf.alt`, политика (mountOptions, snapshots) → `configuration.alt` |
| UUID разделов | Не определены в `hardware-conf.alt` | Определить схему (см. 2.1) |
| Способ установки | BIOS/UEFI, GRUB/системный загрузчик не заданы | Определить (см. 2.1) |
| Имена пакетов в `configuration.alt` | `system.packages = [ base, systemd, grub ]`, `kernel = pkgs.linux-zen`, `bootloader.type = pkgs.grub`, `displayManager.type = pkgs.sddm` — таких пакетов нет (AGENTS.md §5) | Ҷастично сверено (**2026-10-07**, по p11 `pkglist.classic` + Sisyphus `primary.xml`, полный список в §1.6): `linux-zen` в ALT нет вообще → ядра **версионные**: `kernel-image-6.12`/`6.18` (обе ветки), Sisyphus ещё `7.1`; `grub` → `grub-pc`/`grub-efi`/`grub-common` (обе ветки); `sddm` ✅ (обе); `systemd` ✅ (обе); `base` — **метапакета в ALT нет** (в Sisyphus это IDS Base Analysis and Security Engine) → нужен пакет-аналог: список из `basesystem`/метапрофиля mkimage |
| Разнобой `;` после блоков | Есть блоки и с `;`, и без: без — `filesystem`, `displayManager`, `sudo`, `custom`, `cpu`, `gpu`; с — `bootloader`, `desktop` и др. | Сверить с грамматикой (вопрос PM); до этого черновики могут не проходить полный прогон |


### 2.3 Позиции владельца, зафиксированные в обсуждении (2026-10-06)

| № | Позиция | Следствие для исследования |
|---|---------|---------------------------|
| 1 | **Ansible и SaltStack отвергнуты** — не дают атомарности и иммутабельности («натягивание совы на глобус») | Не исследуем их как основу; декларативность — из логики Nix, работа с пакетами — из dnf5 |
| 2 | **`mkimage-profiles` перспективен для адаптации под фулл-декларативный AltOS**, а не только для сборки ISO | Разобрать структуру детально (`conf.d/`, `features.in/`, `sub.in/`) в рамках §1.5, оценить точки врезки |
| 3 | **`alterator` — только инсталлятор; как конфигуратор не подошёл** | В §1.6 п.3 делать упор: свой инсталлятор поверх alt-pm vs переиспользование alterator только на этапе установки |

---

### 2.4 Новые решения трека PM (PM.md, ветка orflem, коммит 6d9d268, 2026-10-07)

> Появились после создания этого документа. Отражены в §1.3, §1.4, §3, §4, §6, §7; здесь — свод.

| № | Решение (утверждено владельцем) | Следствие для darkside / трека DISTRO |
|---|--------------------------------|----------------------------------------|
| 1 | **Язык реализации — Go** (alt-pm, парсер `.alt`, модульная система); C++ в проекте не используется | Прототипы (распаковка RPM и т.п.) — на Go; dnf5/rpm читать как «поведение для воспроизведения», а не как API для вызова |
| 2 | **dnf5/libdnf5 — референс, не библиотека:** верхний слой (repodata, транзакции, history) — своя реализация на Go по образцу libdnf5 | Вывод §1.3 «переиспользуем libdnf5» устарел → «изучаем снаружи»; структурные факты §1.3 остаются картой для проектирования своего слоя. **Расхождение с AGENTS.md — поднять у владельца (§0)** |
| 3 | **cgo → C-библиотеки:** librpm, libsolv, libzstd, liblzma | Подтверждает §1.4: приоритет чтения rpm — `fsm`, `cpio`, подписи, `rpmvercmp` |
| 4 | **Hash = H(всех входов)** (не sha256(rpm)): sha256 → 160 бит → base32 (32 символа, в стиле nix); канонизация TOML; дата/время в путь не входят | Формат store-пути `@sha256(rpm)` из §4 п.2 этого документа устарел (см. §4); при импорте RPM вход — вырожденный случай (файл RPM) |
| 5 | **Substitution-свойство:** путь известен до сборки → **бинарное зеркало AltOS в РФ** (замена недоступного cache.nixos.org) | Пересекается с §6 п.3 (индекс): зеркало хостит готовые store-пути — учитывать при дизайне каталога/repodata |
| 6 | **Три роли — три формата:** `.alt` — человек; TOML — паспорта сборок `alt/builds/<name-ver-iter@hash>.toml` и поколения `alt/generations/<N>/generation.toml`; JSON — lock'и (`alt.lock`, не `flake.lock`) | Образ/инсталлятор/индекс должны читать и генерировать эти пути; `alt.lock` вместо `flake.lock` в проектных репо |
| 7 | **Свой GUI-инсталлятор — QML/Quickshell** (опыт владельца, JES); **bash** — CLI `alt` и скриплеты активаций (личная зона владельца) | §1.6 п.3: alterator больше не главный кандидат; сам инсталлятор — зона владельца, darkside исследует alterator как опцию/среду установки |
| 8 | **Спека этапа C:** поля `build-version.toml`, схема `generation.toml`, правила FHS-симлинков (прежний manifest `{rpm_txn, store_paths, config_hash, timestamp}` сменился) | Обновлено в §3; индекс и образ сверяться с этими схемами |

---

## 3. ЗАВИСИМОСТИ ОТ ТРЕКА PM (orflem)

### То, что darkside должен знать/ждать от orflem

| Этап PM | Что выдаёт | Когда нужно DISTRO |
|---------|------------|-------------------|
| **PM.md (ветка orflem, 6d9d268)** | Актуальные решения: Go-стек, семантика hash (§1.2), три формата (`.alt`/TOML/JSON), инсталлятор QML/Quickshell | **Нужен сразу** — устаревшие данные ещё в AGENTS.md (см. §2.4) |
| **Этап C (alt-pm)** | Прототип alt-pm (на Go): распаковка RPM в `/alt/store`, активация поколений, `build-version.toml` / `generation.toml` | Пункты 4–6 плана DISTRO (образ, инсталлятор, загрузчик) начинаются **после** прототипа alt-pm |
| **Этап B (модульная система)** | Схема конфигурации (опции: `general`, `system`, `env`, `services`, `users`, `experimentals`, `OS`, `alt.gc`) | Для понимания, как конфигурация маппится в пакеты |
| **IR / контракт** | Спека IR и схема конфигурации (фиксируется документом до кода) | Нужен для понимания формата конфигурации |

### Что darkside может делать параллельно СЕЙЧАС (не ждёт PM)

- ✅ **Пункт 3 плана DISTRO:** Индекс — свой генератор repodata из репозиториев ALT (можно начинать сразу)
- ✅ **Исследование §2** — всё полностью в зоне ответственности darkside

---

## 4. АРХИТЕКТУРНЫЕ ПРИНЦИПЫ (для контекста при исследовании)

Из AGENTS.md §1 и PM.md §1.1–1.2 (ветка orflem, 2026-10-07; расхождения — §2.4):

1. **Системная база — RPM от ALT** (ядро, systemd, драйверы, firmware). Собирается штатными инструментами ALT (`mkimage`, `gear`, `hasher`, `alterator`). Установка/обновление — через alt-pm.

2. **Хранилище — `/alt/store`.** Пакет = каталог `название-версия-иттерация@хеш`. Hash = H(всех входов): sha256 → 160 бит → base32 (32 символа) — по PM.md §1.2 (в AGENTS.md ещё указан `sha256(rpm)` — см. §2.4). `@` — безопасный разделитель.

3. **Софт в FHS — через симлинки.** Активация поколения материализует симлинки `/usr/...` → `/alt/store/...`. Совместимость с императивным ALT.

4. **Зависимости — dnf5/libsolv** поверх repodata. RPM-семантика Provides/Requires. Store не дублирует closure'ами.

5. **Откаты:** Store — поколения (атомарно). RPM — dnf5 history (best-effort) + btrfs-снапшоты. Единый manifest: `{ rpm_txn, store_paths, config_hash, timestamp }`.

6. **Скриплеты (%post и т.п.)** выполняются при **активации поколения** (когда FHS уже готов). Политика: системный базовый слой — выполняем; userland — игнорируем или sandbox. Реализация скриплетов и CLI `alt` — bash, личная зона владельца (PM.md §1.1).

7. **ABI-риск снят:** userland — те же ALT-пакеты из того же канала → всё собрано против одного glibc. Смешивание p11 + Sisyphus запрещено.

8. **Каналы как входы флейка:** `alt-stable` (p11), `alt-unstable` (Sisyphus), `repo-flathub`.

9. **Substitution и зеркало:** путь известен до сборки; бинарное зеркало AltOS в РФ заменяет недоступный cache.nixos.org (PM.md §1.2).

10. **Форматы записей:** TOML — паспорта сборок и поколения (`alt/builds/`, `alt/generations/`), JSON — lock'и (`alt.lock`); `.alt` — единственный человекописный язык (PM.md §1.2).

---

## 5. ТЕКУЩЕЕ СОСТОЯНИЕ ЧЕРНОВИКОВ (для контекста)

### flake.alt (alt-pm/flake.alt)
```nix
{
  inputs {
    alt-stable.url = '<стабильный_репо_альта>';
    alt-unstable.url = '<нестабильный_репо_альта>';
    repo-flathub.url = '<эт_для_flatpak>';
  }
  let inputs: [ alt-stable, alt-unstable, repo-flathub, ... ] in:
  outputs {
    altosConfigurations.default {
      sources.pkgs = [ altpkgs = alt-stable, unstable = alt-unstable ];
      configuration = ./configuration.alt;
      sources.flatpak = [ repo-flathub ];
    };
  };
}
```
- Ждёт решений парсера (PM track): семантика шапки `let inputs: [...]`, правило голых слов, правило `key=value` в списках.

### configuration.alt (alt-pm/configuration.alt)
- Основной конфиг системы: `general`, `alt.gc`, `system` (packages, kernel, bootloader, filesystem, displayManager, desktop, network, audio, graphics, security), `env.packages`, `env.variables`, `services`, `users`, `experimentals`, `OS.version`
- Парсится только Nix-прототипом. Свой парсер не сделан.

### hardware-conf.alt (alt-pm/hardware-conf.alt)
```nix
{
  cpu { vendor = 'amd'; platform = 'x86_64'; }
  gpu { vendor = 'amd'; }
  fileSystems.'/' { device = '/dev/disk/by-uuid/'; fsType = 'btrfs'; options = [ 'subvol=@' ]; }
  fileSystems.'/boot' { device = '/dev/disk/by-uuid/'; fsType = 'vfat'; options = [ 'fmask=0077', 'dmask=0077' ]; }
  swapDevices = [ { device = '/dev/disk/by-uuid/'; } ];
  boot { initrd.availableKernelModules = [ 'nvme', 'xhci_pci', 'ahci', 'usbhid', 'usb_storage', 'sd_mod' ]; kernelModules = [ 'kvm-amd' ]; }
  pid1 { type = 'systemd'; package = pkgs.systemd; }
  networking.useDHCP = true;
}
```
- Пустые UUID, нет BIOS/UEFI, нет загрузчика.

---

## 6. ПЛАН РАБОТ DARKSIDE (из DISTRO.md §5)

### Исследование (ТЕКУЩИЙ ЭТАП)
1. ⚠ **Отчёт по §2 (репозитории):** «переиспользуем / оборачиваем / пишем с нуля» — заполнено для
   dnf5, libsolv, rpm, mkimage/gear/hasher/mkimage-profiles, Sisyphus, Ximper (§1.3–1.5);
   осталось: Nix (§1.1–1.2), alterator (частично — найден installer-distro-ximper), железный слой.
2. ⚠ **Выводы по Ximper/dnf5:** ✅ собрано (§1.5): **Ximper НЕ переходил на dnf5** — сборка apt-овая,
   рантайм через eepm (dnf5 лишь backend epm), инсталлятор на alterator. ⬜ Поднять у владельца
   расхождение с формулировкой AGENTS.md/STRUCTURE.md.

### Этап D — сборка дистрибутива (ПОСЛЕ этапа C PM)
3. ⬜ **Индекс:** свой генератор repodata из репозиториев ALT
   (✅ путь Etersoft найден: `createrepo_c --primary-files` + `pkglist-query` из apt-repo-tools,
   скрипты `etersoft-cron/dnf-metadata-functions.sh` — §1.5; решение «форк их цепочки vs
   свой на Go» — ⬜; учесть substitution-зеркало из §2.4 п.5)
4. ⬜ **Сборка образа:** `mkimage` + `gear` + `hasher`
   (ключевой вопрос: обход apt-rpm при наполнении — см. §1.6 п.1)
5. ⬜ **Инсталлятор:** свой (QML/Quickshell — решение владельца, §2.4 п.7) либо alterator как среда установки (§1.6 п.3)
6. ⬜ **Загрузчик и разметка диска** (решения из §2.1 этого документа)

> Зависимости: пункт 3 можно начинать **сейчас**; пункты 4–6 — после прототипа alt-pm (этап C, PM.md).

---

## 7. ЧТО НУЖНО ОТ ДАРКСАЙДА ПРЯМО СЕЙЧАС (чек-лист действий)

### Исследование (доставляемое: отчёт в Markdown)
- [ ] Изучить `src/libstore` Nix: путь в store, БД, GC, generations
- [ ] Изучить `lib/modules.nix` nixpkgs: система опций, типы, слияние
- [x] Изучить `include/libdnf5` dnf5: публичное API — ✅ структура каталогов собрана (§1.3)
- [x] Изучить `libdnf5/repo`: форматы repodata, загрузка репозиториев — ✅ каталоги: librepo, solv_repo, repo_sack (§1.3)
- [ ] Изучить `libdnf5/rpm`: распаковка payload, подписи — ⚠ каталоги собраны; чтение `rpm_signature.cpp`, `package.cpp` — ⬜
- [ ] Изучить `libdnf5/transaction`: транзакции, история, откаты — ⚠ каталоги собраны (transaction_history, transaction_sr, offline); чтение кода — ⬜
- [ ] Изучить `libdnf5/solv`: постановка задачи для libsolv — ⚠ найден `solv/solver.cpp`; прочитать — ⬜
- [ ] Изучить `dnf5/`: CLI как пример использования — ⬜
- [x] Изучить `openSUSE/libsolv`: формат задачи, маппинг Requires/Provides — ✅ структура src/ собрана (§1.4)
- [x] Изучить `rpm-software-management/rpm`: формат RPM, извлечение payload, скриплеты — ✅ ключевые файлы: fsm, psm, rpmscript, cpio (§1.4); прототип распаковки — ⬜
- [x] **Изучить git.altlinux.org:** `mkimage`, `gear`, `hasher` — ✅ через GitHub-мирообразы (§1.5); `alterator` — ⬜ (Anubis), но найден пример инсталлятора `installer-distro-ximper` (§1.5)
- [x] **Изучить Sisyphus:** формат репозитория, генерация repodata — ✅ проверено на зеркалах (§1.5)
- [x] **Изучить Ximper/dnf5:** что готово, что можно взять — ✅ собрано (§1.5): сборка apt-овая, рантайм = eepm, dnf5 лишь backend epm; ⬜ поднять расхождение с AGENTS.md у владельца
- [ ] **Ответить на 4 вопроса чек-листа** (§1.6) — ⚠ п.2 и п.3 додвинуты (§1.5); п.1 и п.4 ⬜
- [x] Прочитать обновлённый `PM.md` (ветка orflem, 6d9d268): Go-стек, семантика hash, три форматы, инсталлятор — ✅ внесено в §2.4
- [ ] Сверить расхождение `AGENTS.md` ↔ `PM.md` (libdnf5-библиотека vs референс, формат hash) — поднять у владельца (§0)
- [ ] **Поднять у владельца:** формулировка «переход ALT на DNF5 по Ximper» (AGENTS.md/STRUCTURE.md) не подтверждается (§1.5) — пересмотреть либо уточнить смысл
- [ ] **Запросить исходники `eepm-dbus`** (D-Bus-сервис `ru.etersoft.EPM`) — нет ни в Etersoft/eepm, ни в открытых проектах (§1.5)
- [x] **Дочитать `installer-distro-ximper`** (gitlab.eterfund, ref=sisyphus): `installer-steps`, `preinstall.d/`, `postinstall.d/`, `alterator-menu/` — ✅ прочитано (§1.5, altorater)
- [ ] Разобрать `mkimage-profiles` детально (`features.in/`, `sub.in/`; `conf.d/README` уже прочитан) — позиция владельца (§2.3 п.2): точки врезки под декларативный AltOS
- [x] **Выяснить, чем Etersoft генерирует RPM-MD** — ✅ **`createrepo_c` с `--primary-files`**
      (ALT-сборка) + `pkglist-query` из `apt-repo-tools`; скрипты — `etersoft-admin-essentials/etersoft-cron/dnf-metadata-functions.sh`, подпись `mirror-metadata@etersoft.ru` (§1.5). Решение по форку/своему генератору — §6 п.3.
- [ ] Определить инструмент btrfs-снапшотов и его связь с generation.toml (§2.1)
- [x] Сверить реальные имена пакетов ALT из `configuration.alt` (base, grub, linux-zen, sddm) с p11/Sisyphus (§2.2) — **сделано 2026-10-07**, таблица в §1.6
- [ ] Запросить у orflem копию/ссылку на Nix-прототип (`~/altnix` больше не существует — AGENTS.md §9 устарел)

#### Детализация задач чтения кода (что именно читать)

**Nix:**
- [ ] `src/libstore`: построение store-пути (hash → `/nix/store/<hash>-<name>`), формат
      БД установленных путей, алгоритм GC — референс для `/alt/store` и `alt.gc`
- [ ] `src/nix`: generations и переключение профилей — референс для поколений alt-pm

**dnf5 (дочитать):**
- [ ] `libdnf5/rpm/package.cpp`, `rpm_signature.cpp` — NEVRA-модель, проверка подписей —
      ⚠ **поведение задокументировано без кода** (§1.3); чтение кода — ⬜
- [ ] `libdnf5/transaction/transaction_history.cpp`, `transaction_sr.cpp`, `offline.cpp` —
      история, сериализация (кандидат в `generation.toml`, §2.4 п.8), offline-транзакции
      (кандидат в механизм активации поколения) — ⚠ **поведение задокументировано без кода** (§1.3)
- [ ] `libdnf5/solv/solver.cpp` — постановка задачи для libsolv — ⚠ **поведение
      задокументировано без кода** (§1.3)
- [ ] `dnf5/` CLI — как API собирается в пользовательское поведение — ⚠ **маппинг
      «команда dnf5 → аналог alt-pm» запланирован** (§1.3)

**rpm:**
- [ ] `lib/fsm.cc`, `lib/cpio.cc` — извлечение payload; цель: черновой прототип
      распаковки RPM → каталог без rpmdb и скриплетов (шаг к этапу C) —
      ⚠ **поведение задокументировано без кода** (§1.4): lead+header+cpio newc
- [ ] `lib/psm.cc`, `rpmscript.cc` — где выполняются скриплеты (для политики
      активации поколения, §1.6 AGENTS.md) — ⚠ **поведение задокументировано без кода** (§1.4):
      фазы psm, исполнение rpmscript при активации

**В итоговый отчёт (§9):**
- [ ] Перенести позиции §2.3 в разделы отчёта (для §8 «Ximper» — с выводом:
      сборка осталась apt-овой, dnf5 лишь backend epm, §1.5)

**Ximper/eepm (дочитать):**
- [ ] `Etersoft/eepm` `bin/distr_info`, `bin/epm-*` — как выбирается PMTYPE, как устроен
      backend-слой (референс для «обёртки над dnf5» в alt-pm, §1.5)
- [x] `ximperlinux/installer-distro-ximper` (ref=sisyphus): `installer-steps`,
      `preinstall.d/`, `postinstall.d/`, `alterator-menu/` — ✅ полный сценарий установки
      прочитан и зафиксирован (§1.5, alterator)
- [ ] `ximperlinux/ximper-system-updater` `backend/dbus`, `service/` — контракт
      D-Bus `ru.etersoft.EPM` (Query/Manage) — если свой GUI-инсталлятор/центр обновлений
      будет говорить с alt-pm через D-Bus (§2.4 п.7)

### Решения (принять и зафиксировать в документации)
- [ ] Выбрать загрузчик: GRUB vs systemd-boot
- [ ] Выбрать разметку: btrfs subvolumes vs LVM
- [ ] Выбрать схему UUID: генератор при установке vs ручной ввод
- [ ] Определить BIOS/UEFI стратегию
- [ ] Согласовать с владельцем: инсталлятор — QML/Quickshell vs alterator (§1.6 п.3, §2.4 п.7)
- [ ] Развести `fileSystems` между `hardware-conf.alt` и `configuration.alt`

### Документация
- [ ] Зафиксировать все выводы в отчёте (Markdown) — частично зафиксировано здесь (§1.3–1.5)
- [ ] Обновить `hardware-conf.alt` с реальными схемами (после решений)
- [ ] Синхронизировать с `configuration.alt` (убрать дублирование fileSystems)

---

## 8. КОНТАКТЫ / ССЫЛКИ ДЛЯ НАЧАЛА

| Ресурс | Ссылка / Путь | Примечание |
|--------|---------------|------------|
| Ветки этого репо | `darkside` (текущая), `orflem` (актуальный PM.md), `main` | remote: `gitlab.com/orflem/altos` |
| PM.md (ветка orflem) | коммит `6d9d268` «new info about package manager» от 2026-10-07 | новые решения: Go, hash §1.2, три форматы, QML-инсталлятор → §2.4 |
| NixOS/nix | https://github.com/NixOS/nix | не начато |
| NixOS/nixpkgs | https://github.com/NixOS/nixpkgs | не начато |
| dnf5 | https://github.com/rpm-software-management/dnf5 | структура собрана |
| libsolv | https://github.com/openSUSE/libsolv | структура собрана |
| rpm | https://github.com/rpm-software-management/rpm | структура собрана |
| ALT git (зеркала) | https://github.com/altlinux/{mkimage,gear,hasher,mkimage-profiles} | живой git.altlinux.org закрыт Anubis |
| Sisyphus (APT-pkglist) | http://ftp.altlinux.org/pub/distributions/ALTLinux/Sisyphus/x86_64/base/ | pkglist.classic.xz — бинарный APT-формат |
| Sisyphus (RPM-MD) | https://updates.etersoft.ru/pub/ALTLinux/Sisyphus/x86_64/repodata/ | repomd.xml подписан; генератор Etersoft |
| Ximper builder | https://gitlab.eterfund.ru/ximperlinux/ximper-builder | GitHub-репо пустое |
| Ximper mkimage-profiles | https://gitlab.eterfund.ru/ximperlinux/mkimage-profiles (ветка `next`) | |

---

## 9. ФОРМАТ ОТЧЁТА (рекомендуемый)

```markdown
# Отчёт исследования ALT-инфраструктуры (darkside)

## 1. NixOS/nix
### Переиспользуем как есть:
### Оборачиваем:
### Пишем с нуля:
### Ответы на вопросы (store path, DB, GC, generations):

## 2. NixOS/nixpkgs (модульная система)
### Переиспользуем как есть:
### Оборачиваем:
### Пишем с нуля:

## 3. dnf5 / libdnf5
### Переиспользуем как есть: (пусто — dnf5 = референс, §2.4 п.2)
### Оборачиваем:
### Пишем с нуля: верхний слой (repodata, транзакции, history) на Go — по образцу libdnf5
### Публичное API (include/libdnf5): что доступно как образец

## 4. libsolv
### Переиспользуем как есть:
### Оборачиваем:
### Пишем с нуля:

## 5. rpm (формат, payload, скриплеты)
### Переиспользуем как есть:
### Оборачиваем:
### Пишем с нуля:

## 6. ALT инфраструктура (git.altlinux.org)
### mkimage:
### gear:
### hasher:
### alterator:
### gears-репозитории:

## 7. Sisyphus репозиторий
### Формат:
### Генерация repodata:

## 8. Ximper / dnf5 в ALT
### Что готово:
### Что можно взять:

## 9. Ответы на чек-лист (§1.6)
1. mkimage-профили, минимальная система без apt-rpm:
2. Формат Sisyphus, repodata, Ximper:
3. alterator, свой инсталлятор:
4. Ядро, initrd, модули:

## 10. Решения по открытым вопросам (§2.1)
- Загрузчик:
- Разметка:
- UUID:
- BIOS/UEFI:

## 11. Разделение fileSystems
- hardware-conf.alt отвечает за:
- configuration.alt отвечает за:
```

---

## 10. ПРАВИЛА РАБОТЫ (из AGENTS.md §10)

- Файлы читаются/меняются только внутри `/home/darkside/altos`
- Комментарии и документация — по-русски
- Перед крупными изменениями — сначала план, потом код
- Коммит — только по просьбе владельца, сообщение показывается заранее

---

*Документ создан на основе DISTRO.md и AGENTS.md. Обновлять по мере продвижения исследования.*
