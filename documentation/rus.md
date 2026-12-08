<div align="center">
	<img src="https://img.shields.io/github/last-commit/ORFLEM/AltOS?color=bbbbbb&label=Последний%20коммит&logo=git&style=for-the-badge&logoColor=D9E0EE&labelColor=1E202B" alt="last-commit">
	<img src="https://img.shields.io/github/repo-size/ORFLEM/AltOS?color=bbbbbb&label=Размер%20проекта&logo=protondrive&style=for-the-badge&logoColor=D9E0EE&labelColor=1E202B" alt="repo-size">
	<img src="https://img.shields.io/github/stars/ORFLEM/AltOS?color=bbbbbb&label=Звёзды%20проекта&logo=andela&style=for-the-badge&logoColor=D9E0EE&labelColor=1E202B" alt="stars">
	<img src="./images/horizon.svg" width="350px">
	<h1>AltOS</h1>
	<p>За пределами традиционной операционной системы.</p>
</div>

***

<div align="left">
	<h3>-- О проекте -- :</h3>
	<p>
	<i>AltOS</i> (Alternative OS Vision) - декларативный мета-дистрибутив, а в дальнейшем системный конструктор.<br>
	<br>
	Изначальная идея проекта - объединить декларативность NixOS и систему страт Bedrock Linux, при этом не привязывать пользователя к одному пакетному менеджеру или одной пакетной базе.<br>
	Вместо переустановки системы при дистрохоппинге предполагается менять её конфигурацию, в том числе пакетные экосистемы, ядро и PID1.<br>
	<br>
	На данный момент реализуется Linux часть проекта, первая страта - Void Linux (glibc, XBPS, runit).<br>
	Прототип v0.5.1 проверен на Void Linux в QEMU/KVM, ранее сборка rootfs проверялась на NixOS.<br>
	<br>
	<i>AltOS не должен ограничивать пользователя выбором одного дистрибутива.</i>
	</p>
	<h3>-- Разработчики --:</h3>
	<ul>
	<li><a href="https://github.com/ORFLEM">_ORFLEM_</a> - основатель проекта, AltLang, Core, архитектура и интеграция страт.</li>
	<li><a href="https://github.com/dark-siders">dark-siders</a> (Darkside) - разработка ALT-страты и исследование ALT Linux в этом направлении.</li>
	<li><a href="https://github.com/binarylinuxx">binarylinuxx</a> - разработка TUI-инсталлятора AltOS; автор Runix.</li>
	</ul>
	<h3>-- Дальнейший вектор --:</h3>
	<p>
	<b>[c]</b> F0.1 - базовый staging<br>
	<b>[c]</b> F0.2 - проверка trust bundle (происхождение ключа ещё требует независимой проверки)<br>
	<b>[c]</b> F0.3 - интеграционный прототип executor<br>
	<b>[i]</b> F0.4 - recovery / retry<br>
	<b>[n]</b> F0.5 - выбор ядра<br>
	<b>[i]</b> F0.6 - интеграционные тесты<br>
	<b>[p]</b> F1-F3 - Live ISO и сборка страты<br>
	<b>[p]</b> F4-F6 - FHS, загрузчик и первая загрузка<br>
	<b>[p]</b> F7 - инсталлятор<br>
	<b>[p]</b> F8-F9 - поколения, rollback и вторая страта<br>
	<br>
	c = completed; n = not completed; i = in progress; p = planned.<br>
	</p>
</div>

## -- ВАЖНО -- :
- AltOS пока не является загрузочной ОС, ISO и установка на ПК отсутствуют.
- Сборка 136 пакетов в rootfs и проверка пакетной базы выполнены в VM, это не тест загрузки AltOS.
- Staging и executor не являются security sandbox, пакетные скрипты выполняются от root. Привилегированные тесты проводить в отдельной VM, не на основной системе.
- Мультистратность, атомарные поколения, rollback и смена PID1 пока в планах.

## [структура *AltOS*](./structure_rus.md)

## -- Как устроен *AltOS* --:

### Что такое страта?

Страта - отдельная программная экосистема внутри AltOS, содержащая собственный userspace, rootfs, пакетную базу, библиотеки и ABI. Она не обязана быть самостоятельно загружаемой ОС. В Linux-части проекта страты используют одно активное ядро, а базовый слой отвечает за загрузку и системную интеграцию.

Например, Void-страта собирается через XBPS, ALT-страта — через APT-RPM и пакетную экосистему ALT. Это не означает, что RPM и XBPS должны устанавливать файлы в один rootfs. У каждой страты своя пакетная база и зависимости. ABI (двоичный интерфейс) определяет совместимость программ, библиотек и загрузчика ELF.

Страта не является VM (у неё нет собственного ядра), не является security sandbox и не является просто репозиторием пакетов. Репозиторий - источник пакетов, страта - собранное окружение. Поколение, в свою очередь, описывает состояние всей системы, потенциально включающее несколько страт.

### Бэкенды

Пакетный бэкенд - адаптер между Core и пакетным менеджером, а не сама страта. Системный бэкенд - проектируемый уровень интеграции с семейством ОС (Linux, в дальнейшем BSD/Darwin). Несовместимые системные бэкенды не смешиваются в одном активном окружении.

### AltLang и декларативность

Пользователь описывает желаемое состояние, Core вычисляет план, а исполнитель применяет его. Например, действующая декларация из `alt-pm/example-etc/configuration.alt`:

```alt
{
 imports = [./hardware-conf.alt, ./stratas.alt];
 system.packages = with xbps: [base-system, openssh, bash];
 general.hostname = lib.mk.force: 'altos';
}
```

`-eval` объединяет модули, `-plan` формирует план. Это не установка и не активация системы. Полная типизация и вычисление переменных ещё не завершены.

### Мультистратность и поколения

В дальнейшем пользователь сможет выбирать пакетные экосистемы, а Core будет интегрировать их в общее окружение. Планируются иммутабельное хранилище, поколения, rollback, сменяемые ядро и PID1, два выбираемых при загрузке состояния. Переключение ссылки на поколение не заменяет автоматически работающие процессы или ядро. Для rolling-release необходима фиксация входов. Сейчас проверена сборка Void rootfs (XBPS/runit) и ALT p11 rootfs (APT-RPM). ALT-страта не навязывает PID 1: пакетный слой собирается без main-пакета `systemd`, а init и сервисы выбирает план и рендерит Core (`altval -apply-init`).

## -- Текущее состояние *AltOS* --:


- v0.3: на NixOS установлены 136 пакетов; dracut создал initramfs, проверены владельцы, SUID и OpenSSH triggers. Фактически установлен Linux 6.18.65, а не linux-zen из BuildPlan.
- v0.4–v0.4.1: универсальный staging, проверка trust bundle и повторный запуск после сбоя синхронизации проверены на NixOS; mock-тесты отвергают изменённые и неизвестные ключи.
- v0.5: отдельный executor проверен в Void VM (QEMU/KVM, runit, Btrfs, SSH). После временного DNS-сбоя установлены 136 пакетов; проверены UID/GID, sudo 4755, OpenSSH triggers, chroot, отсутствие видимых оставшихся монтирований. pkgdb выявил повреждённое Unicode-имя сертификата.
- v0.5.1: после установки C.UTF-8 в окружении executor выполнена чистая сборка с прежним кешем: 0 downloaded, 136 installed, 136 configured, `{"protocol":"1","ok":true}`. `xbps-pkgdb -a` не вывел ошибок, имя сертификата восстановлено. Отдельный код возврата pkgdb не записан. Повторная проверка всех метаданных после v0.5.1 ещё не зафиксирована.
- ALT p11 (2026-12-02): `executor → staging-run → apt-rpm-adapter` на чистом root установил 686 пакетов без ошибок (исторический seed с явным `systemd`); manifest совпал с ручной сборкой по именам (отличается только обновлённая версия `libpcsclite`). `chroot` и `/etc/os-release` проверены. Сейчас пакетный слой init-нейтрален: `systemd` исключён из seed, адаптер не вызывает `systemctl` и не создаёт `/sbin/init`. Настройку rootfs (hostname, локаль, время, пустой `machine-id`, SSH-ключи) применяет Core в executor; PID 1 и сервисы рендерит `altval -apply-init` из `*.gen`. Новый набор проверен unit- и mock-интеграционными тестами; повторный реальный прогон — отдельная проверка.

Открытые вопросы: причина периодического DNS-сбоя, ложноположительный успех синхронизации XBPS, восстановление после частичной установки, проверяемый манифест rootfs, независимая проверка ключа, аудит executor, фиксация входов и реальный выбор ядра. Для ALT manifest, описание, архив, `sha256` и публикация в `/alt/stratas` вынесены в операцию `finalize`; `finalize` проверен на готовом rootfs (manifest 686 строк, архив 94 907 283 байта, `zstd -t` и публикация успешны). Поле `init` в описании — метаданные плана; `generators/systemd.gen` остаётся заготовкой, полный запуск systemd как PID 1 не проверялся. Через executor в ALT VM также проверены `inspect` (686 записей `rpm -qa`) и `sync` (обновление индексов в disposable root). Загрузка собранной страты как самостоятельной ОС пока не проверена.

## -- Сборка *AltOS* --:


### 1 Сборка и тестирование

Для сборки необходимы Go, GNU Make и Bash; mock-тесты используют Python 3.

```bash
# Из корня репозитория AltOS
make -j$(nproc)
make test
```

Makefile автоматически собирает `altval`, `alt-executor`, `xbps-adapter` и `apt-rpm-adapter`. Цель `test` запускает модульные и mock-интеграционные тесты.

### 2 Проверка декларации

Из корня `alt-pm`:

```bash
./validator/altval -eval example-etc/configuration.alt
./validator/altval -plan example-etc/configuration.alt
```

### 3 Реальная сборка страты

Реальный тест рекомендуется выполнять в отдельной VM.

Администратор предварительно устанавливает проверенные executor, staging-run, xbps-adapter, статические XBPS install/query/pkgdb и trust bundle в `/opt/altos-executor` (инструменты в `tools/`, ключи в `tools/xbps-trust/`). Для ALT там же размещаются `apt-rpm-adapter`, плоский toolroot `tools/apt-rpm`, `tools/aptbox-template` и `tools/apt-rpm-trust`; их собирает `scripts/build-alt-toolroot.sh` внутри ALT.

Все доверенные пути должны принадлежать root и не быть доступны на запись обычному пользователю. Необходимо создать отдельные root и cache; не использовать существующую систему.

```bash
sudo install -d -m 0755 /mnt/altos-stage5/{root,cache} /etc/altos-executor

./validator/altval -backend-request=xbps \
  -root /mnt/altos-stage5/root \
  -cache /mnt/altos-stage5/cache \
  -tools /opt/altos-executor/tools \
  example-etc/configuration.alt > request.json
```

Политика содержит `request` (проверенный администратором JSON-запрос), `runner` (`/opt/altos-executor/staging-run`) и `backend` (`/opt/altos-executor/xbps-adapter`).

После проверки всех полей администратор устанавливает policy.json и запускает executor:

```bash
sudo install -m 0644 policy.json /etc/altos-executor/policy.json
sudo /opt/altos-executor/alt-executor < request.json
sudo /opt/altos-executor/tools/xbps-pkgdb.static -r /mnt/altos-stage5/root -a
```

Не заменять политику во время исполнения. Подробности — [F0.3.md](../alt-pm/F0.3.md) с поправкой на UTF-8 окружение v0.5.1. Не использовать старую схему запуска altval от root.

ALT-страта входит в конвейер через `apt-rpm`-адаптер; установка 686 пакетов проверена в VM. Ручная сборка ALT p11 rootfs — с проверенными командами, фактическими результатами и ограничениями — описана в [alt-stratum-build_rus.md](./alt-stratum-build_rus.md).

### 4 Очистка

```bash
make clean
```

Удаляются скомпилированные компоненты из дерева проекта. Установленный runtime, кеш и собранные страты не затрагиваются.


## -- Лицензия --:
Этот проект распространяется под лицензией **BSD 3-Clause License**.

Простыми словами это значит:
- Вы можете что угодно делать с кодом, но автор держит на проект авторские права.
- Вы обязаны указать исходный проект и автора в форке, даже если он закрыт по коду.
- Вы не можете использовать для продвижения своей версии проекта лицо (никнейм, прочие упоминания) автора без его разрешения.

Это гарантирует, что имя автора и проект всегда будут указаны, а имя автора не станет инструментом продвижения чужих форков.

Полный текст лицензии см. в файле [LICENSE](./LICENSE).

