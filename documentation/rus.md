<div align="center">
	<img src="https://img.shields.io/github/last-commit/ORFLEM/AltOS?color=bbbbbb&label=Последний%20коммит&logo=git&style=for-the-badge&logoColor=D9E0EE&labelColor=1E202B" alt="last-commit">
	<img src="https://img.shields.io/github/repo-size/ORFLEM/AltOS?color=bbbbbb&label=Размер%20проекта&logo=protondrive&style=for-the-badge&logoColor=D9E0EE&labelColor=1E202B" alt="repo-size">
	<img src="https://img.shields.io/github/stars/ORFLEM/AltOS?color=bbbbbb&label=Звёзды%20проекта&logo=andela&style=for-the-badge&logoColor=D9E0EE&labelColor=1E202B" alt="stars">
	<img src="./images/horizon.svg" width="350px">
	<h1>> AltOS _</h1>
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

## [структура *AltOS*](../altos.md)

## -- Как устроен *AltOS* --:
- `.alt` - собственный декларативный язык, модульная система и конфигурация.
- `altval` - парсер, IR, Module Engine и BuildPlan.
- Backend Protocol - JSON интерфейс между Core и пакетными бэкендами.
- Executor / Staging - исполнение проверенного запроса и подготовка rootfs.
- XBPS adapter - первый рабочий пакетный бэкенд.

Планируемая структура системы:
- `/alt/store` - иммутабельное хранилище.
- `/alt/stratas` - rootfs страт.
- `/alt/profiles` - поколения и активное состояние.
- `/etc/altos` - конфигурация.

## -- Сборка *AltOS* --:
Для сборки прототипа нужны Go, GNU Make, Bash и Python 3 (mock-тесты).
Из корня репозитория:
```bash
make -j$(nproc)
make test
```
Проверка декларации:
```bash
./alt-pm/validator/altval -eval alt-pm/example-etc/configuration.alt
./alt-pm/validator/altval -plan alt-pm/example-etc/configuration.alt
```
Это сборка инструментов, не установка ОС. Подробности: [altos.md](../altos.md).

## -- Лицензия --:
Проект распространяется под лицензией **BSD 3-Clause License**.

Полный текст лицензии см. в файле [LICENSE](../LICENSE).
