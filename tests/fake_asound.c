// Ersatz für libasound.so.2 in tests/sendspin_test.sh: nimmt alles an und spielt nichts.
int snd_pcm_open(void **p, const char *n, int s, int m) { (void)n; (void)s; (void)m; *p = (void *)1; return 0; }
int snd_pcm_close(void *p) { (void)p; return 0; }
int snd_pcm_set_params(void *p, int f, int a, unsigned c, unsigned r, int s, unsigned l) { (void)p; (void)f; (void)a; (void)c; (void)r; (void)s; (void)l; return 0; }
long snd_pcm_writei(void *p, const void *d, unsigned long n) { (void)p; (void)d; return (long)n; }
int snd_pcm_delay(void *p, long *d) { (void)p; *d = 0; return 0; }
int snd_pcm_state(void *p) { (void)p; return 3; }
int snd_pcm_start(void *p) { (void)p; return 0; }
int snd_pcm_drop(void *p) { (void)p; return 0; }
int snd_pcm_recover(void *p, int e, int s) { (void)p; (void)e; (void)s; return 0; }
const char *snd_strerror(int e) { (void)e; return "?"; }
