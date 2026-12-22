#pragma once
// Tonausgabe über ALSA. libasound.so.2 wird zur Laufzeit geladen: Zum Bauen braucht es keine ALSA-Dateien, und auf dem
// Invoke wie auf jedem Linux gilt die Bibliothek des Geräts (mit ALSA_CONFIG und den Quellen-Reglern).

#include <atomic>
#include <cstdint>
#include <functional>
#include <mutex>
#include <string>
#include <thread>

struct AlsaApi;

struct PcmFormat {
    uint32_t rate{0};
    uint8_t channels{0};
    uint8_t bits{0};
    bool operator==(const PcmFormat&) const = default;
};

/// Uhr, nach der die Bibliothek rechnet (steady_clock in µs).
int64_t now_us();

class AlsaOut {
public:
    explicit AlsaOut(std::string device);
    ~AlsaOut();
    AlsaOut(const AlsaOut&) = delete;
    AlsaOut& operator=(const AlsaOut&) = delete;

    /// Lädt libasound; false mit Meldung, wenn sie fehlt.
    bool load();

    /// Format des nächsten Titels; vor dem ersten write() setzen.
    void configure(const PcmFormat& format);

    /// Schreibt PCM und öffnet das Gerät bei Bedarf. Wartet höchstens timeout_ms auf Platz.
    /// Rückgabe: geschriebene Bytes (ganze Frames).
    size_t write(const uint8_t* data, size_t len, uint32_t timeout_ms);

    /// Verwirft den Puffer und gibt das Gerät frei (andere Quellen und die Quellen-Regel sehen es am offenen Gerät).
    void close();

    /// Meldet abgespielte Frames mit dem Zeitpunkt, zu dem sie fertig waren (Uhr der Bibliothek, µs).
    std::function<void(uint32_t frames, int64_t finished_us)> on_played;

private:
    bool open_locked();
    void close_locked();
    long write_locked(const uint8_t* data, unsigned long frames);
    uint32_t take_played_locked();
    void report_loop();

    std::string device_;
    const AlsaApi* api_{nullptr};
    std::mutex mu_;  // schützt alles Folgende: Alte alsa-lib-Versionen (Invoke) sind nicht threadsicher
    void* pcm_{nullptr};
    PcmFormat format_{};
    int64_t retry_at_us_{0};
    uint64_t written_{0};   // Frames seit dem Öffnen
    uint64_t reported_{0};  // davon als abgespielt gemeldet
    std::atomic<bool> running_{false};
    std::thread reporter_;
};
