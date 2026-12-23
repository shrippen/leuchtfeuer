#include "alsa_out.h"

#include <algorithm>
#include <cerrno>
#include <chrono>
#include <cstdio>
#include <dlfcn.h>

// Ausschnitt aus <alsa/asoundlib.h>: Die Werte gehören zur festen Schnittstelle von libasound.so.2.
namespace {
constexpr int PCM_PLAYBACK = 0;
constexpr int PCM_NONBLOCK = 1;
constexpr int PCM_ACCESS_RW_INTERLEAVED = 3;  // kein mmap: auf dmix und softvol des Invoke lief damit ein Kern heiß
constexpr int PCM_STATE_PREPARED = 2;
constexpr int PCM_STATE_XRUN = 4;
constexpr int PCM_FORMAT_S16_LE = 2;
constexpr int PCM_FORMAT_S32_LE = 10;
constexpr int PCM_FORMAT_S24_3LE = 32;

constexpr unsigned LATENCY_US = 200'000;  // Puffer: verträgt Aussetzer im Zeitplan des Zweikerners
constexpr int64_t REOPEN_WAIT_US = 2'000'000;
constexpr auto SPACE_POLL = std::chrono::milliseconds(5);
constexpr auto REPORT_EVERY = std::chrono::milliseconds(10);

int alsa_format(uint8_t bits) {
    switch (bits) {
        case 16: return PCM_FORMAT_S16_LE;
        case 24: return PCM_FORMAT_S24_3LE;
        case 32: return PCM_FORMAT_S32_LE;
        default: return -1;
    }
}
}  // namespace

struct AlsaApi {
    int (*open)(void**, const char*, int, int);
    int (*close)(void*);
    int (*set_params)(void*, int, int, unsigned, unsigned, int, unsigned);
    long (*writei)(void*, const void*, unsigned long);
    int (*delay)(void*, long*);
    int (*state)(void*);
    int (*start)(void*);
    int (*drop)(void*);
    int (*recover)(void*, int, int);
    const char* (*strerror)(int);
};

static const AlsaApi* load_api() {
    static AlsaApi api;
    void* lib = dlopen("libasound.so.2", RTLD_NOW);
    if (lib == nullptr) {
        std::fprintf(stderr, "libasound.so.2 fehlt: %s\n", dlerror());
        return nullptr;
    }

    bool ok = true;
    auto get = [&](auto& fn, const char* name) {
        fn = reinterpret_cast<std::remove_reference_t<decltype(fn)>>(dlsym(lib, name));
        ok = ok && fn != nullptr;
    };
    get(api.open, "snd_pcm_open");
    get(api.close, "snd_pcm_close");
    get(api.set_params, "snd_pcm_set_params");
    get(api.writei, "snd_pcm_writei");
    get(api.delay, "snd_pcm_delay");
    get(api.state, "snd_pcm_state");
    get(api.start, "snd_pcm_start");
    get(api.drop, "snd_pcm_drop");
    get(api.recover, "snd_pcm_recover");
    get(api.strerror, "snd_strerror");
    return ok ? &api : nullptr;
}

int64_t now_us() {
    const auto t = std::chrono::steady_clock::now().time_since_epoch();
    return std::chrono::duration_cast<std::chrono::microseconds>(t).count();
}

AlsaOut::AlsaOut(std::string device) : device_(std::move(device)) {}

AlsaOut::~AlsaOut() {
    running_ = false;
    if (reporter_.joinable()) {
        reporter_.join();
    }
    close();
}

bool AlsaOut::load() {
    api_ = load_api();
    if (api_ == nullptr) {
        return false;
    }

    running_ = true;
    reporter_ = std::thread([this] { report_loop(); });
    return true;
}

bool AlsaOut::open_locked() {
    const int64_t now = now_us();
    if (now < retry_at_us_) {
        return false;
    }

    int err = api_->open(&pcm_, device_.c_str(), PCM_PLAYBACK, PCM_NONBLOCK);
    if (err == 0) {
        err = api_->set_params(pcm_, alsa_format(format_.bits), PCM_ACCESS_RW_INTERLEAVED, format_.channels,
                               format_.rate, 1, LATENCY_US);
        if (err < 0) {
            api_->close(pcm_);
        }
    }
    if (err < 0) {
        std::fprintf(stderr, "Tonausgabe %s: %s\n", device_.c_str(), api_->strerror(err));
        pcm_ = nullptr;
        retry_at_us_ = now + REOPEN_WAIT_US;
        return false;
    }

    written_ = reported_ = 0;
    return true;
}

void AlsaOut::close_locked() {
    if (pcm_ == nullptr) {
        return;
    }
    api_->drop(pcm_);
    api_->close(pcm_);
    pcm_ = nullptr;
}

void AlsaOut::close() {
    std::lock_guard<std::mutex> lock(mu_);
    close_locked();
}

// Ein Schreibversuch ohne Warten. Rückgabe: Frames, 0 = kein Platz, < 0 = Gerät verloren.
long AlsaOut::write_locked(const uint8_t* data, unsigned long frames) {
    long n = api_->writei(pcm_, data, frames);
    if (n == -EAGAIN) {
        return 0;
    }
    if (n < 0) {
        return api_->recover(pcm_, static_cast<int>(n), 1) < 0 ? n : 0;
    }

    written_ += static_cast<uint64_t>(n);
    // set_params startet erst bei vollem Puffer; die Bibliothek wartet aber schon nach wenig Stille auf Rückmeldung
    if (api_->state(pcm_) == PCM_STATE_PREPARED) {
        api_->start(pcm_);
    }
    return n;
}

void AlsaOut::configure(const PcmFormat& format) {
    std::lock_guard<std::mutex> lock(mu_);
    if (!(format_ == format)) {
        close_locked();
    }
    format_ = format;
}

size_t AlsaOut::write(const uint8_t* data, size_t len, uint32_t timeout_ms) {
    const auto deadline = std::chrono::steady_clock::now() + std::chrono::milliseconds(timeout_ms);
    size_t done = 0;
    while (true) {
        {
            std::lock_guard<std::mutex> lock(mu_);
            const size_t frame = static_cast<size_t>(format_.channels) * format_.bits / 8;
            if (frame == 0 || alsa_format(format_.bits) < 0) {
                return len;  // kein brauchbares Format: verwerfen statt festzuhängen
            }
            if (done + frame > len) {
                // Rest unter einem Frame verwerfen: Die Bibliothek böte ihn sonst ohne Pause immer wieder an
                return done > 0 ? done : len;
            }
            if (pcm_ != nullptr || open_locked()) {
                const long n = write_locked(data + done, (len - done) / frame);
                if (n < 0) {
                    close_locked();
                }
                if (n > 0) {
                    done += static_cast<size_t>(n) * frame;
                    continue;
                }
            }
        }

        if (std::chrono::steady_clock::now() >= deadline) {
            return done;
        }
        std::this_thread::sleep_for(SPACE_POLL);
    }
}

// Seit der letzten Meldung abgespielte Frames. Läuft der Puffer leer, gilt alles Geschriebene als abgespielt.
uint32_t AlsaOut::take_played_locked() {
    if (pcm_ == nullptr || written_ == reported_) {
        return 0;
    }

    long delay = 0;
    const bool dry = api_->state(pcm_) == PCM_STATE_XRUN;
    if (!dry && api_->delay(pcm_, &delay) < 0) {
        return 0;
    }
    const uint64_t queued = static_cast<uint64_t>(std::max(delay, 0L));
    const uint64_t played = written_ - std::min(queued, written_);
    if (played <= reported_) {
        return 0;
    }

    const auto n = static_cast<uint32_t>(played - reported_);
    reported_ = played;
    return n;
}

void AlsaOut::report_loop() {
    while (running_) {
        uint32_t frames = 0;
        int64_t now = 0;
        {
            std::lock_guard<std::mutex> lock(mu_);
            frames = take_played_locked();
            now = now_us();
        }
        if (frames > 0 && on_played) {
            on_played(frames, now);
        }
        std::this_thread::sleep_for(REPORT_EVERY);
    }
}
