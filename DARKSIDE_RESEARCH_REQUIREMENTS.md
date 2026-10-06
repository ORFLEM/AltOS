# DARKSIDE_RESEARCH_REQUIREMENTS.md
# Вся информация, которую нужно собрать/решить участнику darkside (трек DISTRO)
# Основано на DISTRO.md и AGENTS.md
# Статус: заполняется по мере исследования. Последнее обновление — 2026-10-06.

---

## 0. СТАТУС ИССЛЕДОВАНИЯ

| Раздел | Тема | Статус |
|--------|------|--------|
| §1.1 | NixOS/nix (store, поколения) | ⬜ не начато |
| §1.2 | NixOS/nixpkgs (модульная система) | ⬜ не начато |
| §1.3 | dnf5 / libdnf5 | ✅ структура каталогов собрана |
| §1.4 | libsolv + rpm | ✅ структура каталогов собрана |
| §1.5 | ALT: mkimage, gear, hasher, mkimage-profiles | ✅ базово собрано (GitHub-мирообразы) |
| §1.5 | Sisyphus: формат репо, repodata | ✅ проверено на живых зеркалах |
| §1.5 | Ximper (Etersoft) | ✅ базово собрано (gitlab.eterfund.ru API) |
| §1.5 | alterator | ⬜ не начато (en.altlinux.org блокирует Anubis) |
| §1.6 | Ответы на чек-лист | ⚠ частично (2 из 4) |

**Блокеры доступа:**
- `git.altlinux.org` / `en.altlinux.org` — бот-защита Anubis (PoW). Используем GitHub-мирообразы `altlinux/*`.
- `libdnf5/solver` — не существует как каталог: солвер лежит в `libdnf5/solv/solver.cpp`.
- GitHub-мирообраз `altlinux/mkimage` не обновлялся с 2021 г. — актуальный исходник только на git.altlinux.org.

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

| Вопрос | Ответ |
|--------|-------|
| Как извлечь payload без установки? | `rpm2cpio`-путь: lead + header + cpio-payload (`lib/cpio.cc`); или `fsm` в chroot. ⬜ Написать прототип распаковки в `/alt/store`. |
| Где выполняются %post/%pre? | `psm.cc` (пакетная машина состояний) → `rpmscript.cc`. В alt-pm переносим на этап **активации поколения** (политика §1.6 AGENTS.md). |
| Какие гарантии даёт rpm? | Проверка digest/подписи (`rpmvs`), порядок (`order.cc`), транзакционность rpmdb — **не нужны** (наш store атомарен поколениями). |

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
  - **Вывод:** генератор RPM-MD для Sisyphus у Etersoft **уже работает** (см. §7.2). Наш индекс —
    либо форк их скрипта, либо свой поверх pkglist/APT. ⬜ Выяснить, чем именно они генерируют (createrepo_c?).

#### Ximper Linux (Etersoft) — переход на dnf5
**ФАКТЫ (gitlab.eterfund.ru API):**
- `ximperlinux/ximper-builder` (ветка `main`): `bin/build-distro`, `bin/deploy`, `bin/cleartmp`,
  `bin/gen-apt-conf`, `bin/gen_md5`, `bin/mki-prepare-workdir`, `bin/torrents_*`, `bin/common`.
  README: сборка образов Ximper с DE (gnome, kde, hyprland), опции `--de`, `--nvidia`, `--repos`,
  `--network`; клонирует рядом `mkimage-profiles`; запуск `./bin/build-distro [версия]`.
- **`bin/gen-apt-conf` — генерирует `apt.conf` + `sources.list`**, карта репозиториев
  (`REPO_DEFS`: deferred → `classic|Etersoft Sisyphus/Deferred` и т.д.), базы
  `NET_BASE=https://download.etersoft.ru/pub`, `LOCAL_BASE=file:/var/ftp/pub`.
- `ximperlinux/mkimage-profiles` (ветка `next`) — та же структура, что у altlinux.
- GitHub `Etersoft/XimperLinux` (main, 2024-10) — **пустой** (только `.github/`), живой код в gitlab.eterfund.ru.

> ⚠ **Важное уточнение к гипотезе AGENTS.md:** ximper-builder по-прежнему вращается вокруг
> **apt.conf/mkimage-profiles**, а не вокруг dnf5-repodata. Их «переход на dnf5» — ⬜ требует
> отдельной проверки: возможно, dnf5 используется только в рантайме дистрибутива, а сборочный
> конвейер остался apt-овым. Это меняет ответ «что берём от Ximper».

#### alterator
- ⬜ Не начато: `github.com/altlinux/alterator` и `installer` — 404; живой источник на git.altlinux.org (Anubis).

---

### 1.6 Чек-лист вопросов (обязательно покрыть в отчёте)

| № | Вопрос | Источник | Статус |
|---|--------|----------|--------|
| 1 | Как устроены `mkimage`-профили? Можно ли собрать минимальную систему без apt-rpm (чистый chroot из RPM)? | DISTRO.md §2.5 | ⚠ Частично: см. §1.5. Профили = conf.d/sub.in/features.in + `APTCONF`. **Без apt-rpm — вопрос открыт:** hasher умеет `hsh-initroot` из RPM, но наполнение профиля настроено под apt. ⬜ Прочитать `mkimage` `config-hasher.mk.in` + `bin/`. |
| 2 | Формат Sisyphus-репозитория? Генерация repodata? Что сделал Ximper для dnf5? | DISTRO.md §2.5 | ⚠ Частично: формат = бинарный APT-pkglist (§1.5); RPM-MD уже есть у Etersoft (`updates.etersoft.ru/.../repodata/`, подписан). Ximper = обёртка над mkimage-profiles + apt.conf; их вклад в dnf5 ⬜ уточнить. |
| 3 | Как работает `alterator`, от чего зависит? Реалистичен ли свой инсталлятор поверх alt-pm? | DISTRO.md §2.5 | ⬜ Не начато (Anubis на git.altlinux.org). |
| 4 | Железный слой: ядро, initrd, модули — что берёт ALT и как собирается? | DISTRO.md §2.5 | ⬜ Не начато. |

---

## 2. ОТКРЫТЫЕ ВОПРОСЫ ТРЕКА DISTRO (нужны решения darkside)

### 2.1 Загрузчик и разметка (DISTRO.md §4 / AGENTS.md §7.3)

| Вопрос | Варианты | Решение darkside |
|--------|----------|------------------|
| **Загрузчик** | GRUB (ALT-штатный) ИЛИ `systemd-boot` | ⬜ Нужно выбрать |
| **Разметка диска** | GPT + отдельный ESP, **btrfs с subvolumes** ИЛИ **LVM** | ⬜ Нужно выбрать |
| **UUID разделов** | Генератор при установке ИЛИ руками в `hardware-conf.alt` | ⬜ Нужно выбрать |
| **BIOS/UEFI** | Способ установки не определён в `hardware-conf.alt` | ⬜ Нужно определить |

> **Примечание:** В `hardware-conf.alt` сейчас заглушки: `device = '/dev/disk/by-uuid/'` — пустые UUID.

---

### 2.2 Известные проблемы в черновиках, касающиеся DISTRO (AGENTS.md §5)

| Проблема | Описание | Действие darkside |
|----------|----------|-------------------|
| `fileSystems` дублирование | Задаётся и в `hardware-conf.alt`, и в `configuration.alt` | Развести: где что задаётся? |
| UUID разделов | Не определены в `hardware-conf.alt` | Определить схему (см. 2.1) |
| Способ установки | BIOS/UEFI, GRUB/системный загрузчик не заданы | Определить (см. 2.1) |


### 2.3 Позиции владельца, зафиксированные в обсуждении (2026-10-06)

| № | Позиция | Следствие для исследования |
|---|---------|---------------------------|
| 1 | **Ansible и SaltStack отвергнуты** — не дают атомарности и иммутабельности («натягивание совы на глобус») | Не исследуем их как основу; декларативность — из логики Nix, работа с пакетами — из dnf5 |
| 2 | **`mkimage-profiles` перспективен для адаптации под фулл-декларативный AltOS**, а не только для сборки ISO | Разобрать структуру детально (`conf.d/`, `features.in/`, `sub.in/`) в рамках §1.5, оценить точки врезки |
| 3 | **`alterator` — только инсталлятор; как конфигуратор не подошёл** | В §1.6 п.3 делать упор: свой инсталлятор поверх alt-pm vs переиспользование alterator только на этапе установки |

---

## 3. ЗАВИСИМОСТИ ОТ ТРЕКА PM (orflem)

### То, что darkside должен знать/ждать от orflem

| Этап PM | Что выдаёт | Когда нужно DISTRO |
|---------|------------|-------------------|
| **Этап C (alt-pm)** | Прототип alt-pm: распаковка RPM в `/alt/store`, активация поколений, манифест | Пункты 4–6 плана DISTRO (образ, инсталлятор, загрузчик) начинаются **после** прототипа alt-pm |
| **Этап B (модульная система)** | Схема конфигурации (опции: `general`, `system`, `env`, `services`, `users`, `experimentals`, `OS`, `alt.gc`) | Для понимания, как конфигурация маппится в пакеты |
| **IR / контракт** | Спека IR и схема конфигурации (фиксируется документом до кода) | Нужен для понимания формата конфигурации |

### Что darkside может делать параллельно СЕЙЧАС (не ждёт PM)

- ✅ **Пункт 3 плана DISTRO:** Индекс — свой генератор repodata из репозиториев ALT (можно начинать сразу)
- ✅ **Исследование §2** — всё полностью в зоне ответственности darkside

---

## 4. АРХИТЕКТУРНЫЕ ПРИНЦИПЫ (для контекста при исследовании)

Из AGENTS.md §1 (зафиксировано владельцем):

1. **Системная база — RPM от ALT** (ядро, systemd, драйверы, firmware). Собирается штатными инструментами ALT (`mkimage`, `gear`, `hasher`, `alterator`). Установка/обновление — через alt-pm.

2. **Хранилище — `/alt/store`.** Пакет = каталог `название-версия-иттерация@sha256(rpm)`. Hash = sha256 RPM-файла (или payload). `@` — безопасный разделитель.

3. **Софт в FHS — через симлинки.** Активация поколения материализует симлинки `/usr/...` → `/alt/store/...`. Совместимость с императивным ALT.

4. **Зависимости — dnf5/libsolv** поверх repodata. RPM-семантика Provides/Requires. Store не дублирует closure'ами.

5. **Откаты:** Store — поколения (атомарно). RPM — dnf5 history (best-effort) + btrfs-снапшоты. Единый manifest: `{ rpm_txn, store_paths, config_hash, timestamp }`.

6. **Скриплеты (%post и т.п.)** выполняются при **активации поколения** (когда FHS уже готов). Политика: системный базовый слой — выполняем; userland — игнорируем или sandbox.

7. **ABI-риск снят:** userland — те же ALT-пакеты из того же канала → всё собрано против одного glibc. Смешивание p11 + Sisyphus запрещено.

8. **Каналы как входы флейка:** `alt-stable` (p11), `alt-unstable` (Sisyphus), `repo-flathub`.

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
   осталось: Nix (§1.1–1.2), alterator, железный слой.
2. ⚠ **Выводы по Ximper/dnf5:** собрано (§1.5) — но гипотеза «переход на dnf5» не подтверждена
   (генерится apt.conf). ⬜ Уточнить, что реально делает Ximper для dnf5.

### Этап D — сборка дистрибутива (ПОСЛЕ этапа C PM)
3. ⬜ **Индекс:** свой генератор repodata из репозиториев ALT
   (данные: RPM-MD у Etersoft уже есть — решить: форк их генератора vs свой поверх APT-pkglist)
4. ⬜ **Сборка образа:** `mkimage` + `gear` + `hasher`
   (ключевой вопрос: обход apt-rpm при наполнении — см. §1.6 п.1)
5. ⬜ **Инсталлятор:** `alterator` или свой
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
- [x] **Изучить git.altlinux.org:** `mkimage`, `gear`, `hasher` — ✅ через GitHub-мирообразы (§1.5); `alterator` — ⬜ (Anubis)
- [x] **Изучить Sisyphus:** формат репозитория, генерация repodata — ✅ проверено на зеркалах (§1.5)
- [x] **Изучить Ximper/dnf5:** что готово, что можно взять — ✅ базово (§1.5); уточнение про dnf5 — ⬜
- [ ] **Ответить на 4 вопроса чек-листа** (§1.6) — ⚠ 2 из 4 частично

#### Детализация задач чтения кода (что именно читать)

**Nix:**
- [ ] `src/libstore`: построение store-пути (hash → `/nix/store/<hash>-<name>`), формат
      БД установленных путей, алгоритм GC — референс для `/alt/store` и `alt.gc`
- [ ] `src/nix`: generations и переключение профилей — референс для поколений alt-pm

**dnf5 (дочитать):**
- [ ] `libdnf5/rpm/package.cpp`, `rpm_signature.cpp` — NEVRA-модель, проверка подписей
- [ ] `libdnf5/transaction/transaction_history.cpp`, `transaction_sr.cpp`, `offline.cpp` —
      история, сериализация (кандидат в manifest поколения), offline-транзакции
      (кандидат в механизм активации поколения)
- [ ] `libdnf5/solv/solver.cpp` — постановка задачи для libsolv
- [ ] `dnf5/` CLI — как API собирается в пользовательское поведение

**rpm:**
- [ ] `lib/fsm.cc`, `lib/cpio.cc` — извлечение payload; цель: черновой прототип
      распаковки RPM → каталог без rpmdb и скриплетов (шаг к этапу C)
- [ ] `lib/psm.cc`, `rpmscript.cc` — где выполняются скриплеты (для политики
      активации поколения, §1.6 AGENTS.md)

**В итоговый отчёт (§9):**
- [ ] Перенести позиции §2.3 в разделы отчёта (для §8 «Ximper» — с оговоркой
      про неподтверждённый dnf5-переход)

### Решения (принять и зафиксировать в документации)
- [ ] Выбрать загрузчик: GRUB vs systemd-boot
- [ ] Выбрать разметку: btrfs subvolumes vs LVM
- [ ] Выбрать схему UUID: генератор при установке vs ручной ввод
- [ ] Определить BIOS/UEFI стратегию
- [ ] Развести `fileSystems` между `hardware-conf.alt` и `configuration.alt`

### Документация
- [ ] Зафиксировать все выводы в отчёте (Markdown) — частично зафиксировано здесь (§1.3–1.5)
- [ ] Обновить `hardware-conf.alt` с реальными схемами (после решений)
- [ ] Синхронизировать с `configuration.alt` (убрать дублирование fileSystems)

---

## 8. КОНТАКТЫ / ССЫЛКИ ДЛЯ НАЧАЛА

| Ресурс | Ссылка / Путь | Примечание |
|--------|---------------|------------|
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
### Переиспользуем как есть:
### Оборачиваем:
### Пишем с нуля:
### Публичное API (include/libdnf5): что доступно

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
