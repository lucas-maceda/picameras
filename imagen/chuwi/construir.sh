#!/bin/sh
# Construye el USB de instalación de PiCameras para la Chuwi Hi10 (y otras tabletas x86 de 64 bits):
# Debian 13 con PiCameras como servicio y la pantalla en modo quiosco. Hace falta Docker.
#
#   sh imagen/chuwi/construir.sh
#
# Deja la ISO en dist/. Se graba en un USB con Rufus (modo DD), balenaEtcher o dd.
set -eu
cd "$(dirname "$0")/../.."
# En Git Bash (Windows), Docker necesita la ruta con letra de unidad.
REPO=$(pwd -W 2>/dev/null || pwd)
MSYS_NO_PATHCONV=1 exec docker run --rm -v "$REPO:/src" -w /src golang:1.26-trixie bash /src/imagen/chuwi/dentro.sh
