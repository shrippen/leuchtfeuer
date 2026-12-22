# Rust-Crossbuild von librespot: musl, statisch. C-Crosscompiler aus muslcc unter /opt/tc (nicht im PATH, damit
# Build-Skripte den Host-gcc nehmen). ENV je Ziel steht in tools/build-librespot.sh.
#   --build-arg TC=<Tag von muslcc/x86_64> --build-arg TARGET=<Rust-Ziel>
ARG TC=armv7l-linux-musleabihf
FROM muslcc/x86_64:${TC} AS tc
FROM rust:1-bookworm
ARG TARGET=armv7-unknown-linux-musleabihf
RUN apt-get update && apt-get install -y --no-install-recommends cmake clang pkg-config file && rm -rf /var/lib/apt/lists/* \
 && rustup target add ${TARGET}
COPY --from=tc / /opt/tc
