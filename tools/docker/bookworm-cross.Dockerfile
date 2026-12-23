# Crossbau für Debian und Raspberry Pi OS ab 12 (bookworm, glibc 2.36): Compiler und Bibliotheken für ARCH
# (Debian-Name: amd64, arm64, armhf). Genutzt von tools/make-airplay2-module.sh.
FROM debian:bookworm
ARG ARCH
RUN dpkg --add-architecture "$ARCH" && apt-get update \
 && apt-get install -y --no-install-recommends "crossbuild-essential-$ARCH" autoconf automake libtool pkg-config nasm \
    git ca-certificates file xxd xz-utils libplist-utils \
    "libasound2-dev:$ARCH" "libavahi-client-dev:$ARCH" "libsodium-dev:$ARCH" "libgcrypt20-dev:$ARCH" \
    "libssl-dev:$ARCH" "libpopt-dev:$ARCH" "libconfig-dev:$ARCH" "uuid-dev:$ARCH" \
 && rm -rf /var/lib/apt/lists/*
