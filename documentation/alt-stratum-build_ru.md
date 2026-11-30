# Сборка ALT-страты для AltOS

Практическое руководство: от чистой VM с ALT Linux до rootfs, пригодного
для подключения к конвейеру AltOS.

> **Статус.** В AltOS реализована только Void-страта (XBPS + runit).
> ALT-страта пока не реализована: нет `apt-rpm`-адаптера, нет ALT-манифеста,
> нет `/alt/store`. Этот документ описывает два этапа: ручной bootstrap
> ALT-rootfs (можно выполнить уже сейчас) и интеграцию результата в конвейер
> (разработка).
>
> Команды приведены как проверяемый шаблон. Имена пакетов, опции `apt-rpm`
> и пути к ключам зависят от снимка p11 — сверяй их на своей машине.

---

## 0. Нужна ли виртуалка с ALT Linux

Да, для ручного bootstrap — нужна. Точнее, нужно **окружение ALT с рабочим
`apt-rpm`**, а не обязательно полноценно установленная система.

Три рабочих варианта:

| Вариант | Что нужно | Когда подходит |
|---|---|---|
| VM с установленным ALT p11 | QEMU/KVM + ISO | рекомендуется: стабильно, изолированно, можно проверить загрузку |
| VM с Live ISO ALT p11 | QEMU/KVM + ISO | быстрее: bootstrap идёт в память/диск VM, установка не требуется |
| chroot на реальном ALT-хосте | ALT p11 на железе | если ALT уже стоит; риск задеть хост |

Чего делать **не надо**: пытаться собрать ALT-rootfs напрямую из NixOS или
Debian. `rpm`-скриптлеты, rpmdb и `apt-rpm` рассчитаны на родное окружение;
кросс-bootstrap без ALT-userspace даёт непредсказуемые ошибки.

Важно: **сам ALT-rootfs не обязан быть загружаемым**. Страта — это userspace
с собственной пакетной базой; ядро и загрузку обеспечивает базовый слой AltOS.
Поэтому загрузчик внутри rootfs не нужен, а проверка через `chroot` достаточна.

Практическая рекомендация: собрать rootfs внутри VM, затем вынести его наружу
через `scp`, `virtiofs` или общий каталог 9p.

---

## 1. Общая схема

```
VM ALT p11
  │
  ├─ каталоги + rpmdb                    (rpm --initdb)
  ├─ отдельный apt.conf                  (RPM::RootDir)
  ├─ sources.list p11 + ключи            (только p11, без Sisyphus)
  ├─ seed: setup/glibc-core/basesystem
  ├─ база: systemd, ядро, ssh, сеть
  ├─ настройка: fstab, locale, hostname, machine-id
  ├─ проверки: rpm -Va, симлинки, setuid, capabilities
  └─ упаковка: tar.zst + manifest + sha256
        │
        └─ AltOS: backend apt-rpm → staging-run → rootfs
```

---

## 2. Требования

- 15 ГБ свободного места (rootfs ~1.5–3 ГБ, кеш пакетов, запас).
- 4 ГБ RAM минимум, лучше 8 ГБ.
- root внутри VM.
- Сеть до зеркала ALT.
- Для интеграции: Go, GNU Make, Bash (см. `Makefile` в корне репозитория).

Проверка ресурсов внутри VM:

```bash
df -h /mnt
free -h
nproc
```

---

## 3. Фаза 1. VM и ALT p11

### 3.1 Образ

Возьми актуальный x86_64 ISO p11 с зеркала:

<https://ftp.altlinux.org/pub/distributions/ALTLinux/p11/images/>

Имя файла зависит от снимка (вид `alt-p11.*-x86_64.iso`). Рядом обычно лежит
контрольная сумма — проверь её:

```bash
sha256sum -c <файл>.sha256
```

### 3.2 Создание VM (QEMU/KVM)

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

Альтернатива — `virt-manager`: создать VM, подключить ISO, 40 ГБ диска,
8 ГБ RAM, сеть NAT.

### 3.3 Установка

Установи ALT p11 обычным инсталлятором:

- разметка: минимум `/` (ext4) и swap;
- пользователь: любой, с правом `sudo`/root;
- сеть: DHCP через NAT;
- дополнительные репозитории на этом шаге не нужны.

### 3.4 Проверка окружения

Войди в систему и проверь:

```bash
cat /etc/altlinux-release
apt-get --version
rpm --version
rpm --eval '%{_arch}'
apt-repo
ping -c1 ftp.altlinux.org
```

`apt-repo` покажет реальные строки репозиториев — их и нужно переносить в
целевой rootfs. Ничего не придумывай вручную.

---

## 4. Фаза 2. Подготовка целевого rootfs

Все команды ниже — внутри VM, от root.

### 4.1 Переменные

```bash
export WORK=/mnt/altos
export ROOT="$WORK/rootfs/alt"
export CONF="$WORK/apt-alt.conf"
export CACHE="$WORK/cache"
```

### 4.2 Каталоги

```bash
install -d -m 0755 \
  "$ROOT" \
  "$ROOT/dev" "$ROOT/proc" "$ROOT/sys" \
  "$ROOT/etc/apt/sources.list.d" \
  "$ROOT/var/lib/rpm" \
  "$ROOT/var/lib/apt/lists/partial" \
  "$ROOT/var/cache/apt/archives/partial" \
  "$CACHE"

install -d -m 1777 "$ROOT/tmp" "$ROOT/var/tmp"
```

### 4.3 Инициализация rpmdb

```bash
rpm --root "$ROOT" --initdb
rpm --root "$ROOT" -qa    # должно быть пусто и без ошибок
```

Если видишь `cannot open Packages database` — каталог `var/lib/rpm` не создан
или создан не там.

### 4.4 Отдельный apt.conf

Ключевой момент: пакеты ставятся не в `/` VM, а в `$ROOT`. `apt-rpm`
поддерживает это через `RPM::RootDir` и отдельные `Dir::*`.

```bash
cat > "$CONF" <<EOF
RPM::RootDir   "$ROOT";
Dir::State     "$ROOT/var/lib/apt";
Dir::Cache     "$ROOT/var/cache/apt";
Dir::Etc       "$ROOT/etc/apt";
APT::Architecture "x86_64";
APT::Architectures { "x86_64"; "noarch"; };
APT::Get::AllowUnauthenticated "false";
EOF
```

Проверь, что опция поддерживается в твоей версии:

```bash
apt-config dump | grep -i -E 'rpm|rootdir'
```

### 4.5 Репозитории

Скопируй рабочие строки из `apt-repo` (см. 3.4) в целевой `sources.list`.
Для p11 это обычно:

```bash
cat > "$ROOT/etc/apt/sources.list" <<'EOF'
rpm [p11] http://ftp.altlinux.org/pub/distributions/ALTLinux p11/branch/x86_64 classic
rpm [p11] http://ftp.altlinux.org/pub/distributions/ALTLinux p11/branch/noarch classic
EOF
```

Если зеркало содержит отдельные компоненты обновлений и безопасности —
добавь их, но **только из p11**. Смешивать p11 и Sisyphus в одном
`sources.list` нельзя: это разные ветки с несовместимыми зависимостями.

### 4.6 Ключи проверки подписи

```bash
rpm -qa | grep -i gpgkey        # обычно alt-gpgkeys
rpm -ql alt-gpgkeys | grep -E '\.(gpg|asc)$'
```

Импорт в rpmdb целевого rootfs:

```bash
for k in /etc/apt/trusted.gpg.d/*.gpg; do
  rpmkeys --root "$ROOT" --import "$k"
done
rpm --root "$ROOT" -qa 'gpg-pubkey*'
```

Если путь к ключам другой — используй вывод `rpm -ql alt-gpgkeys`.

---

## 5. Фаза 3. Seed: минимальная база

### 5.1 Обновление индексов

```bash
apt-get -c "$CONF" update
```

Типичные ошибки: истёкший `Release`, неверная архитектура, недоступное
зеркало. Проверь `date` в VM и строки `sources.list`.

### 5.2 Установка setup и glibc-core

Сначала штатный путь:

```bash
apt-get -c "$CONF" install -y setup glibc-core
```

Если скриптлеты падают из-за отсутствия `/bin/sh` внутри нового root —
используй двухфазный seed: скачать пакеты, распаковать без скриптлетов,
затем доустановить через apt.

```bash
apt-get -c "$CONF" --download-only install -y setup glibc-core

rpm --root "$ROOT" -Uvh --nodeps --noscripts \
  "$ROOT"/var/cache/apt/archives/setup-*.rpm \
  "$ROOT"/var/cache/apt/archives/glibc-core-*.rpm
```

### 5.3 basesystem

```bash
apt-get -c "$CONF" install -y basesystem
```

Метапакета `base` в ALT нет. База — `basesystem`, пользовательская база —
`interactivesystem`.

```bash
apt-get -c "$CONF" install -y interactivesystem
```

### 5.4 Проверка после seed

```bash
rpm --root "$ROOT" -qa | wc -l
rpm --root "$ROOT" -q basesystem
ls -l "$ROOT/bin" "$ROOT/usr/bin" | head
```

---

## 6. Фаза 4. Базовая система

Имена пакетов зависят от снимка p11. Перед установкой сверяй:

```bash
apt-cache -c "$CONF" search systemd
apt-cache -c "$CONF" search kernel-image
apt-cache -c "$CONF" search openssh
```

### 6.1 systemd и shell

```bash
apt-get -c "$CONF" install -y systemd bash5 coreutils
```

### 6.2 Ядро

Ядра в ALT версионные: `kernel-image-6.12`, `kernel-image-6.18` и т. п.

```bash
apt-cache -c "$CONF" search '^kernel-image-'
apt-get -c "$CONF" install -y kernel-image-<версия>
```

Для страты ядро не обязательно, но нужно, если планируется проверять
загрузку rootfs как отдельной системы.

### 6.3 SSH и сеть

```bash
apt-get -c "$CONF" install -y openssh-server NetworkManager
```

Ключи хоста не копируй из VM: при первом запуске они должны сгенерироваться
заново.

### 6.4 Пользователи, локаль, время

```bash
chroot "$ROOT" /usr/bin/passwd -d root 2>/dev/null || true
echo 'LANG=ru_RU.UTF-8' > "$ROOT/etc/locale.conf"
echo 'altlinux' > "$ROOT/etc/hostname"
ln -sf /usr/share/zoneinfo/Europe/Moscow "$ROOT/etc/localtime"
```

Пакет с локалями зависит от снимка (`glibc-locales`/`locales`) — проверь
`apt-cache search locale`.

### 6.5 machine-id

В образе страты он должен быть пустым, иначе все клоны получат одинаковый id:

```bash
: > "$ROOT/etc/machine-id"
rm -f "$ROOT/var/lib/dbus/machine-id"
```

### 6.6 fstab

Нужен только для загрузки как отдельной ОС, для страты не обязателен:

```bash
cat > "$ROOT/etc/fstab" <<'EOF'
UUID=<UUID корневого раздела> / ext4 defaults 0 1
EOF
```

### 6.7 initramfs

```bash
chroot "$ROOT" mkinitrd --help    # сверь синтаксис
```

Точный вызов зависит от версии `mkinitrd` в p11. Не копируй команду
наугад: сначала `--help`, затем генерация для установленного ядра.

---

## 7. Фаза 5. Проверки rootfs

### 7.1 Пакетная база

```bash
rpm --root "$ROOT" -qa | wc -l
rpm --root "$ROOT" -Va
rpm --root "$ROOT" -qa --qf '%{NAME} %{VERSION}-%{RELEASE} %{ARCH}\n' | sort > "$WORK/alt.manifest"
```

`-Va` может «шуметь» на конфигурационных файлах — это нормально, но
отсутствующие файлы пакетов нужно разобрать.

### 7.2 Владельцы файлов

```bash
# файлы, не принадлежащие ни одному пакету (кроме законных каталогов)
rpm --root "$ROOT" -qf $(find "$ROOT" -xdev -type f | sed "s|^$ROOT||") 2>/dev/null | grep 'not owned'
```

Проще — точечно проверить подозрительные места: `/etc`, `/usr/local`,
`/opt`, `/root`.

### 7.3 Привилегии

```bash
find "$ROOT" -xdev \( -perm -4000 -o -perm -2000 \) -printf '%m %p\n'
getcap -r "$ROOT" 2>/dev/null
```

Сверь список с ожидаемым для выбранного набора пакетов.

### 7.4 Симлинки

```bash
find "$ROOT" -xdev -type l -lname '/*' -printf '%p -> %l\n'
```

Каждый абсолютный симлинк должен разрешаться **внутри** rootfs.

### 7.5 Утечки данных хоста

```bash
grep -rIl -E '/home/|/nix/store|'"$WORK" "$ROOT/etc" || true
ls -l "$ROOT/etc/resolv.conf" "$ROOT/etc/mtab" 2>/dev/null
test ! -s "$ROOT/etc/machine-id" && echo 'machine-id пуст'
test ! -e "$ROOT/root/.ssh/authorized_keys" && echo 'authorized_keys нет'
```

В rootfs не должно быть host-ключей SSH, `authorized_keys`, `machine-id`,
`/etc/mtab` и путей сборки.

### 7.6 Проверка chroot

```bash
mount --bind /dev  "$ROOT/dev"
mount --bind /proc "$ROOT/proc"
mount --bind /sys  "$ROOT/sys"

chroot "$ROOT" /bin/bash -lc '
  rpm -q basesystem
  /usr/bin/ldd --version | head -1
  ls /usr/lib/systemd/systemd
'

umount -R "$ROOT/dev" "$ROOT/proc" "$ROOT/sys"
```

---

## 8. Фаза 6. Упаковка

```bash
mkdir -p "$WORK/out"

tar --numeric-owner --xattrs --acls -C "$ROOT" -cpf - . \
  | zstd -19 -T0 -o "$WORK/out/alt-stratum.tar.zst"

sha256sum "$WORK/out/alt-stratum.tar.zst" \
  > "$WORK/out/alt-stratum.tar.zst.sha256"

cp "$WORK/alt.manifest" "$WORK/out/alt.manifest"
```

Проверка архива:

```bash
zstd -t "$WORK/out/alt-stratum.tar.zst"
tar --numeric-owner -tvf <(zstd -dc "$WORK/out/alt-stratum.tar.zst") | head
```

---

## 9. Фаза 7. Проверка загрузки (необязательно)

Для страты достаточно `chroot`. Если всё же нужна загрузка как отдельной ОС,
самый короткий путь — не ставить GRUB вручную, а передать ядро и initramfs
QEMU напрямую:

```bash
qemu-system-x86_64 -enable-kvm -m 4096 -smp 2 \
  -kernel "$ROOT/boot/vmlinuz-<версия>" \
  -initrd "$ROOT/boot/initrd-<версия>.img" \
  -append 'root=/dev/vda rw console=ttyS0' \
  -drive file=alt-root.img,if=virtio,format=raw \
  -nographic
```

Образ `alt-root.img` создаётся из rootfs отдельно (`mkfs.ext4` + копирование).
Полноценный загрузчик и разметка — задача уровня дистрибутива, а не страты.

---

## 10. Фаза 8. Интеграция в AltOS

Это разработка. Ниже — минимальный набор изменений.

### 10.1 Манифест backend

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

Дефис в идентификаторе парсер `.alt` допускает.

### 10.2 Адаптер

`alt-pm/backends/apt-rpm/adapter.go` — по образцу
`alt-pm/backends/xbps/adapter.go`:

- один JSON-запрос на строку stdin, один JSON-ответ на строку stdout;
- поля: `protocol`, `operation`, `root`, `cache`, `tools`, `arch`,
  `repository`, `packages`;
- логи только в stderr;
- никакого чтения хостового `/etc/apt`;
- репозиторий — только из запроса, после проверки схемы и отсутствия
  подстановок;
- `apt-get` запускается с сгенерированным `apt.conf` внутри `tools`
  и с `RPM::RootDir = root`;
- ключи — из доверенного bundle в `tools`, как `xbps-trust`.

Скелет:

```go
type Request struct {
	Protocol   string   `json:"protocol"`
	Operation  string   `json:"operation"`
	Root       string   `json:"root"`
	Cache      string   `json:"cache"`
	Tools      string   `json:"tools"`
	Arch       string   `json:"arch"`
	Repository string   `json:"repository"`
	Packages   []string `json:"packages"`
}

type Response struct {
	Protocol string `json:"protocol"`
	OK       bool   `json:"ok"`
	Output   string `json:"output,omitempty"`
	Error    string `json:"error,omitempty"`
}
```

Ответ при успехе:

```json
{"protocol":"1","ok":true}
```

### 10.3 Makefile

В корневой `Makefile` добавить цель по аналогии с `xbps`:

```make
.PHONY: apt-rpm
apt-rpm:
	cd alt-pm/backends/apt-rpm && $(GO) build -o apt-rpm-adapter adapter.go
```

и включить её в `build`.

### 10.4 Декларации

`alt-pm/example-etc/stratas.alt`:

```
{
 stratas.altlinux {
  manager = apt-rpm;
  mirrors = ['http://ftp.altlinux.org/pub/distributions/ALTLinux'];
  abi { os = linux; libc = gnu; };
 };
 managers.apt-rpm = altlinux;
}
```

`alt-pm/example-etc/hardware-conf.alt`:

```
{
 target { arch = x86_64; abi { os = linux; libc = gnu; }; };
 boot.kernel { variant = <версия из p11>; initrdModules = [nvme ahci btrfs]; };
 boot.pid1 {
  type = systemd;
  bin = /lib/systemd/systemd;
  generator = ./generators/systemd.gen;
 };
 general.hostname = lib.mk.default: 'localhost';
}
```

Для `systemd` нужен `generators/systemd.gen`. В `gen_engine.go` тип
`systemd` уже поддержан, но готового генератора в `example-etc` нет.

### 10.5 Политика executor

`/etc/altos-executor/policy.json`:

```json
{
  "request": {
    "protocol": "1",
    "operation": "install",
    "root": "/mnt/altos-stage6/root",
    "cache": "/mnt/altos-stage6/cache",
    "tools": "/opt/altos-executor/tools",
    "arch": "x86_64",
    "repository": "http://ftp.altlinux.org/pub/distributions/ALTLinux",
    "packages": ["basesystem", "interactivesystem", "systemd", "openssh-server"]
  },
  "runner": "/opt/altos-executor/staging-run",
  "backend": "/opt/altos-executor/apt-rpm-adapter"
}
```

Executor сверяет запрос с политикой **по полям**: `protocol`, `operation`,
`root`, `cache`, `tools`, `arch`, `repository` должны совпасть точно, а
`packages` — быть подмножеством allowlist.

### 10.6 Запуск

```bash
make

sudo install -d -m 0755 /mnt/altos-stage6/{root,cache} /etc/altos-executor
sudo install -d -m 0755 /opt/altos-executor/tools

./alt-pm/validator/altval -backend-request=apt-rpm \
  -root /mnt/altos-stage6/root \
  -cache /mnt/altos-stage6/cache \
  -tools /opt/altos-executor/tools \
  alt-pm/example-etc/configuration.alt > request.json

sudo install -m 0644 policy.json /etc/altos-executor/policy.json
sudo /opt/altos-executor/alt-executor < request.json
```

### 10.7 Ограничения `staging-run`

`alt-pm/staging/staging-run`:

- требует root и **пустой** целевой root;
- отвергает любые симлинки, специальные файлы, hardlink’и и записи,
  доступные на запись, **до** запуска backend;
- монтирует `dev/proc/sys` в отдельном mount-namespace;
- не является security sandbox.

Следствия для RPM:

- адаптер должен сам создавать структуру каталогов;
- повторный запуск на частично заполненном root невозможен — только новый
  чистый каталог;
- `/bin -> usr/bin` и подобные симлинки появятся уже после старта backend.

### 10.8 Путь CA-сертификатов

Executor жёстко задаёт окружение:

```
SSL_CA_CERT_FILE=/etc/ssl/certs/ca-certificates.crt
SSL_CA_CERT_PATH=/etc/ssl/certs
```

На ALT этого файла может не быть. Варианты: создать symlink на реальный
бандл в хосте executor или изменить список путей в `executor/main.go`.
Это известное ограничение, а не ошибка ALT-страты.

---

## 11. Ограничения и типичные ошибки

| Симптом | Причина | Решение |
|---|---|---|
| `cannot open Packages database` | rpmdb не создан | `rpm --root "$ROOT" --initdb` |
| `scriptlet failed` на seed | в root нет `/bin/sh` | двухфазный seed с `--noscripts`, затем apt |
| `file ... conflicts` | root не пустой | новый чистый каталог |
| `NOKEY` / `signature ... BAD` | ключи не импортированы | `rpmkeys --root ... --import`, сверить p11 |
| `Release file expired` | неверное время/зеркало | проверить `date`, выбрать живое зеркало |
| зависимости тянут Sisyphus | смешаны ветки | оставить только p11 |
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
- **Конвейер не завершает сборку.** Нет `reconfigure`, включения сервисов,
  manifest, архива и публикации в `/alt/stratas` — это делается отдельно.

---

## 12. Чек-лист

- [ ] VM с ALT p11, сеть и зеркало доступны.
- [ ] `rpmdb` инициализирован, `rpm -qa` работает.
- [ ] `apt.conf` с `RPM::RootDir` проверен.
- [ ] `sources.list` — только p11.
- [ ] Ключи импортированы, `gpg-pubkey*` виден.
- [ ] `basesystem` установлен.
- [ ] `systemd`, ядро, ssh, сеть установлены (если нужны).
- [ ] `machine-id` пуст, host-ключей и `authorized_keys` нет.
- [ ] `rpm -Va` разобран.
- [ ] Симлинки разрешаются внутри root.
- [ ] `tar.zst` + `manifest` + `sha256` созданы и проверены.
- [ ] Для интеграции: манифест backend, адаптер, Makefile, декларации,
      policy.
- [ ] `staging-run` получает пустой root.

---

## 13. Приложение. Сводный скрипт

Шаблон, а не готовый продукт: имена пакетов и опции проверяй на своей
машине. Запускать внутри ALT p11 от root.

```bash
#!/usr/bin/env bash
set -euxo pipefail

WORK=${WORK:-/mnt/altos}
ROOT="$WORK/rootfs/alt"
CONF="$WORK/apt-alt.conf"
CACHE="$WORK/cache"
OUT="$WORK/out"

# 1. каталоги
install -d -m 0755 "$ROOT"/{dev,proc,sys,etc/apt/sources.list.d,var/lib/rpm} \
  "$ROOT"/var/lib/apt/lists/partial \
  "$ROOT"/var/cache/apt/archives/partial \
  "$CACHE" "$OUT"
install -d -m 1777 "$ROOT/tmp" "$ROOT/var/tmp"

# 2. rpmdb
rpm --root "$ROOT" --initdb

# 3. apt.conf
cat > "$CONF" <<EOF
RPM::RootDir   "$ROOT";
Dir::State     "$ROOT/var/lib/apt";
Dir::Cache     "$ROOT/var/cache/apt";
Dir::Etc       "$ROOT/etc/apt";
APT::Architecture "x86_64";
APT::Architectures { "x86_64"; "noarch"; };
APT::Get::AllowUnauthenticated "false";
EOF

# 4. репозитории (сверь с apt-repo на этой машине)
cat > "$ROOT/etc/apt/sources.list" <<'EOF'
rpm [p11] http://ftp.altlinux.org/pub/distributions/ALTLinux p11/branch/x86_64 classic
rpm [p11] http://ftp.altlinux.org/pub/distributions/ALTLinux p11/branch/noarch classic
EOF

# 5. ключи
for k in /etc/apt/trusted.gpg.d/*.gpg; do
  rpmkeys --root "$ROOT" --import "$k"
done

# 6. seed
apt-get -c "$CONF" update
if ! apt-get -c "$CONF" install -y setup glibc-core; then
  apt-get -c "$CONF" --download-only install -y setup glibc-core
  rpm --root "$ROOT" -Uvh --nodeps --noscripts \
    "$ROOT"/var/cache/apt/archives/setup-*.rpm \
    "$ROOT"/var/cache/apt/archives/glibc-core-*.rpm
fi
apt-get -c "$CONF" install -y basesystem

# 7. база (имена сверь через apt-cache search)
apt-get -c "$CONF" install -y systemd bash5 coreutils
apt-get -c "$CONF" install -y openssh-server NetworkManager

# 8. настройка
echo 'LANG=ru_RU.UTF-8' > "$ROOT/etc/locale.conf"
echo 'altlinux' > "$ROOT/etc/hostname"
: > "$ROOT/etc/machine-id"

# 9. проверки
rpm --root "$ROOT" -qa | wc -l
rpm --root "$ROOT" -Va || true
find "$ROOT" -xdev -type l -lname '/*' -printf '%p -> %l\n'
find "$ROOT" -xdev \( -perm -4000 -o -perm -2000 \) -printf '%m %p\n'
getcap -r "$ROOT" 2>/dev/null || true
rpm --root "$ROOT" -qa --qf '%{NAME} %{VERSION}-%{RELEASE} %{ARCH}\n' \
  | sort > "$OUT/alt.manifest"

# 10. упаковка
tar --numeric-owner --xattrs --acls -C "$ROOT" -cpf - . \
  | zstd -19 -T0 -o "$OUT/alt-stratum.tar.zst"
sha256sum "$OUT/alt-stratum.tar.zst" > "$OUT/alt-stratum.tar.zst.sha256"
```

---

## 14. Что дальше

1. Пройти фазы 1–8 вручную и зафиксировать точный список пакетов.
2. Оформить `apt-rpm-adapter` и `systemd.gen`.
3. Прогнать `staging-run` на чистом root.
4. Добавить проверки манифеста и публикацию в `/alt/stratas` — сейчас этого
   в конвейере нет.
