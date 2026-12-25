#!/bin/sh
# Lo ejecuta el instalador de Debian dentro del sistema nuevo (preseed/late_command), como root.
# Instala PiCameras como servicio y deja la pantalla en modo quiosco con el mosaico.
set -eu
cd "$(dirname "$0")"

# --- PiCameras como servicio, igual que en docs/instalar.md ---
id picameras >/dev/null 2>&1 ||
  useradd --system --home-dir /var/lib/picameras --shell /usr/sbin/nologin picameras
install -d -m 755 /opt/picameras
install -m 755 picameras /opt/picameras/picameras
install -m 755 go2rtc /opt/picameras/go2rtc
install -m 644 picameras.service /etc/systemd/system/picameras.service

# --- La huella pública del certificado, para que el quiosco confíe solo en este ---
install -m 755 picameras-huella /usr/local/sbin/picameras-huella
install -m 644 picameras-huella.service picameras-huella.path /etc/systemd/system/
install -m 755 picameras-codigo /usr/local/sbin/picameras-codigo

# --- Quiosco: usuario sin contraseña que solo puede abrir sesión en la pantalla (tty1) ---
id kiosko >/dev/null 2>&1 || useradd --create-home --shell /bin/bash --comment "Pantalla de PiCameras" kiosko
passwd --lock kiosko >/dev/null
for g in video render input; do getent group "$g" >/dev/null && usermod -aG "$g" kiosko; done
install -m 755 picameras-kiosko /usr/local/bin/picameras-kiosko
install -d -m 755 /etc/picameras
[ -f /etc/picameras/kiosko.conf ] || install -m 644 kiosko.conf /etc/picameras/kiosko.conf
install -m 644 -o kiosko -g kiosko bash_profile /home/kiosko/.bash_profile

install -d -m 755 /etc/systemd/system/getty@tty1.service.d
install -m 644 autologin.conf /etc/systemd/system/getty@tty1.service.d/autologin.conf

# Pista en la consola de texto (Ctrl+Alt+F2) para quien administre la tableta.
cat issue >> /etc/issue

systemctl enable picameras.service picameras-huella.path picameras-huella.service
