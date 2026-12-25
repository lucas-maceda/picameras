# USB de instalación para tabletas x86 (Chuwi Hi10)

Convierte una tableta Intel de 64 bits, pensada para la Chuwi Hi10 con su Atom x5, en un PiCameras de pared. Queda
Debian 13 sin escritorio, PiCameras como servicio y la pantalla mostrando el mosaico en modo quiosco (cage +
Chromium). **Borra el disco entero de la tableta, con Windows y Android incluidos.**

## Construir el USB

Hace falta Docker. Desde la raíz del repo:

```sh
sh imagen/chuwi/construir.sh
```

Deja `dist/picameras-chuwi-debian-13.8.0.iso` y su `.sha256`. Por el camino:

- descarga Debian 13.8 y comprueba su firma con la clave de Debian CD,
- compila PiCameras para linux/amd64,
- descarga go2rtc comprobando su SHA-256,
- añade arranque para UEFI de 32 bits (`BOOTIA32.EFI`), que es lo que traen muchas tabletas Cherry Trail.

Grábala en un USB con Rufus (modo DD), balenaEtcher o `dd`.

## Instalar

1. Necesitas un **teclado USB** con adaptador OTG y, si puede ser, un adaptador USB a Ethernet (si no, el
   instalador te pide la Wi-Fi). Se descarga Chromium por el camino, así que hace falta internet.
2. En la BIOS (Esc o Supr al encender) desactiva **Secure Boot** y arranca desde el USB (F7 saca el menú de
   arranque).
3. Elige **Instalar PiCameras**. Solo te pregunta:
   - la red Wi-Fi, si no hay cable,
   - el disco (en la Chuwi, el eMMC `mmcblk…`; **no** el USB),
   - la confirmación de que se borra,
   - la contraseña del usuario `gestor`.
4. Al acabar, quita el USB. La tableta arranca y abre el mosaico sola.

## Primer uso

La pantalla abre «Crear tu usuario», que pide el código de configuración. Para verlo, pasa a la consola con
**Ctrl+Alt+F2** (con el teclado), entra como `gestor` y ejecuta:

```sh
sudo picameras-codigo
```

Te enseña también la huella del certificado y las direcciones para abrir PiCameras desde otro equipo
(`https://<ip>:8443`). Con **Ctrl+Alt+F1** vuelves al mosaico.

## Qué queda instalado

| Qué | Dónde |
|---|---|
| PiCameras y go2rtc | `/opt/picameras`, servicio `picameras` (el de `deploy/`), datos en `/var/lib/picameras` |
| Pantalla | usuario `kiosko` sin contraseña ni sudo, entra solo en tty1 y lanza `/usr/local/bin/picameras-kiosko` |
| Giro de pantalla y dirección | `/etc/picameras/kiosko.conf` (`ROTACION=270`; si sale boca abajo, `90`) |
| Huella del certificado para el quiosco | `picameras-huella` la deja en `/run/picameras-huella/spki` |
| Actualizaciones de seguridad | `unattended-upgrades` |

## Seguridad

- **Sin contraseñas por defecto.** La de `gestor` la eliges al instalar. Root no tiene contraseña (se usa sudo)
  y `kiosko` está bloqueado.
- **Sin SSH.** Se administra en la propia tableta. Si lo quieres, `sudo apt install openssh-server`, y mejor
  con claves.
- **El quiosco solo confía en este certificado.** Chromium recibe la huella SPKI del certificado de esta
  instalación (`--ignore-certificate-errors-spki-list`), así que no acepta otro, y de la clave privada no sale
  nada.
- Abierto a la red: PiCameras en el 8443 (lo de siempre) y avahi para que responda a `picameras.local`.

## Probado y sin probar

**Probado en QEMU (25-dic-2026):**

- Instalación completa en UEFI de 64 bits, arranque sin NVRAM desde `\EFI\BOOT`, PiCameras y go2rtc en marcha,
  y el quiosco abriendo la web sin aviso de certificado.
- En UEFI de 32 bits, el USB arranca y el instalador llega al final de GRUB.

**Sin probar en la Chuwi real:**

- El sentido del giro (90 o 270).
- Que el táctil siga al giro en cage.
- El sonido, que no se usa.

## Trampas que ya están resueltas

- **NVRAM:** en el UEFI de 32 bits escribir la entrada de arranque falla («Invalid argument») y tumbaba la
  instalación. Ahora no se escribe: GRUB va a la ruta de respaldo, que el firmware arranca solo.
- **El nombre `admin`:** Debian no deja usarlo, y por eso el usuario es `gestor`.
- **La partición EFI de la ISO de Debian** viaja pegada al final del USB y es de donde arranca el firmware:
  `dentro.sh` la rehace con `BOOTIA32.EFI`.
