#!/bin/bash
# Construye la ISO. Corre dentro del contenedor que lanza construir.sh, con el repo en /src.
set -euo pipefail

DEBIAN_VERSION=13.8.0
ISO=debian-$DEBIAN_VERSION-amd64-netinst.iso
BASE=https://cdimage.debian.org/debian-cd/$DEBIAN_VERSION/amd64/iso-cd
AQUI=/src/imagen/chuwi
TRABAJO=/src/dist/imagen-chuwi
SALIDA=/src/dist/picameras-chuwi-debian-$DEBIAN_VERSION.iso

export DEBIAN_FRONTEND=noninteractive
echo "→ Herramientas"
apt-get update -qq
apt-get install -y -qq --no-install-recommends \
  ca-certificates curl gpgv debian-keyring xorriso mtools dosfstools cpio grub-efi-ia32-bin grub-common >/dev/null

mkdir -p "$TRABAJO"
cd "$TRABAJO"

echo "→ Debian $DEBIAN_VERSION: sumas firmadas y comprobadas con la clave de Debian CD"
curl -fsSL --proto '=https' -o SHA256SUMS "$BASE/SHA256SUMS"
curl -fsSL --proto '=https' -o SHA256SUMS.sign "$BASE/SHA256SUMS.sign"
gpgv --keyring /usr/share/keyrings/debian-role-keys.gpg SHA256SUMS.sign SHA256SUMS
if ! grep " $ISO\$" SHA256SUMS | sha256sum -c --status 2>/dev/null; then
  echo "→ Descargando $ISO"
  curl -fSL --proto '=https' -o "$ISO" "$BASE/$ISO"
  grep " $ISO\$" SHA256SUMS | sha256sum -c
fi

echo "→ PiCameras para linux/amd64"
git config --global --add safe.directory /src
VERSION=$(git -C /src describe --tags --always --dirty 2>/dev/null || echo dev)
rm -rf carga && mkdir -p carga/picameras
( cd /src && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath \
    -ldflags="-s -w -X main.version=$VERSION" -o "$TRABAJO/carga/picameras/picameras" ./cmd/picameras )
sh /src/scripts/descargar-go2rtc.sh carga/picameras
cp /src/deploy/picameras.service carga/picameras/
cp "$AQUI"/archivos/* carga/picameras/
chmod 755 carga/picameras/instalar.sh

echo "→ initrd con las respuestas automáticas (preseed.cfg)"
rm -rf initrd-extra && mkdir -p initrd-extra carga/install.amd/picameras
cp "$AQUI/preseed.cfg" initrd-extra/preseed.cfg
xorriso -osirrox on -indev "$ISO" -extract /install.amd/initrd.gz initrd.orig.gz 2>/dev/null
( cd initrd-extra && find . | cpio -o -H newc --quiet | gzip -9 ) > initrd-extra.gz
cat initrd.orig.gz initrd-extra.gz > carga/install.amd/picameras/initrd.gz

echo "→ Arranque UEFI de 64 y de 32 bits"
mkdir -p carga/boot/grub
cp "$AQUI/grub.cfg" carga/boot/grub/grub.cfg
cp -r /usr/lib/grub/i386-efi carga/boot/grub/i386-efi
rm -f carga/boot/grub/i386-efi/*.image carga/boot/grub/i386-efi/*.exec
MODULOS="part_gpt part_msdos iso9660 fat search search_fs_file configfile normal linux all_video gfxterm font"
# Solo lo justo dentro de BOOTIA32.EFI: el resto de módulos los carga del USB (/boot/grub/i386-efi).
grub-mkstandalone -O i386-efi -o bootia32.efi --modules="$MODULOS" --install-modules="$MODULOS" \
  --fonts="" --locales="" --themes="" \
  "boot/grub/grub.cfg=$AQUI/grub-ia32-inicio.cfg"
# El efi.img de Debian va casi lleno y además viaja como partición EFI al final del USB, que es de donde
# arranca el firmware: se rehace más grande, con lo mismo y BOOTIA32.EFI, y se pone en los dos sitios.
xorriso -osirrox on -indev "$ISO" -extract /boot/grub/efi.img efi.orig.img 2>/dev/null
rm -rf efi-dentro && mkdir efi-dentro
mcopy -s -n -i efi.orig.img ::/efi efi-dentro/
rm -f carga/boot/grub/efi.img
mkfs.vfat -C -n DEBIAN-EFI carga/boot/grub/efi.img 16384 >/dev/null
mcopy -s -i carga/boot/grub/efi.img efi-dentro/efi ::/
ls -l bootia32.efi
mcopy -i carga/boot/grub/efi.img bootia32.efi ::/efi/boot/bootia32.efi
mkdir -p carga/EFI/boot
cp bootia32.efi carga/EFI/boot/bootia32.efi

echo "→ ISO"
rm -f "$SALIDA"
xorriso -indev "$ISO" -outdev "$SALIDA" \
  -volid "PICAMERAS_DEBIAN" \
  -map carga/picameras /picameras \
  -map carga/install.amd/picameras /install.amd/picameras \
  -map carga/boot/grub/grub.cfg /boot/grub/grub.cfg \
  -map carga/boot/grub/i386-efi /boot/grub/i386-efi \
  -map carga/boot/grub/efi.img /boot/grub/efi.img \
  -map carga/EFI/boot/bootia32.efi /EFI/boot/bootia32.efi \
  -boot_image any replay \
  -append_partition 2 0xef carga/boot/grub/efi.img 2>&1 | grep -Ev '^xorriso : UPDATE' || true
[ -s "$SALIDA" ]
( cd "$(dirname "$SALIDA")" && sha256sum "$(basename "$SALIDA")" > "$(basename "$SALIDA").sha256" )
echo
echo "Lista: $SALIDA"
cat "$SALIDA.sha256"
