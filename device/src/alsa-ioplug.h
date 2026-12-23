/* Minimale ALSA-Schnittstelle für Ausgabe-Plugins (nur was leuchtfeuer-pipe.c braucht; ABI wie alsa/pcm_ioplug.h,
 * Version 1.0.0). So braucht der Bau keine ALSA-Header, und das Plugin läuft mit jeder alsa-lib. */
#ifndef LEUCHTFEUER_ALSA_IOPLUG_H
#define LEUCHTFEUER_ALSA_IOPLUG_H

#include <poll.h>

typedef struct _snd_pcm snd_pcm_t;
typedef struct _snd_config snd_config_t;
typedef struct _snd_config_iterator *snd_config_iterator_t;
typedef unsigned long snd_pcm_uframes_t;
typedef long snd_pcm_sframes_t;

enum { SND_PCM_STREAM_PLAYBACK = 0 };
enum { SND_PCM_ACCESS_RW_INTERLEAVED = 3 };
enum { SND_PCM_FORMAT_S16_LE = 2 };
enum {
    SND_PCM_IOPLUG_HW_ACCESS = 0,
    SND_PCM_IOPLUG_HW_FORMAT,
    SND_PCM_IOPLUG_HW_CHANNELS,
    SND_PCM_IOPLUG_HW_RATE,
    SND_PCM_IOPLUG_HW_PERIOD_BYTES,
    SND_PCM_IOPLUG_HW_BUFFER_BYTES
};

#define SND_PCM_IOPLUG_VERSION 0x010000 /* 1.0.0: ohne die späteren Rückrufe delay und chmap */

typedef struct _snd_pcm_channel_area {
    void *addr;
    unsigned int first; /* Bits bis zum ersten Wert */
    unsigned int step;  /* Bits zwischen zwei Werten */
} snd_pcm_channel_area_t;

typedef struct snd_pcm_ioplug snd_pcm_ioplug_t;

typedef struct snd_pcm_ioplug_callback {
    int (*start)(snd_pcm_ioplug_t *io);
    int (*stop)(snd_pcm_ioplug_t *io);
    snd_pcm_sframes_t (*pointer)(snd_pcm_ioplug_t *io);
    snd_pcm_sframes_t (*transfer)(snd_pcm_ioplug_t *io, const snd_pcm_channel_area_t *areas, snd_pcm_uframes_t offset,
                                  snd_pcm_uframes_t size);
    int (*close)(snd_pcm_ioplug_t *io);
    int (*hw_params)(snd_pcm_ioplug_t *io, void *params);
    int (*hw_free)(snd_pcm_ioplug_t *io);
    int (*sw_params)(snd_pcm_ioplug_t *io, void *params);
    int (*prepare)(snd_pcm_ioplug_t *io);
    int (*drain)(snd_pcm_ioplug_t *io);
    int (*pause)(snd_pcm_ioplug_t *io, int enable);
    int (*resume)(snd_pcm_ioplug_t *io);
    int (*poll_descriptors_count)(snd_pcm_ioplug_t *io);
    int (*poll_descriptors)(snd_pcm_ioplug_t *io, struct pollfd *pfd, unsigned int space);
    int (*poll_revents)(snd_pcm_ioplug_t *io, struct pollfd *pfd, unsigned int nfds, unsigned short *revents);
    void (*dump)(snd_pcm_ioplug_t *io, void *out);
    void *later[4]; /* delay, query_chmaps, get_chmap, set_chmap */
} snd_pcm_ioplug_callback_t;

struct snd_pcm_ioplug {
    unsigned int version;
    const char *name;
    unsigned int flags;
    int poll_fd;
    unsigned int poll_events;
    unsigned int mmap_rw;
    const snd_pcm_ioplug_callback_t *callback;
    void *private_data;
    snd_pcm_t *pcm;
    /* ab hier füllt alsa-lib */
    int stream;
    int state;
    volatile snd_pcm_uframes_t appl_ptr;
    volatile snd_pcm_uframes_t hw_ptr;
    int nonblock;
    int access;
    int format;
    unsigned int channels;
    unsigned int rate;
    snd_pcm_uframes_t period_size;
    snd_pcm_uframes_t buffer_size;
};

int snd_pcm_ioplug_create(snd_pcm_ioplug_t *io, const char *name, int stream, int mode);
int snd_pcm_ioplug_delete(snd_pcm_ioplug_t *io);
int snd_pcm_ioplug_set_param_minmax(snd_pcm_ioplug_t *io, int type, unsigned int min, unsigned int max);
int snd_pcm_ioplug_set_param_list(snd_pcm_ioplug_t *io, int type, unsigned int n, const unsigned int *list);

snd_config_iterator_t snd_config_iterator_first(const snd_config_t *node);
snd_config_iterator_t snd_config_iterator_next(const snd_config_iterator_t iterator);
snd_config_iterator_t snd_config_iterator_end(const snd_config_t *node);
snd_config_t *snd_config_iterator_entry(const snd_config_iterator_t iterator);
int snd_config_get_id(const snd_config_t *config, const char **value);
int snd_config_get_string(const snd_config_t *config, const char **value);

#define snd_config_for_each(pos, next, node) \
    for (pos = snd_config_iterator_first(node), next = snd_config_iterator_next(pos); \
         pos != snd_config_iterator_end(node); pos = next, next = snd_config_iterator_next(pos))

/* Einstieg "_snd_pcm_<name>_open" und das Zeichen, an dem alsa-lib die passende Version erkennt */
#define SND_PCM_PLUGIN_DEFINE_FUNC(plugin) \
    int _snd_pcm_##plugin##_open(snd_pcm_t **pcmp, const char *name, snd_config_t *root, snd_config_t *conf, int stream, int mode); \
    int _snd_pcm_##plugin##_open(snd_pcm_t **pcmp, const char *name, snd_config_t *root, snd_config_t *conf, int stream, int mode)
#define SND_PCM_PLUGIN_SYMBOL(plugin) char __snd_pcm_##plugin##_open_dlsym_pcm_001

#endif
