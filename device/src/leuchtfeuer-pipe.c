/* ALSA-Ausgabe in eine Pipe, im Takt der Uhr statt einer Soundkarte.
 *
 * Leitet dieser Lautsprecher eine Gruppe, spielt jede Quelle hierüber statt auf die Soundkarte; der Snapserver liest die
 * Pipes und verteilt den Ton. Für die Programme sieht das PCM aus wie eine Karte mit 48 kHz: Position und Verzögerung
 * folgen CLOCK_MONOTONIC. "type file" auf "type null" ginge nicht: Dort läuft die Zeit so schnell, wie geschrieben
 * wird, und Empfänger, die sich nach der Karte richten (AirPlay, Sendspin), geraten aus dem Takt.
 *
 * Wartet nie: Liest niemand oder ist die Pipe voll, geht der Ton verloren, das Programm spielt weiter.
 *
 *   pcm.x { type leuchtfeuer_pipe  path "/run/leuchtfeuer-group-radio" }
 *
 * Übersetzt ohne libasound (alsa-ioplug.h); die Funktionen bringt das Programm mit, das das Plugin lädt.
 */
#define _GNU_SOURCE
#include <errno.h>
#include <fcntl.h>
#include <pthread.h>
#include <signal.h>
#include <stdint.h>
#include <stdlib.h>
#include <string.h>
#include <sys/timerfd.h>
#include <time.h>
#include <unistd.h>

#include "alsa-ioplug.h"

enum { RATE = 48000, CHANNELS = 2, FRAME_BYTES = 4 };
enum { PERIOD_MIN = 1024, PERIOD_MAX = 16384, BUFFER_MAX = 32768 }; /* Bytes; eine Pipe fasst 65536 */
#define NSEC_PER_SEC 1000000000LL

typedef struct {
    snd_pcm_ioplug_t io;
    char *path;
    int fd;              /* Pipe, -1 = niemand liest */
    int64_t started;     /* Startzeit in ns, 0 = steht */
    snd_pcm_uframes_t written; /* Frames seit prepare */
} lf_pipe;

static int64_t now_ns(void) {
    struct timespec t;

    clock_gettime(CLOCK_MONOTONIC, &t);
    return t.tv_sec * NSEC_PER_SEC + t.tv_nsec;
}

/* Frames, die eine Karte seit dem Start gespielt hätte */
static snd_pcm_uframes_t played(const lf_pipe *p) {
    if (p->started == 0) {
        return 0;
    }
    return (now_ns() - p->started) * RATE / NSEC_PER_SEC;
}

/* weckt wartende Programme einmal je Periode */
static int set_timer(lf_pipe *p, int64_t interval) {
    struct itimerspec its = {{interval / NSEC_PER_SEC, interval % NSEC_PER_SEC}, {0, interval ? 1 : 0}};

    return timerfd_settime(p->io.poll_fd, 0, &its, NULL) < 0 ? -errno : 0;
}

static int lf_start(snd_pcm_ioplug_t *io) {
    lf_pipe *p = io->private_data;

    if (p->written == 0) {
        return -EPIPE; /* wie eine Karte: ohne Daten kein Start (snapclient versucht es) */
    }
    p->started = now_ns();
    return 0;
}

static int lf_stop(snd_pcm_ioplug_t *io) {
    lf_pipe *p = io->private_data;

    p->started = 0;
    return set_timer(p, 0);
}

static int lf_prepare(snd_pcm_ioplug_t *io) {
    lf_pipe *p = io->private_data;

    p->started = 0;
    p->written = 0;
    return set_timer(p, (int64_t)io->period_size * NSEC_PER_SEC / RATE);
}

static snd_pcm_sframes_t lf_pointer(snd_pcm_ioplug_t *io) {
    lf_pipe *p = io->private_data;
    snd_pcm_uframes_t pos = played(p);

    if (pos > p->written) {
        return -EPIPE; /* Programm liefert zu langsam */
    }
    return pos % io->buffer_size;
}

/* spielt den Rest zu Ende: höchstens ein Puffer */
static int lf_drain(snd_pcm_ioplug_t *io) {
    lf_pipe *p = io->private_data;
    snd_pcm_uframes_t pos = played(p);

    if (p->started != 0 && pos < p->written) {
        int64_t rest = (int64_t)(p->written - pos) * NSEC_PER_SEC / RATE;
        struct timespec t = {rest / NSEC_PER_SEC, rest % NSEC_PER_SEC};
        nanosleep(&t, NULL);
    }
    return 0;
}

/* write, ohne dass ein verschwundener Leser das Programm mit SIGPIPE beendet */
static ssize_t write_quiet(int fd, const void *buf, size_t n) {
    const struct timespec none = {0, 0};
    sigset_t pipe_set, before;
    ssize_t r;
    int e;

    sigemptyset(&pipe_set);
    sigaddset(&pipe_set, SIGPIPE);
    pthread_sigmask(SIG_BLOCK, &pipe_set, &before);
    r = write(fd, buf, n);
    e = errno;
    if (r < 0 && e == EPIPE && !sigismember(&before, SIGPIPE)) {
        while (sigtimedwait(&pipe_set, NULL, &none) < 0 && errno == EINTR) {
        }
    }
    pthread_sigmask(SIG_SETMASK, &before, NULL);
    errno = e;
    return r;
}

static snd_pcm_sframes_t lf_transfer(snd_pcm_ioplug_t *io, const snd_pcm_channel_area_t *areas, snd_pcm_uframes_t offset,
                                     snd_pcm_uframes_t size) {
    lf_pipe *p = io->private_data;
    const char *buf = (const char *)areas->addr + (areas->first + areas->step * offset) / 8;

    if (p->fd < 0) {
        p->fd = open(p->path, O_WRONLY | O_NONBLOCK | O_CLOEXEC);
    }
    /* Teilweise geschrieben heißt: Pipe voll. Sie fasst ganze Seiten, es bleiben also immer ganze Frames. */
    if (p->fd >= 0 && write_quiet(p->fd, buf, size * FRAME_BYTES) < 0 && errno != EAGAIN) {
        close(p->fd);
        p->fd = -1;
    }
    p->written += size;
    return size;
}

static int lf_revents(snd_pcm_ioplug_t *io, struct pollfd *pfd, unsigned int n, unsigned short *revents) {
    uint64_t ticks;

    (void)n;
    *revents = 0;
    if (pfd[0].revents & POLLIN) {
        if (read(io->poll_fd, &ticks, sizeof ticks) < 0 && errno != EAGAIN) {
            return -errno;
        }
        *revents = POLLOUT;
    }
    return 0;
}

static int lf_close(snd_pcm_ioplug_t *io) {
    lf_pipe *p = io->private_data;

    if (p->fd >= 0) {
        close(p->fd);
    }
    close(io->poll_fd);
    free(p->path);
    free(p);
    return 0;
}

static const snd_pcm_ioplug_callback_t callbacks = {
    .start = lf_start,
    .stop = lf_stop,
    .pointer = lf_pointer,
    .transfer = lf_transfer,
    .prepare = lf_prepare,
    .drain = lf_drain,
    .poll_revents = lf_revents,
    .close = lf_close,
};

static int constrain(snd_pcm_ioplug_t *io) {
    static const unsigned int access[] = {SND_PCM_ACCESS_RW_INTERLEAVED};
    static const unsigned int format[] = {SND_PCM_FORMAT_S16_LE};
    int err = snd_pcm_ioplug_set_param_list(io, SND_PCM_IOPLUG_HW_ACCESS, 1, access);

    if (err >= 0) {
        err = snd_pcm_ioplug_set_param_list(io, SND_PCM_IOPLUG_HW_FORMAT, 1, format);
    }
    if (err >= 0) {
        err = snd_pcm_ioplug_set_param_minmax(io, SND_PCM_IOPLUG_HW_CHANNELS, CHANNELS, CHANNELS);
    }
    if (err >= 0) {
        err = snd_pcm_ioplug_set_param_minmax(io, SND_PCM_IOPLUG_HW_RATE, RATE, RATE);
    }
    if (err >= 0) {
        err = snd_pcm_ioplug_set_param_minmax(io, SND_PCM_IOPLUG_HW_PERIOD_BYTES, PERIOD_MIN, PERIOD_MAX);
    }
    if (err >= 0) {
        err = snd_pcm_ioplug_set_param_minmax(io, SND_PCM_IOPLUG_HW_BUFFER_BYTES, 2 * PERIOD_MIN, BUFFER_MAX);
    }
    return err;
}

static int read_path(snd_config_t *conf, const char **path) {
    snd_config_iterator_t i, next;

    snd_config_for_each(i, next, conf) {
        snd_config_t *n = snd_config_iterator_entry(i);
        const char *id;

        if (snd_config_get_id(n, &id) < 0 || strcmp(id, "comment") == 0 || strcmp(id, "type") == 0 || strcmp(id, "hint") == 0) {
            continue;
        }
        if (strcmp(id, "path") != 0) {
            return -EINVAL;
        }
        if (snd_config_get_string(n, path) < 0) {
            return -EINVAL;
        }
    }
    return *path ? 0 : -EINVAL;
}

SND_PCM_PLUGIN_DEFINE_FUNC(leuchtfeuer_pipe) {
    const char *path = NULL;
    lf_pipe *p;
    int err = read_path(conf, &path);

    (void)root;
    if (err < 0) {
        return err;
    }
    if (stream != SND_PCM_STREAM_PLAYBACK) {
        return -EINVAL;
    }
    p = calloc(1, sizeof *p);
    if (!p) {
        return -ENOMEM;
    }
    p->path = strdup(path);
    p->fd = -1;
    p->io.version = SND_PCM_IOPLUG_VERSION;
    p->io.name = "Leuchtfeuer Gruppe";
    p->io.callback = &callbacks;
    p->io.private_data = p;
    p->io.poll_fd = timerfd_create(CLOCK_MONOTONIC, TFD_NONBLOCK | TFD_CLOEXEC);
    p->io.poll_events = POLLIN;
    if (!p->path || p->io.poll_fd < 0) {
        err = -ENOMEM;
        goto fail;
    }

    err = snd_pcm_ioplug_create(&p->io, name, stream, mode);
    if (err < 0) {
        goto fail;
    }
    err = constrain(&p->io);
    if (err < 0) {
        snd_pcm_ioplug_delete(&p->io); /* ruft lf_close */
        return err;
    }
    *pcmp = p->io.pcm;
    return 0;

fail:
    if (p->io.poll_fd >= 0) {
        close(p->io.poll_fd);
    }
    free(p->path);
    free(p);
    return err;
}

SND_PCM_PLUGIN_SYMBOL(leuchtfeuer_pipe);
