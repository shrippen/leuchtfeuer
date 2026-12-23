// Sendspin-Empfänger für Music Assistant auf der offiziellen Bibliothek sendspin-cpp (verschlüsselt, mit Kopplung).
//
//   Music Assistant ──Sendspin──► sendspin-player ──► ALSA "leuchtfeuer_sendspin"
//                                    │      ▲
//                     POST /sendspin,│      │ Ereignisse volume, sendspin-pairing
//                     /source,/volume▼      │
//                                  leuchtfeuerd ──► Weboberfläche (Kopplungscode), mDNS "_sendspin._tcp"
//
// Ohne --server wartet er auf den Server, den leuchtfeuerd per mDNS einlädt; mit --server verbindet er sich selbst.

#include "alsa_out.h"
#include "bus.h"

#include "file_persistence_provider.h"
#include "sendspin/client.h"
#include "sendspin/config.h"
#include "sendspin/metadata_role.h"
#include "sendspin/player_role.h"

#include <ArduinoJson.h>

#include <atomic>
#include <chrono>
#include <csignal>
#include <cstdint>
#include <cstdio>
#include <getopt.h>
#include <string>
#include <thread>

using namespace sendspin;

namespace {
constexpr auto LOOP_PAUSE = std::chrono::milliseconds(10);
constexpr int64_t REPORT_EVERY_US = 20'000'000;  // leuchtfeuerd vergisst den Empfänger nach 60 s ohne Meldung
constexpr int64_t RECONNECT_US = 5'000'000;

// Nur ein PCM-Format, das der Tonkette (48 kHz stereo). Wechselt der Server mitten im Stream den Codec, liegt noch
// gepufferter Ton vor; ein anderes Format ließe ihn als Rauschen klingen, denn die Bibliothek meldet nicht, ab wo es gilt.
constexpr uint8_t OUT_CHANNELS = 2;
constexpr uint32_t OUT_RATE = 48000;
constexpr uint8_t OUT_BITS = 16;

constexpr const char* PAIR_NONE = "";
constexpr const char* PAIR_ASKED = "asked";    // nach zu vielen falschen Codes: der Nutzer muss den nächsten Versuch erlauben
constexpr const char* PAIR_CODE = "code";      // Code anzeigen
constexpr const char* PAIR_FAILED = "failed";  // Versuch gescheitert

std::atomic<bool> running{true};

struct Options {
    std::string name{"Leuchtfeuer"};
    std::string device{"leuchtfeuer_sendspin"};
    std::string server;  // host:port, leer = auf den Server warten
    std::string state{"sendspin.json"};
    std::string version{"dev"};
    uint16_t port{SendspinClientConfig::DEFAULT_SERVER_PORT};
    bool verbose{false};
};

std::string to_json(const JsonDocument& doc) {
    std::string out;
    serializeJson(doc, out);
    return out;
}

// App verbindet Bibliothek, Tonausgabe und leuchtfeuerd. Alle Rückrufe außer on_audio_write laufen in loop().
class App : public SendspinClientListener, public PlayerRoleListener, public MetadataRoleListener, public SendspinNetworkProvider {
public:
    App(const Options& opt, SendspinClient& client, PlayerRole& player, AlsaOut& out, Bus& bus)
        : opt_(opt), client_(client), player_(player), out_(out), bus_(bus) {}

    void loop() {
        bus_.poll([this](const std::string& name, const std::string& json) { on_bus(name, json); });
        client_.loop();
        keep_connected();

        const int64_t now = now_us();
        const bool connected = client_.is_connected();
        if (dirty_ || connected != was_connected_ || now >= report_at_) {
            report();
            was_connected_ = connected;
            report_at_ = now + REPORT_EVERY_US;
        }
    }

    // --- SendspinNetworkProvider ---
    bool is_network_ready() override { return true; }

    // --- PlayerRoleListener ---
    size_t on_audio_write(uint8_t* data, size_t len, uint32_t timeout_ms) override {
        return out_.write(data, len, timeout_ms);
    }
    void on_stream_start() override {
        out_.configure({OUT_RATE, OUT_CHANNELS, OUT_BITS});
        set_state("playing");
    }
    void on_stream_end() override {
        out_.close();
        set_state("idle");
    }
    void on_volume_changed(uint8_t volume) override {
        JsonDocument doc;
        doc["volume"] = volume;
        bus_.post("/volume", to_json(doc));
    }
    void on_mute_changed(bool muted) override {
        JsonDocument doc;
        doc["muted"] = muted;
        bus_.post("/volume", to_json(doc));
    }

    // --- MetadataRoleListener ---
    void on_metadata(const ServerMetadataStateObject& md) override {
        title_ = md.title.value_or("");
        artist_ = md.artist.value_or("");
        album_ = md.album.value_or("");
        post_source();
    }
    void on_metadata_clear() override {
        title_ = artist_ = album_ = "";
        post_source();
    }

    // --- SendspinClientListener: Kopplung ---
    void on_open_pairing_window() override { set_pairing(PAIR_ASKED); }
    void on_close_pairing_window() override {
        if (pairing_ == PAIR_ASKED) {
            set_pairing(PAIR_NONE);
        }
    }
    void on_display_pairing_code(const std::string& code, SendspinPairingCodeFormat /*format*/) override { set_pairing(PAIR_CODE, code); }
    void on_clear_pairing_code() override {
        if (pairing_ == PAIR_CODE) {
            set_pairing(PAIR_NONE);
        }
    }
    void on_pairing_succeeded(const std::string& /*server_id*/) override { set_pairing(PAIR_NONE); }
    void on_pairing_failed(const std::string& /*server_id*/, SendspinPairAbortReason /*reason*/) override {
        set_pairing(PAIR_FAILED);
    }
    void on_trust_changed(ConnectionTrust trust) override {
        paired_ = trust == ConnectionTrust::USER;
        dirty_ = true;
    }

private:
    void on_bus(const std::string& name, const std::string& json) {
        if (name == BUS_CONNECTED) {
            dirty_ = true;
            return;
        }

        JsonDocument doc;
        if (deserializeJson(doc, json)) {
            return;
        }

        if (name == "volume" && doc["known"].as<bool>()) {
            const auto volume = doc["volume"].as<uint8_t>();
            const bool muted = doc["muted"].as<bool>();
            if (volume != player_.get_volume()) {
                player_.update_volume(volume);
            }
            if (muted != player_.get_muted()) {
                player_.update_muted(muted);
            }
            return;
        }

        if (name == "sendspin-pairing") {
            const std::string action = doc["action"].as<std::string>();
            if (action == "allow") {
                client_.confirm_pairing_window();
            }
            if (action == "cancel") {
                client_.cancel_pairing_window();
                set_pairing(PAIR_NONE);
            }
        }
    }

    // Selbst gewählte Verbindung halten; ohne --server verbindet sich der Server.
    void keep_connected() {
        const int64_t now = now_us();
        if (opt_.server.empty() || client_.is_connected() || now < connect_at_) {
            return;
        }
        connect_at_ = now + RECONNECT_US;
        client_.connect_to("ws://" + opt_.server + "/sendspin");
    }

    void set_state(const char* state) {
        state_ = state;
        post_source();
    }

    bool post_source() {
        JsonDocument doc;
        doc["name"] = "sendspin";
        doc["state"] = state_;
        doc["title"] = title_;
        doc["artist"] = artist_;
        doc["album"] = album_;
        return bus_.post("/source", to_json(doc));
    }

    void set_pairing(const char* state, const std::string& code = {}) {
        pairing_ = state;
        code_ = code;
        dirty_ = true;
    }

    // Kopplung und Wiedergabe zusammen: So stimmt der Stand auch nach einem Neustart auf einer der beiden Seiten.
    void report() {
        JsonDocument doc;
        doc["port"] = opt_.server.empty() ? opt_.port : 0;  // 0: nicht per mDNS einladen, sonst kämen zwei Verbindungen
        const bool connected = client_.is_connected();
        doc["connected"] = connected;
        doc["paired"] = connected && paired_;
        doc["pairing"] = pairing_;
        doc["code"] = code_;
        if (const auto server = client_.get_server_information()) {
            doc["server"] = server->name;
        }
        const bool sent = bus_.post("/sendspin", to_json(doc)) && post_source();
        dirty_ = !sent && dirty_;
    }

    const Options& opt_;
    SendspinClient& client_;
    PlayerRole& player_;
    AlsaOut& out_;
    Bus& bus_;
    std::string state_{"idle"}, title_, artist_, album_;
    std::string pairing_, code_;
    bool paired_{false};
    bool dirty_{true};
    bool was_connected_{false};
    int64_t report_at_{0};
    int64_t connect_at_{0};
};

bool parse(int argc, char** argv, Options& opt) {
    static const option longopts[] = {
        {"name", required_argument, nullptr, 'n'},   {"device", required_argument, nullptr, 'd'},
        {"server", required_argument, nullptr, 's'}, {"state", required_argument, nullptr, 'f'},
        {"port", required_argument, nullptr, 'p'},   {"version-info", required_argument, nullptr, 'i'},
        {"verbose", no_argument, nullptr, 'v'},      {nullptr, 0, nullptr, 0},
    };
    for (int c = 0; (c = getopt_long(argc, argv, "n:d:s:f:p:i:v", longopts, nullptr)) != -1;) {
        switch (c) {
            case 'n': opt.name = optarg; break;
            case 'd': opt.device = optarg; break;
            case 's': opt.server = optarg; break;
            case 'f': opt.state = optarg; break;
            case 'p': opt.port = static_cast<uint16_t>(std::atoi(optarg)); break;
            case 'i': opt.version = optarg; break;
            case 'v': opt.verbose = true; break;
            default: return false;
        }
    }
    return true;
}

SendspinClientConfig client_config(const Options& opt) {
    SendspinClientConfig config;
    config.name = opt.name;
    config.product_name = "Leuchtfeuer";
    config.manufacturer = "Leuchtfeuer";
    config.software_version = opt.version;
    config.server_port = opt.port;
    config.pairing_code_out_channels = {SendspinPairingCodeChannel::DISPLAY};  // die Weboberfläche
    config.pairing_code_formats = {SendspinPairingCodeFormat::DIGITS};
    return config;
}

PlayerRoleConfig player_config() {
    PlayerRoleConfig config;
    config.audio_formats = {
        {SendspinCodecFormat::FLAC, OUT_CHANNELS, OUT_RATE, OUT_BITS},
        {SendspinCodecFormat::OPUS, OUT_CHANNELS, OUT_RATE, OUT_BITS},
        {SendspinCodecFormat::PCM, OUT_CHANNELS, OUT_RATE, OUT_BITS},
    };
    return config;
}
}  // namespace

int main(int argc, char** argv) {
    Options opt;
    if (!parse(argc, argv, opt)) {
        std::fprintf(stderr, "Aufruf: %s --name NAME [--server HOST:PORT] [--device PCM] [--port PORT] [--state DATEI] [--verbose]\n", argv[0]);
        return 2;
    }
    std::signal(SIGINT, [](int) { running = false; });
    std::signal(SIGTERM, [](int) { running = false; });
    SendspinClient::set_log_level(opt.verbose ? LogLevel::DEBUG : LogLevel::WARN);

    AlsaOut out(opt.device);
    if (!out.load()) {
        return 1;
    }

    // Schlüssel des Geräts und Kopplungen (Datei nur für root lesbar)
    FilePersistenceProvider store(opt.state);
    SendspinClient client(client_config(opt));
    client.set_persistence_provider(&store);
    // Wie Cast und UPnP darf im eigenen Netz jeder abspielen; verschlüsselt ist die Verbindung auch ohne Kopplung.
    client.set_unpaired_access_enabled(true);
    PlayerRole& player = client.add_player(player_config());
    player.set_output_delay_adjustable(true);
    MetadataRole& metadata = client.add_metadata();

    Bus bus(Bus::default_path());
    App app(opt, client, player, out, bus);
    out.on_played = [&player](uint32_t frames, int64_t at) { player.notify_audio_played(frames, at); };
    client.set_listener(&app);
    client.set_network_provider(&app);
    player.set_listener(&app);
    metadata.set_listener(&app);

    bus.start();
    if (!client.start()) {
        std::fprintf(stderr, "Sendspin startet nicht (Port %u belegt?)\n", opt.port);
        return 1;
    }
    while (running) {
        app.loop();
        std::this_thread::sleep_for(LOOP_PAUSE);
    }
    client.stop();
    return 0;
}
