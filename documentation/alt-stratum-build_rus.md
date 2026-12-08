# Сборка ALT-страты для AltOS

**Язык:** русский · [English](./alt-stratum-build_eng.md)

Практическое руководство: от чистой VM с ALT Linux до rootfs, пригодного
для подключения к конвейеру AltOS.

> **Статус.** Ручной bootstrap ALT-rootfs и интеграция в конвейер проверены.
> Адаптер `apt-rpm`, toolroot, trust bundle и ALT-декларация реализованы:
> `executor` → `staging-run` → `apt-rpm-adapter` ставит пользовательскую базу
> на чистый root. Пакетная страта больше не навязывает PID 1: `systemd`
> исключён из seed-набора, адаптер не вызывает `systemctl` и не создаёт
> `/sbin/init`. Общая настройка rootfs (hostname, локаль, время,
> `machine-id`, SSH-ключи) перенесена в Core (executor), а PID 1 и сервисы
> выбираются планом и рендерятся отдельной точкой входа
> `altval -apply-init` из `*.gen`. Manifest, описание, архив, `sha256` и
> публикация остаются в операции backend `finalize`; поле `init` в описании
> — метаданные из плана. `finalize` проверен на готовом 686-пакетном rootfs
> через executor: manifest 686 строк, архив и `sha256` созданы, `zstd -t`
> и публикация прошли.
>
> **Проверено** на ALT Workstation 11.1 Live ISO x86_64 (2025-08-20) с
> репозиторием `p11/branch` по состоянию на 2026-12-02. Имена пакетов и
> версии меняются вместе со снимком ветки — сверяй их через `apt-cache`
> на своей машине.
>
> **Ограничение.** Цифры прогона в разделах 1 и 9 относятся к прежнему
> seed-набору, в котором `systemd` устанавливался явно. Новый
> init-нейтральный набор проверен unit- и mock-интеграционными тестами;
> повторный реальный прогон на ALT с новым manifest — отдельная проверка.

---

## 1. Результат проверенного прогона

| Параметр | Значение |
|---|---|
| Дистрибутив | ALT p11 (`p11/branch`, `os-release` — 11.5) |
| Архитектура | `x86_64` (+ `noarch`) |
| libc | glibc 2.38 |
| init | systemd 258.9 (в историческом прогоне; текущий seed PID 1 не задаёт) |
| Пакетный менеджер | `apt-rpm` (rpm 4.13) |
| Пакетов в rootfs | 686 (исторический прогон) |
| Размер rootfs | 556 МиБ |
| Архив | `alt-stratum.tar.zst`, 96 945 542 байта (92,5 МиБ) |
| sha256 | `9a621522d45dcb97aa2debe721e15b561671ea4984030a41ca65128e73f06280` |
| Ядро | намеренно не установлено |

Артефакты: `alt-stratum.tar.zst`, `alt-stratum.tar.zst.sha256`,
`alt.manifest` (686 строк), `alt-stratum.json`.

Что важно понимать про результат:

- **`apt` в целевой rootfs не установлен.** Это норма: `apt-rpm` — инструмент
  сборочного окружения, он ставит пакеты в чужой root. Страте нужен `rpm`
  и rpmdb, а не `apt`.
- **Ядро и initramfs в страту не входят.** Их даёт базовый слой AltOS.
- `/bin`, `/sbin`, `/lib`, `/lib64` — симлинки на `usr/*` (как в ALT).
- `machine-id` пуст, host-ключей SSH нет: они создаются при первом запуске.

### 1.1 Прогон через конвейер

Тот же набор ставится не только скриптом, но и штатным путём AltOS:

```
executor → staging-run → apt-rpm-adapter → apt-rpm
```

| Параметр | Значение |
|---|---|
| Декларация | `alt-pm/example-etc/configuration-alt.alt` |
| Операция | `install` |
| Пакетов установлено | 686 (исторический прогон) |
| Ошибок распаковки и скриптлетов | 0 |
| Манифест | совпадает с эталонным по именам; отличается только версия `libpcsclite` (обновилась на зеркале) |
| Проверка `chroot` | `/bin/sh` запускается, `/etc/os-release` создан |
| Настройка Core | `hostname`, `locale.conf`, `localtime`, пустой `machine-id`; SSH host-ключи удалены |
| PID 1 и сервисы | выбираются планом отдельно от пакетов: `altval -apply-init` рендерит `*.gen` в rootfs (проверено unit/mock-тестами) |
| Сверка с ручным rootfs | конфигурационных пробелов нет; остались пакетные и runtime-файлы |

Настройку rootfs выполняет Core (executor), а не пакетный адаптер: запрос
несёт блок `configure`, но executor вырезает его перед вызовом backend.
PID 1 и сервисы — отдельная операция `altval -apply-init` (раздел 12.10).
Шаги 9–11 (проверки, manifest, архив и публикация) вынесены в отдельную
операцию backend `finalize` (раздел 12.11). Цифры 686 пакетов и состав
`chroot`-проверки относятся к прежнему прогону с явным `systemd`; после
исключения main-пакета manifest нужно пересобрать и сверить заново.

---

## 2. Нужна ли виртуалка с ALT Linux

Да. Точнее, нужно **окружение ALT с рабочим `apt-rpm`**, а не обязательно
полноценно установленная система.

| Вариант | Что нужно | Статус |
|---|---|---|
| VM с Live ISO ALT p11 | QEMU/KVM + ISO + диск для сборки | **проверено**: установка не требуется |
| VM с установленным ALT p11 | QEMU/KVM + ISO | тоже подходит, дольше на 15–20 минут |
| chroot на реальном ALT-хосте | ALT p11 на железе | риск задеть хост |
| NixOS или Debian как хост | — | не годится |

Чего делать **не надо**: собирать ALT-rootfs напрямую из NixOS или Debian.
`rpm`-скриптлеты, rpmdb и `apt-rpm` рассчитаны на родное окружение;
кросс-bootstrap без ALT-userspace даёт непредсказуемые ошибки.

**Live-сессия эфемерна:** корень — overlay в RAM. Сборку поэтому ведут на
отдельном диске VM (`/dev/sda`), а не в `/`. Диск переживает перезагрузку,
но монтировать его придётся заново.

**Сам rootfs не обязан быть загружаемым.** Страта — это userspace с
собственной пакетной базой; ядро и загрузку обеспечивает базовый слой.
Поэтому загрузчик внутри rootfs не нужен, а проверки через `chroot`
достаточно.

---

## 3. Общая схема

```
VM ALT p11 (Live или установленный)
  │
  ├─ диск VM: GPT + ext4                (parted, mkfs.ext4)
  ├─ каталоги rootfs + rpmdb            (rpm --initdb)
  ├─ aptbox: копия /etc/apt             (vendors, pkgpriorities)
  ├─ apt.conf с RPM::RootDir            (пакеты идут в цель, не в VM)
  ├─ ключи ALT → rpmdb цели             (427 ключей)
  ├─ /tmp/.private/root                 (для триггера alt-os-release)
  ├─ seed: basesystem → interactivesystem
  ├─ база: sshd, NetworkManager, утилиты (без навязанного PID 1)
  ├─ настройка: locale, hostname, tz, machine-id
  ├─ проверки: rpm -Va, симлинки, setuid, утечки, chroot
  └─ упаковка: tar.zst + manifest + sha256
        │
        ├─ AltOS: backend apt-rpm → staging-run → rootfs
        └─ AltOS Core: configure в executor, PID 1 и сервисы из *.gen
```

---

## 4. Требования

- 5 ГБ на rootfs, кеш и состояние APT (проверено: 556 МиБ + 235 МиБ кеша +
  222 МиБ индексов). С запасом — 15–20 ГБ.
- 4 ГБ RAM минимум. Live-ISO монтирует корень в память, поэтому при 2 ГБ
  свободного места в overlay работать тесно, но можно, если сборка идёт
  на диск.
- root внутри VM (`sudo` или прямой вход root).
- Сеть до зеркала ALT.
- Для интеграции: Go, GNU Make, Bash (см. корневой `Makefile`).

```bash
df -h /mnt
free -h
nproc
```

---

## 5. Фаза 1. Окружение ALT

### 5.1 Образ

Возьми x86_64 ISO p11 с зеркала:

<https://ftp.altlinux.org/pub/distributions/ALTLinux/p11/images/>

Имя файла зависит от снимка (вид `alt-p11.*-x86_64.iso`). Рядом обычно лежит
контрольная сумма — проверь её:

```bash
sha256sum -c <файл>.sha256
```

Проверенный прогон шёл с `ALT Workstation 11.1 x86_64 2025-08-20`.

### 5.2 Создание VM (QEMU/KVM)

```bash
qemu-img create -f qcow2 alt-p11.qcow2 40G

qemu-system-x86_64 \
  -enable-kvm -machine q35 -cpu host \
  -m 8192 -smp 4 \
  -drive file=alt-p11.qcow2,if=virtio,format=qcow2 \
  -cdrom alt-p11-x86_64.iso \
  -boot order=d \
  -nic user,model=virtio-net-pci \
  -device virtio-vga -display gtk
```

Альтернатива — `virt-manager`: VM, ISO, 40 ГБ диска, 8 ГБ RAM, сеть NAT.

В проверенном прогоне диск VM был 60 ГиБ (`/dev/sda`, `QEMU HARDDISK`),
а доступ к Live-сессии шёл по SSH через NAT-адрес VM.

### 5.3 Live-сессия или установка

Ставить ALT на диск **не обязательно**. Live-сессия даёт всё нужное:
`apt-rpm`, `rpm`, `rpmkeys`, `gpg`, `tar`, `zstd`, сеть.

Если ставишь — обычный инсталлятор: `/` (ext4) и swap, пользователь с
`sudo`, DHCP, без дополнительных репозиториев.

### 5.4 Диск для сборки

Всё, что создаётся, размещай на отдельном диске VM, не в overlay:

```bash
lsblk -o NAME,SIZE,TYPE,FSTYPE,MOUNTPOINTS
# NAME  SIZE TYPE FSTYPE MOUNTPOINTS
# sda    60G disk
# sr0   6.4G rom  iso9660 /image

sudo parted -s /dev/sda mklabel gpt mkpart primary ext4 1MiB 100%
sudo partprobe /dev/sda
sudo udevadm settle

sudo mkfs.ext4 -F -L altos /dev/sda1
sudo mkdir -p /mnt/altos
sudo mount /dev/sda1 /mnt/altos

findmnt -no SOURCE,FSTYPE,SIZE,AVAIL /mnt/altos
# /dev/sda1 ext4 58.8G 55.7G
```

`/dev/sda` здесь — диск **внутри VM**. Убедись в этом до разметки:
`lsblk -d -o NAME,SIZE,MODEL` покажет `QEMU HARDDISK` (или аналогичный
виртуальный диск).

### 5.5 Проверка окружения

```bash
cat /etc/altlinux-release
apt-repo
rpm --eval '%{_arch}'
rpm -q apt rpm systemd
```

Проверенный вывод:

```
ALT Workstation 11.1 (Prometheus)
rpm [p11] ... p11/branch/x86_64 classic
rpm [p11] ... p11/branch/x86_64-i586 classic
rpm [p11] ... p11/branch/noarch classic
x86_64
apt-0.5.15lorg2-alt97.x86_64
rpm-4.13.0.1-alt40.x86_64
systemd-255.22-alt1.x86_64
```

Версии хоста и цели не совпадают — это нормально: хост остаётся на версиях
Live-снимка, цель получает актуальное состояние `p11/branch`
(в проверенном прогоне — systemd 258.9, rpm 4.13.0.1-alt45). `systemd` в
списке относится к хосту VM и не задаёт PID 1 страты.

`x86_64-i586` в сборке не нужен: для страты достаточно `x86_64` + `noarch`.

---

## 6. Фаза 2. Целевой rootfs и aptbox

Все команды ниже — внутри VM, от root.

### 6.1 Переменные

```bash
export WORK=/mnt/altos
export ROOT="$WORK/rootfs/alt"
export APTBOX="$WORK/aptbox"
export STATE="$WORK/aptstate"
export CACHE="$WORK/aptcache"
export CONF="$WORK/apt.conf"
export OUT="$WORK/out"
```

### 6.2 Каталоги

```bash
install -d -m 0755 "$ROOT" "$ROOT/dev" "$ROOT/proc" "$ROOT/sys" \
  "$ROOT/var/lib/rpm" "$ROOT/tmp" "$ROOT/var/tmp" \
  "$STATE/lists/partial" "$CACHE/archives/partial" "$OUT"

chmod 1777 "$ROOT/tmp" "$ROOT/var/tmp"
```

### 6.3 Устройства в rootfs

`rpm`-скриптлеты обращаются к `/dev/null` и `/dev/zero`. Пока rootfs не
смонтирован как система, этих узлов нет — создай их заранее:

```bash
for spec in "null 1 3" "zero 1 5" "full 1 7" "random 1 8" "urandom 1 9" "tty 5 0"; do
  read -r name major minor <<< "$spec"
  [ -e "$ROOT/dev/$name" ] || mknod -m 666 "$ROOT/dev/$name" c "$major" "$minor"
done
```

На реальной системе их создаёт init/udev при старте. В архив эти узлы не
попадают (см. раздел 10).

### 6.4 Инициализация rpmdb

```bash
rpm --root "$ROOT" --initdb
rpm --root "$ROOT" -qa    # пусто, без ошибок
```

Если видишь `cannot open Packages database` — каталог `var/lib/rpm` не создан
или создан не там.

### 6.5 Почему нужен aptbox, а не `Dir::Etc` внутрь rootfs

Первая попытка — направить `Dir::Etc` в `$ROOT/etc/apt` — **не работает**:

```
E: Unknown vendor ID 'p11' in line 1 of source list ...
E: Could not open file $ROOT/etc/apt/pkgpriorities - open (2 No such file ...)
```

`apt-rpm` в ALT требует не только `sources.list`, но и `vendors.list.d/*`
и `pkgpriorities`. Копировать их в целевой rootfs нельзя: это сборочная
инфраструктура, в образе ей не место.

Решение — **aptbox**: копия `/etc/apt` хоста, лежащая рядом с rootfs.
`Dir::Etc` указывает на неё, а `RPM::RootDir` — в цель.

```bash
rm -rf "$APTBOX"
mkdir -p "$APTBOX"
cp -a /etc/apt/. "$APTBOX"/

# хостовые репозитории не нужны — свои кладём в sources.list
rm -f "$APTBOX"/sources.list.d/*.list

cat > "$APTBOX/sources.list" <<'EOF'
rpm [p11] http://ftp.altlinux.org/pub/distributions/ALTLinux p11/branch/x86_64 classic
rpm [p11] http://ftp.altlinux.org/pub/distributions/ALTLinux p11/branch/noarch classic
EOF

cat > "$CONF" <<EOF
RPM::RootDir "$ROOT";
Dir::Etc "$APTBOX";
Dir::State "$STATE";
Dir::Cache "$CACHE";
APT::Architecture "x86_64";
APT::Architectures { "x86_64"; "noarch"; };
RPM::Allow-Duplicated { "^gpg-pubkey\$"; };
RPM::Allow-Duplicated-Warning "false";
EOF
```

Проверка изоляции — в выводе не должно быть путей внутрь `$ROOT` для
`Dir::Etc`, и должен быть `RPM::RootDir`:

```bash
apt-config -c "$CONF" dump | grep -E 'Dir::Etc|RPM::RootDir'
```

`RPM::Allow-Duplicated` для `gpg-pubkey` убирает предупреждения: в наборе
ключей ALT несколько пакетов `gpg-pubkey` с одинаковым именем — это норма.

### 6.6 Репозитории

Только `p11`. Смешивать `p11` и `Sisyphus` в одном `sources.list` нельзя:
это разные ветки с несовместимыми зависимостями.

Строки источника — из `apt-repo` на этой машине, ничего не придумывай:

```
rpm [p11] http://ftp.altlinux.org/pub/distributions/ALTLinux p11/branch/x86_64 classic
rpm [p11] http://ftp.altlinux.org/pub/distributions/ALTLinux p11/branch/noarch classic
```

Схема каталогов p11: `<arch>/base/pkglist.classic.xz`, пакеты — в
`<arch>/RPMS.classic/`.

### 6.7 Ключи проверки подписи

В ALT ключи лежат не в `/etc/apt/trusted.gpg.d`, а в бинарном keyring
`/usr/lib/alt-gpgkeys/pubring.gpg`. `rpmkeys --import` его напрямую не
принимает:

```
error: /usr/lib/alt-gpgkeys/pubring.gpg: key 1 not an armored public key.
```

Экспортируй keyring в armored-вид и импортируй:

```bash
gpg --no-default-keyring --keyring /usr/lib/alt-gpgkeys/pubring.gpg \
    --export --armor > "$WORK/keys.asc"

rpmkeys --root "$ROOT" --import "$WORK/keys.asc"
rpm --root "$ROOT" -qa 'gpg-pubkey*' | wc -l
```

Проверенный результат — **427 ключей**.

### 6.8 `/tmp/.private` до первой установки

Триггер пакета `alt-os-release` создаёт приватный каталог в `/tmp` и падает,
если родителя нет:

```
error: %triggerin(alt-os-release-0.3.0-alt1.noarch) scriptlet failed
```

Создай каталоги заранее — это дешевле, чем разбирать установку постфактум:

```bash
install -d -m 0711 "$ROOT/tmp/.private"
install -d -m 0700 -o root -g root "$ROOT/tmp/.private/root"
```

В архив `/tmp` не попадает, поэтому в собранном образе этих каталогов нет —
их создаёт init или менеджер сервисов при старте.

---

## 7. Фаза 3. Seed: минимальная база

### 7.1 Обновление индексов

```bash
apt-get -c "$CONF" update
```

Проверенный вывод: `release` x86_64 и noarch, затем `pkglist` 29.2 МБ и
7.9 МБ — всего 37.2 МБ за несколько секунд.

Типичные ошибки: истёкший `Release`, неверная архитектура, недоступное
зеркало. Проверь `date` в VM и строки `sources.list`.

### 7.2 basesystem

В этом снимке p11 двухфазный seed **не понадобился** — `basesystem`
ставится напрямую:

```bash
apt-get -c "$CONF" install -y basesystem
```

Проверенный результат: **87 пакетов**, включая `setup`, `glibc-core`,
`bash`, `coreutils`, `rootfiles`, `pam*`, брендинг Workstation.

Если скриптлеты падают из-за отсутствия `/bin/sh` в новом root — используй
запасной двухфазный путь: скачать пакеты, распаковать без скриптлетов,
затем доустановить через apt.

```bash
apt-get -c "$CONF" --download-only install -y setup glibc-core

rpm --root "$ROOT" -Uvh --nodeps --noscripts \
  "$CACHE"/archives/setup-*.rpm \
  "$CACHE"/archives/glibc-core-*.rpm
```

### 7.3 Проверка `alt-os-release`

После `basesystem` проверь, что файл появился. Если триггер успел упасть —
переустанови пакет (нужны каталоги из 6.8):

```bash
apt-get -c "$CONF" install -y --reinstall alt-os-release
head -5 "$ROOT/etc/os-release"
```

Ожидаемо: `NAME="ALT"`, `ID=altlinux`, `VERSION="11.5"`.
`RELEASE_TYPE="stable"` подтверждает ветку p11, а не Sisyphus.

### 7.4 interactivesystem

Метапакета `base` в ALT нет. База — `basesystem`, пользовательская база —
`interactivesystem`.

```bash
apt-get -c "$CONF" install -y interactivesystem
```

Проверенный результат: **19 пакетов** (`bash`-утилиты, `less`, `man-db`,
`kbd`, `file`, `passwd`, `which`, `sash`, `time`).

### 7.5 Проверка после seed

```bash
rpm --root "$ROOT" -qa | wc -l
rpm --root "$ROOT" -q basesystem interactivesystem
ls -ld "$ROOT/bin" "$ROOT/usr/bin"
```

`basesystem` в p11 имеет версию `1:sisyphus-alt25` — это **историческое имя
версии**, а не признак Sisyphus. Ветка определяется репозиторием и
`RELEASE_TYPE` в `os-release`.

---

## 8. Фаза 4. Базовая система

Перед установкой сверяй имена:

```bash
apt-cache -c "$CONF" search systemd
apt-cache -c "$CONF" search '^kernel-image-'
apt-cache -c "$CONF" search openssh
```

### 8.1 База без навязанного init

```bash
apt-get -c "$CONF" install -y openssh-server NetworkManager \
  tzdata iproute2 iputils

apt-get -c "$CONF" install -y sudo glibc-locales
```

`systemd` в этот набор **не входит**: страта даёт userspace и пакетную базу,
а PID 1 выбирает AltOS Core. Пакетам ALT нужны библиотеки
`libsystemd.so.0` и `libudev.so.1` (пакеты `libsystemd`, `libudev1`) и
SysV-инфраструктура `/etc/rc.d/init.d`, `service`, `chkconfig`, но не
`systemd` как PID 1. Классификация зависимостей — в разделе 13.1.

Если конкретному пакету действительно нужна утилита systemd без PID 1
(например `systemd-tmpfiles`), ставь `systemd-utils-standalone` точечно.
Main-пакет `systemd` нужен только когда план сознательно выбирает systemd
и его генератор — тогда `/sbin/init` и сервисы рендерит Core, а не адаптер.

В проверенном прогоне с явным `systemd` было 151 пакет на первом шаге и 2 на
втором; после исключения main-пакета набор меняется. Ориентир — manifest и
`rpm -qa`, а не зафиксированное число.

`/sbin/init` в пакетной страте не создаётся. Это ожидаемо: точку входа
ставит `altval -apply-init` из `pid1.link` генератора (раздел 8.7).

### 8.2 Ядро

Доступные в p11: `kernel-image-6.12`, `kernel-image-6.18`,
`kernel-image-for-vm`, `kernel-image-rt`, `kernel-image-talos`.

```bash
apt-cache -c "$CONF" search '^kernel-image-'
```

**Для страты ядро не ставится.** Оно нужно только если ты собираешь
самостоятельную загружаемую систему — тогда ставь `kernel-image-<версия>`
и генерируй initramfs (см. 8.6).

### 8.3 SSH и сеть

```bash
apt-get -c "$CONF" install -y openssh-server NetworkManager
```

ALT держит конфиг SSH в `/etc/openssh/`, а не в `/etc/ssh/` — это норма,
не ошибка. Host-ключи не копируй из VM и не генерируй вручную: при первом
запуске `sshd` создаст их сам.

```bash
ls "$ROOT"/etc/openssh/ssh_host_* 2>/dev/null \
  && echo 'WARN: host keys present' \
  || echo 'host keys: absent'
```

### 8.4 Локаль, hostname, время

```bash
echo 'LANG=ru_RU.UTF-8' > "$ROOT/etc/locale.conf"
echo 'altlinux' > "$ROOT/etc/hostname"
ln -sf /usr/share/zoneinfo/Europe/Moscow "$ROOT/etc/localtime"
```

Пакет локалей в p11 — `glibc-locales` (около 14 МБ, распаковывается в ~234 МБ).
Проверка: `chroot "$ROOT" locale -a | grep -i ru_RU`.

### 8.5 machine-id

Пустой `machine-id` обязателен: иначе все клоны страты получат одинаковый id.

```bash
: > "$ROOT/etc/machine-id"
rm -f "$ROOT/var/lib/dbus/machine-id"
```

### 8.6 fstab и initramfs

Для страты **не нужны**: разметку и загрузку делает базовый слой. Не
создавай `fstab` с UUID сборочного диска — это утечка состояния сборки.

Если всё же собираешь загружаемую систему:

```bash
cat > "$ROOT/etc/fstab" <<'EOF'
UUID=<UUID корневого раздела> / ext4 defaults 0 1
EOF

chroot "$ROOT" mkinitrd --help   # сверь синтаксис, затем сгенерируй
```

### 8.7 PID 1 и сервисы

Пакетный слой сервисы не включает. Для страты это делает Core отдельной
командой поверх готового rootfs:

```bash
alt-pm/validator/altval -apply-init -root "$ROOT" \
  alt-pm/example-etc/configuration-alt.alt
```

Команда читает `boot.pid1.generator` из плана, рендерит файлы сервисов и
симлинки активации и, если в спецификации задан `pid1.link`, создаёт
`/sbin/init`. Пример runit-спецификации —
`alt-pm/example-etc/runit.gen` (раздел 12.5).

Ручной `systemctl enable` для страты не используется: он исполняет код
цели и привязывает userspace к systemd. Если собираешь самостоятельную
загружаемую систему, init выбирается так же — через план и генератор.
Отсутствие `/sbin/init` в только что установленном пакетном rootfs —
норма, а не ошибка. Генератор не устанавливает сам init: бинарник
`runit`/`systemd` должен быть в rootfs (пакет или базовый слой). Иначе
`pid1.link` останется висячим — это осознанное ограничение разделения
слоёв, а не ошибка рендера.

---

## 9. Фаза 5. Проверки rootfs

Все команды раздела запускай **от root**. Без root часть файлов и каталогов
не читается, и проверки дают заниженный или пустой результат: `rpm -Va`
может вывести ноль строк, а `find` теряет setgid-каталоги.

### 9.1 Пакетная база и `rpm -Va`

```bash
rpm --root "$ROOT" -qa | wc -l
rpm --root "$ROOT" -Va | wc -l
rpm --root "$ROOT" -Va | awk '{print $1}' | sort | uniq -c | sort -rn
```

Проверенный результат: 686 пакетов, 932 строки `-Va`, из них:

```
921 S.5....T.
  5 .M....G..
  3 .M.......
  1 missing
  1 SM5....T.
  1 .......T.
```

Это нормальная картина для свежей установки: размер/время/дайджест меняются
после скриптлетов (`mime`, `nsswitch`, `passwdqc`), плюс один реально
отсутствующий файл — `/usr/lib64/gio/modules/giomodule.cache` (генерируется
при первом запуске). Удалённых файлов пакетов быть не должно.

### 9.2 Владельцы файлов

```bash
rpm --root "$ROOT" -qf -- "$(find "$ROOT" -xdev -type f -not -path "$ROOT/proc/*" -not -path "$ROOT/sys/*" | sed "s|^$ROOT||")" 2>/dev/null | grep -c 'not owned'
```

Команда тяжёлая; практичнее точечно проверить `/etc`, `/usr/local`, `/opt`,
`/root` и разобрать найденное.

### 9.3 Привилегии

```bash
find "$ROOT" -xdev \( -perm -4000 -o -perm -2000 \) -printf '%m %p\n' | sort
getcap -r "$ROOT" 2>/dev/null
```

Запускай **от root**. Без root часть каталогов не читается, `find` молча
теряет записи и показывает заниженный список (в проверенном прогоне:
14 вместо 49).

Проверенный результат: **49 записей** — 12 setuid-файлов и 37 setgid-каталогов.

Setuid-файлы:

```
2711 /usr/bin/at           2711 /usr/bin/crontab      2711 /usr/bin/passwd
2711 /usr/bin/wall         2711 /usr/bin/write        2711 /usr/lib/chkpwd/tcb_chkpwd
2711 /usr/libexec/ping/ping
4510 /usr/lib/dbus-1/dbus-daemon-launch-helper
4710 /usr/bin/sudo         4710 /usr/bin/sudoreplay
4711 /usr/bin/mount        4711 /usr/bin/umount
```

Setgid-каталоги:

- 33 каталога `/etc/tcb/<пользователь>` (2710) — схема паролей ALT;
- `/usr/lib/rpm` и `/var/log/journal` (2755);
- `/var/spool/cron` (3730) и `/var/spool/mail` (3771).

Capabilities не выставлены. `getcap` в Live-ISO может отсутствовать — тогда
проверяй `getfattr -m security.capability -d -R "$ROOT"` с хоста.

### 9.4 Симлинки

```bash
find "$ROOT" -xdev -type l -lname '/*' -printf '%p -> %l\n' | wc -l
```

Проверенный результат: 59 абсолютных симлинков. Все разрешаются **внутри**
rootfs. Штатные виды:

- alternatives: `/etc/alternatives/links/|usr|sbin|systemd-sysctl`;
- заглушки systemd: `/dev/null` (`netfs.service`, `single.service`, ...);
- `/bin/true` для `update-alternatives`;
- `/etc/mtab -> /proc/mounts` — рантайм-цель;
- `/usr/bin/ping`, `/usr/bin/ping6` → `/usr/libexec/ping/ping`;
- лицензии в `/usr/share/doc/*` → `/usr/share/license/*`.

Проверка, что ни один не «убегает» наружу: разрешай цель и учитывай, где она
лежит. Относительные цели считаются от каталога самой ссылки, абсолютные — от
`$ROOT`. `/proc`, `/dev`, `/run` и `/sys` — рантайм-монтирования, их пропускаем.

```bash
DANGLING=0
while IFS= read -r link; do
  target="$(readlink "$link")"
  if [[ "$target" == /* ]]; then
    case "$target" in /proc/*|/dev/*|/run/*|/sys/*) continue ;; esac
    resolved="$ROOT$target"
  else
    resolved="$(dirname "$link")/$target"
  fi
  if [[ ! -e "$resolved" ]]; then
    echo "DANGLING: ${link#"$ROOT"} -> $target"
    DANGLING=$((DANGLING + 1))
  fi
done < <(find "$ROOT" -xdev -type l -print)
echo "dangling: $DANGLING"
```

Проверенный результат: `dangling: 0`. Не сравнивай только `readlink` с
абсолютным путём: у большинства ссылок цель относительная, и наивная проверка
даёт сотни ложных срабатываний.

### 9.5 Утечки данных хоста

```bash
grep -rIl -E '/home/|/nix/store|'"$WORK" "$ROOT/etc" || echo 'none in /etc'
ls -l "$ROOT/etc/resolv.conf" "$ROOT/etc/mtab" 2>/dev/null
test ! -s "$ROOT/etc/machine-id" && echo 'machine-id: empty'
test ! -e "$ROOT/root/.ssh/authorized_keys" && echo 'authorized_keys: absent'
```

Проверенный результат: путей сборки и домашних каталогов в `/etc` нет,
`machine-id` пуст, `authorized_keys` и host-ключей нет.

### 9.6 Проверка chroot

```bash
mount --bind /dev  "$ROOT/dev"
mount --bind /proc "$ROOT/proc"
mount --bind /sys  "$ROOT/sys"

chroot "$ROOT" /bin/sh -c '
  rpm -q basesystem openssh-server NetworkManager libsystemd libudev1
  /usr/bin/ldd --version | head -1
  locale -a | grep -i ru_RU | head -3
'

umount -R "$ROOT/dev" "$ROOT/proc" "$ROOT/sys"
findmnt -R "$ROOT"
```

Проверенный результат: `rpm -q` отвечает на все перечисленные пакеты,
glibc 2.38, локаль `ru_RU.utf8` есть. После `umount` под `/mnt/altos` не
остаётся ничего, кроме самого раздела. `systemd` как PID 1 в этом списке
намеренно отсутствует; библиотечные `libsystemd`/`libudev1` проверяются
отдельно.

Не забывай снимать монтирования: `du` по rootfs с примонтированным `/proc`
падает и завышает размер.

### 9.7 Манифест

```bash
rpm --root "$ROOT" -qa --qf '%{NAME} %{EPOCH}:%{VERSION}-%{RELEASE} %{ARCH}\n' \
  | sort > "$OUT/alt.manifest"
wc -l "$OUT/alt.manifest"
```

Проверенный результат: 686 строк, формат стабильный и пригоден для сравнения
между сборками.

---

## 10. Фаза 6. Упаковка

```bash
tar --numeric-owner --xattrs --acls \
  --exclude=./proc/* --exclude=./sys/* --exclude=./dev/* \
  --exclude=./run/* --exclude=./tmp/* \
  -C "$ROOT" -cpf - . | zstd -19 -T0 -o "$OUT/alt-stratum.tar.zst"

sha256sum "$OUT/alt-stratum.tar.zst" > "$OUT/alt-stratum.tar.zst.sha256"
zstd -t "$OUT/alt-stratum.tar.zst"
```

Проверенный результат:

```
96945542 байта (92,5 МиБ)
9a621522d45dcb97aa2debe721e15b561671ea4984030a41ca65128e73f06280
```

`alt-stratum.json` — краткая карточка образа. Поле `init` появляется только
когда Core применил PID 1; пакетный скрипт по умолчанию его не пишет:

```json
{
  "name": "alt",
  "distro": "ALT p11",
  "arch": "x86_64",
  "libc": "glibc",
  "init": "runit",
  "manager": "apt-rpm",
  "packages": 686
}
```

`init` — метаданные выбора плана, а не факт установки пакета `systemd`.
Число 686 в примере относится к прежнему прогону; в новой сборке бери
фактический счётчик `rpm --root "$ROOT" -qa | wc -l`.

Проверка содержимого без распаковки:

```bash
tar --numeric-owner -tvf <(zstd -dc "$OUT/alt-stratum.tar.zst") | head
tar -tf <(zstd -dc "$OUT/alt-stratum.tar.zst") | grep -E '^\./(proc|sys|dev|tmp|run)/' | head
```

Второй вывод должен быть пуст: устройства, `/proc`, `/sys`, `/run` и `/tmp`
в архив не входят.

Перенос наружу:

```bash
scp <пользователь>@<vm>:/mnt/altos/out/alt-stratum.tar.zst* .
sha256sum -c alt-stratum.tar.zst.sha256
```

---

## 11. Фаза 7. Проверка загрузки (необязательно)

Для страты достаточно `chroot`. Если нужна загрузка как отдельной ОС, не
ставь GRUB вручную — передай ядро и initramfs QEMU напрямую:

```bash
qemu-system-x86_64 -enable-kvm -m 4096 -smp 2 \
  -kernel "$ROOT/boot/vmlinuz-<версия>" \
  -initrd "$ROOT/boot/initrd-<версия>.img" \
  -append 'root=/dev/vda rw console=ttyS0' \
  -drive file=alt-root.img,if=virtio,format=raw \
  -nographic
```

`alt-root.img` создаётся из rootfs отдельно (`mkfs.ext4` + копирование).
Это требует пакета ядра и initramfs, которых в страте по умолчанию нет.

---

## 12. Фаза 8. Интеграция в AltOS

Интеграция реализована и проверена в VM. Ниже — что именно лежит в репозитории.

### 12.1 Манифест backend

`alt-pm/backends/apt-rpm/apt-rpm.backend.alt`:

```
{
 backend {
  name = apt-rpm;
  version = '0.1';
  protocol = '1';
  executable = './apt-rpm-adapter';
  operations = [install, inspect, sync];
 };
}
```

### 12.2 Адаптер и инструменты

`alt-pm/backends/apt-rpm/adapter.go` реализует Backend Protocol v1
(`install`, `inspect`, `sync`):

- один JSON-запрос на строку stdin, один JSON-ответ на строку stdout;
- логи только в stderr;
- никакого чтения хостового `/etc/apt`: всё берётся из `tools` запроса;
- проверяются абсолютные пути, архитектура `x86_64`, имена пакетов и схема
  репозитория;
- `repository` — **корень ветки**
  (`http://ftp.altlinux.org/pub/distributions/ALTLinux/p11/branch`); адаптер
  сам дописывает `<arch>` и `noarch` с компонентом `classic`;
- `aptbox` и `apt.conf` создаются в `cache` запроса: `<cache>/aptbox`,
  `<cache>/apt.conf`, `<cache>/state`, `<cache>/archives`;
- ключи берутся из trust bundle `tools/apt-rpm-trust/` (`keys.asc` +
  `SHA256SUMS`), адаптер проверяет хеш и импортирует их в rpmdb цели;
- установка идёт фазами: `basesystem` → `interactivesystem` → остальное;
- после установки проверяется наличие `/etc/os-release`;
- адаптер init-нейтрален: не вызывает `systemctl`, не создаёт `/sbin/init`
  и не настраивает rootfs. `init` в запросе — только метаданные для описания
  страты; `configure` до backend не доходит, его применяет Core.

Инструменты не читаются из хостовой системы. `tools/apt-rpm/bin/{apt-get,rpm}`,
`tools/apt-rpm/lib64/apt/methods/*`, `tools/apt-rpm/lib/rpm/*` — плоский
каталог (без симлинков и hardlink’ов), собранный **внутри ALT** скриптом
`alt-pm/scripts/build-alt-toolroot.sh`:

```bash
sudo env TOOLS_DIR=/opt/altos-executor/tools \
  ./alt-pm/scripts/build-alt-toolroot.sh
```

Скрипт копирует бинарники и методы, собирает замыкание разделяемых библиотек,
копирует `/etc/apt` в `aptbox-template`, экспортирует armored-ключи ALT в
`apt-rpm-trust`, проверяет инварианты executor (`root`-владелец, без симлинков
и hardlink’ов, без group/other-write) и делает smoke-тест `rpm`/`apt-get`.
Адаптер запускает инструменты с `LD_LIBRARY_PATH` и `RPM_CONFIGDIR`,
указывающими на этот каталог.

### 12.3 Точки монтирования и пакет `filesystem`

`staging-run` монтирует `dev`, `proc` и `sys` в приватном mount-namespace.
Пакет `filesystem` владеет каталогами `/proc` и `/sys` и при распаковке делает
`chown`; на procfs/sysfs это `EPERM`. Транзакция `basesystem` теряет
`filesystem`, а следом `glibc-core` не может распаковать
`/lib64/ld-linux-x86-64.so.2`. Все последующие скриптлеты падают с
`exit status 127`, потому что в root нет libc и `/bin/sh`.

Поэтому адаптер перед установкой снимает монтирования `proc` и `sys`
(они принадлежат его приватному namespace), оставляя обычные пустые каталоги.
`dev` остаётся смонтированным: tmpfs поддерживает `chown`, а скриптлетам нужны
`/dev/null` и подобные узлы. Скриптлетам RPM `/proc` и `/sys` не требуются.

### 12.4 Makefile

```make
.PHONY: apt-rpm
apt-rpm:
	cd alt-pm/backends/apt-rpm && $(GO) build -o apt-rpm-adapter adapter.go
```

и включить цель в `build`.

### 12.5 Декларации

`alt-pm/example-etc/stratas.alt` описывает обе страты и менеджеры:

```
{
 stratas.void { manager = xbps; mirrors = ['https://repo-fi.voidlinux.org/current']; abi { os = linux; libc = gnu; }; };
 stratas.altlinux { manager = apt-rpm; mirrors = ['http://ftp.altlinux.org/pub/distributions/ALTLinux/p11/branch']; abi { os = linux; libc = gnu; }; };
 managers.xbps = void;
 managers.apt-rpm = altlinux;
}
```

Обрати внимание: зеркало ALT — **корень ветки**, без `<arch>`/`classic`.
Их дописывает адаптер; так одна и та же декларация работает для `x86_64`
и `noarch`.

`alt-pm/example-etc/configuration-alt.alt` — ALT-пример:

```
{
 imports = [./hardware-conf.alt, ./stratas.alt];
 system.packages = with apt-rpm: [basesystem, interactivesystem,
   openssh-server, NetworkManager, tzdata, iproute2, iputils, sudo,
   glibc-locales];
 general.hostname = lib.mk.force: 'altos';
}
```

`system.packages` — тот же набор, что в `BASE_PACKAGES` скрипта из раздела 15,
поэтому manifest совпадает с ручной сборкой. Совпадение списков проверяет
`alt-pm/tests/mock-integration-apt-rpm.sh`: декларация считается источником
истины, а скрипт не может незаметно разойтись с ней. `systemd` в наборе нет:
страта даёт userspace, а PID 1 выбирается отдельно.

PID 1 задаётся в `alt-pm/example-etc/hardware-conf.alt`:

```
{
 target { arch = x86_64; abi { os = linux; libc = gnu; }; };
 boot.pid1 { type = runit; generator = ./runit.gen; };
 general.hostname = lib.mk.default: 'localhost';
 general.locale = lib.mk.default: 'ru_RU.UTF-8';
 general.timezone = lib.mk.default: 'Europe/Moscow';
}
```

- `boot.pid1.type` — имя init (`runit`, `systemd`, ...); резолвер кладёт его
  в `BuildPlan.Pid1.Type` и в поле `init` запроса как метаданные.
- `boot.pid1.generator` — файл плоской спецификации, из которого Core
  рендерит сервисы и точку входа.
- `boot.pid1.serviceDir` и `boot.pid1.activeDir` необязательны и перекрывают
  каталоги из спецификации.

Спецификация `runit.gen` (формат читает `gen_engine.go`):

```
{
 pid1.type = runit;
 pid1.bin = /sbin/runit;
 pid1.link = /sbin/init;
 flags.service_dir = /etc/sv;
 flags.active_dir = /etc/runit/runsvdir/default;
 flags.log_dir = /var/log/runit;

 service_layout.files = [
  { rel_path = "run"; mode = "0755"; template = '''#!/bin/sh
exec 2>&1
{{.EnvExports}}{{.AfterChecks}}{{.OnceGuard}}exec {{.Exec}}
'''; }
  { rel_path = "log/run"; mode = "0755"; when = "has_log"; template = '''#!/bin/sh
mkdir -p {{.LogDir}}/{{.Name}}
exec chpst -u _logd svlogd -tt {{.LogDir}}/{{.Name}}
'''; }
 ];

 service_layout.symlinks = [
  { from = "{{.ServiceDir}}/{{.Name}}"; to = "{{.ActiveDir}}/{{.Name}}"; when = "enabled"; }
 ];
}
```

`pid1.type` в спецификации должен совпадать с планом: подменить init файлом
генератора нельзя, при расхождении — ошибка. `pid1.bin` и `pid1.link`
обязаны быть абсолютными. `pid1.link` необязателен: без него Core не создаёт
`/sbin/init` и не навязывает точку входа. Сам бинарник init генератор не
устанавливает — он должен прийти из пакетов страты или базового слоя.

`general.hostname`, `general.locale` и `general.timezone` резолвер переносит
в `configure` запроса. Применяет их Core (executor) после успешной установки
(раздел 12.10), а не пакетный адаптер. `general.hostname` в
`configuration-alt.alt` перекрывает значение по умолчанию через
`lib.mk.force`.

Для `systemd` есть `alt-pm/example-etc/generators/systemd.gen`: он задаёт
unit, wants-симлинк и переменные `ServiceType`, `RestartPolicy`,
`AfterUnits`, `Environment`. Это заготовка: полный запуск systemd как PID 1
в этом дереве не проверялся, поэтому не считай systemd проверенной
поддержкой. Матрица — в разделе 13.2.

### 12.6 Политика executor

`/etc/altos-executor/policy.json`:

```json
{
  "request": {
    "protocol": "1",
    "operation": "install",
    "root": "/mnt/altos-stage/root",
    "cache": "/mnt/altos-stage/cache",
    "tools": "/opt/altos-executor/tools",
    "arch": "x86_64",
    "repository": "http://ftp.altlinux.org/pub/distributions/ALTLinux/p11/branch",
    "packages": ["basesystem", "interactivesystem", "openssh-server",
                 "NetworkManager", "tzdata", "iproute2", "iputils", "sudo",
                 "glibc-locales"],
    "init": "runit",
    "configure": {
      "hostname": "altos",
      "locale": "ru_RU.UTF-8",
      "timezone": "Europe/Moscow"
    }
  },
  "runner": "/opt/altos-executor/staging-run",
  "backend": "/opt/altos-executor/apt-rpm-adapter"
}
```

Executor сверяет запрос с политикой **по полям**: `protocol`, `operation`,
`root`, `cache`, `tools`, `arch`, `repository`, `stratum`, `init`,
`configure` и `finalize` должны совпасть точно, а `packages` — быть
подмножеством allowlist. Запрос генерирует `altval`; `configure` он берёт из
`general.hostname`, `general.locale` и `general.timezone`, а `init` — из
`boot.pid1.type`.

`configure` — часть контракта Core: executor применяет настройку rootfs сам
и вырезает блок перед вызовом пакетного backend. `init` — метаданные:
backend получает имя только для описания страты и не устанавливает PID 1.

Политика разрешает ровно одну операцию. Для установки это `install`, для
упаковки уже готового rootfs — `finalize` (отдельный policy-файл или
обновлённое поле `operation`). `Stratum` в запросе — имя каталога публикации,
по умолчанию имя страты из плана (`altlinux`).

### 12.7 Запуск

```bash
make apt-rpm

sudo install -d -m 0755 /mnt/altos-stage/{root,cache} /etc/altos-executor
sudo install -d -m 0755 /opt/altos-executor/tools

# один раз: toolroot, aptbox-template и trust bundle внутри ALT
sudo env TOOLS_DIR=/opt/altos-executor/tools \
  ./alt-pm/scripts/build-alt-toolroot.sh

./alt-pm/validator/altval -backend-request=apt-rpm \
  -root /mnt/altos-stage/root \
  -cache /mnt/altos-stage/cache \
  -tools /opt/altos-executor/tools \
  alt-pm/example-etc/configuration-alt.alt > request.json

sudo install -m 0644 policy.json /etc/altos-executor/policy.json
sudo /opt/altos-executor/alt-executor < request.json
```

Успех — `{"protocol":"1","ok":true}` и установленный userspace в целевом
root. Executor после успешной установки применяет `configure` (hostname,
локаль, время, `machine-id`, SSH-ключи).

PID 1 и сервисы накладываются поверх готового rootfs отдельной командой:

```bash
./alt-pm/validator/altval -apply-init -root /mnt/altos-stage/root \
  alt-pm/example-etc/configuration-alt.alt
```

Команда печатает `{"root": ..., "init": "runit", "services": N}`. Она не
устанавливает пакеты и не вызывает backend: только читает генератор плана и
пишет файлы сервисов, симлинки и (если задан `pid1.link`) `/sbin/init`.
Повторный запуск идемпотентен.

Упаковка готового rootfs выполняется отдельной операцией `finalize`:

```bash
./alt-pm/validator/altval -backend-request=apt-rpm -finalize \
  -output /mnt/altos-stage/out \
  -publish /alt/stratas/altlinux \
  -root /mnt/altos-stage/root \
  -cache /mnt/altos-stage/cache \
  -tools /opt/altos-executor/tools \
  alt-pm/example-etc/configuration-alt.alt > finalize.json

sudo /opt/altos-executor/alt-executor < finalize.json
```

Для этой операции в policy должен стоять `"operation": "finalize"` вместе с
теми же `stratum`, `finalize.output` и `finalize.publish`, что в запросе.
Executor вызывает backend напрямую: `staging-run` не нужен и отверг бы
заполненный root.

### 12.8 Ограничения `staging-run`

`alt-pm/staging/staging-run`:

- требует root и **пустой** целевой root;
- отвергает любые симлинки, специальные файлы, hardlink’и и записи,
  доступные на запись, **до** запуска backend;
- монтирует `dev/proc/sys` в отдельном mount-namespace;
- не является security sandbox.

Следствия для RPM:

- адаптер должен сам создавать структуру каталогов и dev-узлы;
- адаптер снимает монтирования `proc` и `sys` перед установкой (раздел 12.3);
- повторный запуск на частично заполненном root невозможен — только новый
  чистый каталог;
- `/bin -> usr/bin` и подобные симлинки появляются уже после старта backend,
  и это нормально: проверка идёт до установки.

### 12.9 Путь CA-сертификатов

Executor жёстко задаёт окружение:

```
SSL_CA_CERT_FILE=/etc/ssl/certs/ca-certificates.crt
SSL_CA_CERT_PATH=/etc/ssl/certs
```

На ALT этого файла может не быть. Варианты: symlink на реальный бандл в
хосте executor или правка списка путей в `executor/main.go`. Это известное
ограничение, а не ошибка ALT-страты.

### 12.10 Настройка rootfs и PID 1

Настройка разделена на две независимые части:

1. **Конфигурация rootfs** (Core, внутри `install`). После успешной
   установки executor сам пишет `/etc/hostname`, `/etc/locale.conf`,
   ставит `/etc/localtime`, обнуляет `/etc/machine-id`, удаляет
   `/var/lib/dbus/machine-id` и host-ключи sshd. Пакетный backend блок
   `configure` не получает: executor вырезает его перед вызовом адаптера.
2. **PID 1 и сервисы** (Core, отдельная команда `altval -apply-init`).
   Core читает `boot.pid1.generator`, рендерит файлы сервисов и симлинки
   активации, а при наличии `pid1.link` создаёт `/sbin/init`. Пакеты и init
   не связаны: root мог быть собран любым пакетным бэкендом.

Почему `-apply-init` не входит в `install`: `staging-run` требует пустой
root и отвергает уже заполненный (раздел 12.8), а init — не пакетная
транзакция. Команда идемпотентна и запускается поверх готового rootfs
столько раз, сколько нужно.

Пустые поля `configure` отвергаются, а не заменяются дефолтами: дефолты
живут в резолвере (`localhost`, `ru_RU.UTF-8`, `Europe/Moscow`). Неизвестная
зона или отсутствующий каталог генератора — ошибка сборки, а не тихий
пропуск. Расхождение `pid1.type` в плане и спецификации — тоже ошибка.

Упаковка вынесена в `finalize` и работает поверх готового rootfs
(раздел 12.11).

### 12.11 Публикация (операция `finalize`)

Операция `finalize` заменяет шаги 9–11 скрипта раздела 15 и не выполняет
установку повторно. Запрос содержит те же `root`, `cache`, `tools`,
`repository`, `arch`, `init` и `configure` (последний только для точного
совпадения с политикой; finalize его не применяет), плюс:

| Поле | Значение |
|---|---|
| `operation` | `finalize` |
| `stratum` | имя страты, по умолчанию из плана (`altlinux`) |
| `init` | метаданные выбранного PID 1; попадают в описание страты |
| `finalize.output` | каталог для manifest, описания, архива и `sha256` |
| `finalize.publish` | каталог публикации (по умолчанию `<stratasDir>/<stratum>`) |

Что делает адаптер:

1. проверяет, что root уже установлен: непустой `/etc/os-release` и каталог
   `var/lib/rpm`; иначе ошибка без упаковки;
2. снимает manifest через `rpm --root <root> -qa` в формате
   `NAME EPOCH:VERSION-RELEASE ARCH`, сортирует строки;
3. пишет `<stratum>-stratum.json` с distro, arch, libc, init, manager,
   repository, числом пакетов и временем сборки;
4. упаковывает rootfs в `<stratum>-stratum.tar.zst`
   (`tar --numeric-owner --xattrs --acls`, без `proc/sys/dev/run/tmp`),
   проверяет архив через `zstd -t` и считает `sha256`;
5. публикует все четыре файла атомарно: сначала во временный каталог, затем
   заменяет каталог публикации.

Пути `output` и `publish` должны быть абсолютными и нормализованными и не
могут находиться внутри staging root — адаптер и executor проверяют это до
запуска команд. Публикация не трогает rootfs: установка и упаковка разделены.

### 12.12 Повторный запуск и частично заполненный root

Операции намеренно ведут себя по-разному:

| Операция | Какой root нужен | Как запускается | Повторный запуск |
|---|---|---|---|
| `install` | пустой disposable root | через `staging-run` | на частично заполненном root невозможен: runner отвергает непустой/небезопасный root до запуска backend |
| `sync` | пустой disposable root | через `staging-run` | как `install`: только новый чистый каталог |
| `inspect` | уже установленный rootfs | напрямую executor → backend | можно повторять; читает rpmdb (`rpm --root -qa`) |
| `finalize` | уже установленный rootfs (`/etc/os-release`, `var/lib/rpm`) | напрямую executor → backend | можно повторять по готовому rootfs; публикация атомарная |
| `-apply-init` | готовый rootfs | `altval` без backend | можно повторять; файлы и симлинки перезаписываются |

Практический смысл:

- если `install` прервался и root остался частично заполненным, его нельзя
  безопасно «доделать» поверх: нужен новый чистый root и новый запуск `install`;
- кеш (`cache`) можно сохранить — он находится вне rootfs и используется
  повторно;
- после успешного `install` можно отдельно запускать `inspect`, `finalize` и
  `altval -apply-init` на том же rootfs;
- `build-alt-stratum.sh` ведёт себя так же: непустой root отвергается,
  обход только явный (`ALLOW_NONEMPTY=1`).

---

## 13. Ограничения и типичные ошибки

| Симптом | Причина | Решение |
|---|---|---|
| `cannot open Packages database` | rpmdb не создан | `rpm --root "$ROOT" --initdb` |
| `key 1 not an armored public key` | импорт бинарного keyring | `gpg --export --armor`, затем `rpmkeys --import` |
| `Unknown vendor ID 'p11'` | нет `vendors.list.d` (нет aptbox) | `Dir::Etc` на копию `/etc/apt` |
| `could not open ... pkgpriorities` | нет aptbox/pkgpriorities | то же |
| `%triggerin(alt-os-release) scriptlet failed` | нет `/tmp/.private/root` | создать 0711/0700 до установки |
| `%prein/%post ... exit status 127`, `cpio: open` на `/lib64/...` | смонтированы `proc`/`sys`: `filesystem` не может сделать `chown /proc`, `glibc-core` не распаковывается | адаптер снимает `proc`/`sys` перед установкой (12.3) |
| `cpio: chown` на `/proc` | то же | то же |
| `file ... conflicts` | root не пустой | новый чистый каталог |
| `NOKEY` / `signature ... BAD` | ключи не импортированы | `rpmkeys --root ... --import`, сверить p11 |
| `Release file expired` | неверное время/зеркало | проверить `date`, выбрать живое зеркало |
| `зависимости тянут Sisyphus` | смешаны ветки | оставить только p11 |
| `systemctl: not found` | пакетная страта init-нейтральна | это норма: PID 1 выбирает Core через `-apply-init` |
| `/sbin/init` отсутствует | init не входит в пакетный слой | задать `pid1.link` в генераторе или оставить выбор за Core |
| `systemd` не установлен, но нужен `systemd-tmpfiles` | main-пакет не обязателен | поставить `systemd-utils-standalone` точечно |
| `pid1.type` не совпадает | план и спецификация расходятся | привести `*.gen` в соответствие с `boot.pid1.type` |
| пустой `/etc/ssh` | ALT держит конфиг в `/etc/openssh` | это норма |
| `W: multiple versions of "gpg-pubkey"` | дубликаты ключей | `RPM::Allow-Duplicated` |
| `unsafe staging entry` | в root остались симлинки | очистить root до запуска |
| `untrusted path` | путь доступен на запись | `chown root`, `chmod go-w` |
| `request outside administrator policy` | политика не совпала | сверить все поля запроса |
| `executor busy` | параллельный запуск | дождаться завершения |

Отдельно:

- **p11 и Sisyphus несовместимы.** Один rootfs — одна ветка.
- **RPM-MD repodata от Etersoft есть только для Sisyphus.** У p11 —
  APT-pkglist, поэтому `dnf5` для p11 — не готовое решение.
- **`build-void-stratum.sh` — не образец доверия.** В нём static XBPS
  выбирается разбором HTML без проверки хеша/подписи, а manifest жёстко
  пишет `libc=gnu`. Для ALT нужен pinned-хеш и реальный `rpm -qa`.
- **`basesystem-sisyphus-alt25` — не Sisyphus.** Историческое имя версии
  пакета; ветка видна по `RELEASE_TYPE="stable"` и репозиторию.

### 13.1 Классификация зависимостей RPM

Слово «systemd» в зависимостях не означает, что пакету нужен PID 1. Для ALT
p11 зависимости делятся на три класса:

| Класс | Примеры | Что это | Нужен ли PID 1 |
|---|---|---|---|
| Библиотеки | `libsystemd.so.0`, `libudev.so.1` (пакеты `libsystemd`, `libudev1`) | ABI для journal, sd_notify, udev | нет |
| Утилиты и интерфейсы | `systemd-tmpfiles`, `systemd-sysctl`, `systemd-sysusers` (пакет `systemd-utils-standalone`), SysV `/etc/rc.d/init.d`, `service`, `chkconfig` | вспомогательные команды и совместимость | нет |
| Runtime systemd | `/sbin/init`, main-пакет `systemd`, `systemctl` для активации | PID 1 и управление сервисами | да, только если выбран systemd |

Практические правила:

- не удаляй `libsystemd`/`libudev1` «потому что systemd»: от них зависят
  `dbus`, `NetworkManager`, `openssh-server`, `polkit`, `sudo`, `audit`,
  `rsyslog`;
- не ставь main-пакет `systemd` только ради библиотек: для PID 1 он нужен
  лишь выбранному systemd-плану;
- `systemd-utils-standalone` — точечная зависимость, если конкретный пакет
  требует утилиту, но не PID 1;
- SysV-скрипты ALT (`/etc/rc.d/init.d`, `chkconfig`) — слой совместимости
  пакетов, а не выбранный init. Их наличие не делает страту systemd-ной;
- `basesystem` — виртуальный provides от `basesystem-sisyphus-alt25.noarch.rpm`;
  его зависимости PID 1 не тянут.

Ограничения по пакетам, а не по страте целиком: если пакету действительно
нужен systemd как PID 1 (юнит с `Requires=systemd` и runtime-активацией),
это фиксируется отдельно; страта в целом остаётся init-нейтральной.

### 13.2 Матрица совместимости init

| Страта | init | Что проверено | Статус |
|---|---|---|---|
| ALT p11 x86_64/glibc | runit | пакетная установка без systemd, `-apply-init` рендерит `run`, `log/run`, активацию и `/sbin/init`; mock-интеграция проходит. Бинарник runit в seed не входит | рабочий пример рендера |
| ALT p11 x86_64/glibc | systemd | `generators/systemd.gen` формирует unit и wants-симлинк; полный запуск systemd как PID 1 не проверялся | заготовка, не заявлять поддержку |
| Void x86_64/glibc | runit | реальная сборка и запуск страты Void | проверено отдельно |
| другие init | — | генератора и проверки нет | не поддерживается |

«Рабочий пример» означает, что механизм сборки и рендера проверен, а не что
образ уже загружен как полноценная ОС. Загрузка, ядро и initramfs — задача
базового слоя.

---

## 14. Чек-лист

- [ ] VM с ALT p11, сеть и зеркало доступны.
- [ ] Диск сборки — отдельный виртуальный диск, не overlay.
- [ ] `rpmdb` инициализирован, `rpm -qa` работает.
- [ ] dev-узлы (`null`, `zero`, ...) созданы до первой установки.
- [ ] aptbox собран, `Dir::Etc` смотрит в него, `RPM::RootDir` — в цель.
- [ ] `sources.list` — только p11.
- [ ] Ключи экспортированы в armored и импортированы (427).
- [ ] `/tmp/.private/root` создан (0711/0700).
- [ ] `basesystem` и `interactivesystem` установлены.
- [ ] `sshd`, `NetworkManager`, `sudo`, локали и `libsystemd`/`libudev1`
      установлены; main-пакет `systemd` не требуется.
- [ ] Пакетная страта не содержит `/sbin/init` и не вызывает `systemctl`.
- [ ] `machine-id` пуст, host-ключей и `authorized_keys` нет.
- [ ] `rpm -Va` разобран (в прежнем прогоне 932 строки; сверяй с новым seed).
- [ ] Абсолютные симлинки разрешаются внутри root.
- [ ] setuid/setgid совпадает со штатным набором ALT.
- [ ] `chroot` работает, монтирования сняты.
- [ ] `altval -apply-init` создал сервисы и, если задан `pid1.link`,
      `/sbin/init`; тип совпадает с `boot.pid1.type`.
- [ ] `manifest`, `tar.zst`, `sha256` созданы и проверены; поле `init`
      в описании совпадает с планом.

---

## 15. Приложение. Скрипт сборки

Воспроизводимый скрипт лежит в репозитории:

```
alt-pm/scripts/build-alt-stratum.sh
```

Запускать **внутри ALT p11 от root**. Скрипт повторяет шаги разделов 6–10,
сам проверяет предусловия и по умолчанию упаковывает результат.

Что делает:

1. проверяет root, наличие `rpm`, `apt-get`, `gpg`, `tar`, `zstd` и keyring ALT;
2. создаёт каталоги, dev-узлы и rpmdb;
3. собирает aptbox и `apt.conf` с `RPM::RootDir`;
4. экспортирует ключи в armored-вид и импортирует их;
5. создаёт `/tmp/.private/root`;
6. ставит `basesystem`, затем `interactivesystem`, затем базовый набор;
7. настраивает локаль, hostname, время и пустой `machine-id`; PID 1 не
   ставит и сервисы не включает — это работа Core;
8. проверяет `rpm -Va`, симлинки, setuid/setgid, утечки хостовых путей;
9. пишет manifest и `alt-stratum.json` (поле `init` — только если задан
   `INIT`);
10. пакует `tar.zst` и считает sha256.

Переменные (все с дефолтами):

| Переменная | По умолчанию | Назначение |
|---|---|---|
| `WORK_DIR` | `/mnt/altos` | корень сборки на диске VM |
| `STRATUM_NAME` | `alt` | имя rootfs и артефактов |
| `ROOTFS_DIR` | `$WORK_DIR/rootfs/$STRATUM_NAME` | целевой rootfs |
| `APTBOX_DIR` | `$WORK_DIR/aptbox` | копия `/etc/apt` |
| `STATE_DIR` | `$WORK_DIR/aptstate` | состояние APT |
| `CACHE_DIR` | `$WORK_DIR/aptcache` | кеш пакетов |
| `OUT_DIR` | `$WORK_DIR/out` | manifest, архив, sha256 |
| `REPO_BASE` | `http://ftp.altlinux.org/.../ALTLinux` | зеркало |
| `BRANCH` | `p11/branch` | ветка |
| `ARCH` | `x86_64` | архитектура |
| `STRATUM_HOSTNAME` | `altlinux` | `/etc/hostname` |
| `LOCALE` | `ru_RU.UTF-8` | локаль |
| `TIMEZONE` | `Europe/Moscow` | часовой пояс |
| `INIT` | пусто | тип PID 1 для описания; пусто — поле не пишется |
| `ALLOW_NONEMPTY` | `0` | разрешить непустой root |
| `PACK_STRATUM` | `1` | упаковывать архив |
| `ZSTD_LEVEL` | `19` | уровень сжатия |

Пример запуска:

```bash
sudo ./alt-pm/scripts/build-alt-stratum.sh

# другой диск и свой набор путей
sudo env WORK_DIR=/mnt/altos OUT_DIR=/mnt/altos/out \
  ./alt-pm/scripts/build-alt-stratum.sh
```

Повторный запуск на уже заполненном root скрипт отвергает
(`ALLOW_NONEMPTY=1` отключает проверку). В прежнем прогоне с явным `systemd`
чистый root давал 686 пакетов; после исключения main-пакета manifest нужно
собрать и сверить заново. Скрипт не создаёт `/sbin/init` и не вызывает
`systemctl`.

---

## 16. Что дальше

Seed-набор зафиксирован: `configuration-alt.alt` — источник истины, а
совпадение `system.packages` с `BASE_PACKAGES` скрипта из раздела 15
проверяет `alt-pm/tests/mock-integration-apt-rpm.sh`.

Следующая проверка — реальный прогон на ALT p11 с новым init-нейтральным
seed-набором: пересобрать manifest, убедиться, что `systemd` как PID 1 не
установлен, применить `-apply-init` с runit и зафиксировать результат.
Systemd-генератор остаётся заготовкой до отдельного прогона с загрузкой.

Повторный запуск описан в разделе 12.12: `install`/`sync` требуют новый
чистый disposable root, а `inspect`/`finalize`/`-apply-init` работают поверх
уже готового rootfs.

Проверено дополнительно: `inspect` и `sync` прошли через executor в ALT VM.
`inspect` выполнился поверх готового rootfs и вернул 686 записей `rpm -qa`
(включая импортированные ключи); `sync` выполнился в disposable staging-root
через `staging-run`, обновил индексы и завершился `{"ok":true}`.

Оговорка о воспроизводимости: `sha256` архива не совпадает между двумя
сборками — `tar` сохраняет mtime и порядок обхода. Стабильный артефакт для
сверки — manifest (686 имён и версий), а не хеш архива. Совпадение `sha256`
ожидается только при упаковке одного и того же rootfs.
