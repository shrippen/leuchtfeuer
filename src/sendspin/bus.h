#pragma once
// Client für den lokalen Bus von leuchtfeuerd (HTTP über den Unix-Socket, src/leuchtfeuerd/bus.go); das Gegenstück in Go
// ist src/lfbus. Ereignisse werden im eigenen Faden gelesen und erst in poll() ausgeliefert, also im Faden des Aufrufers.

#include <atomic>
#include <functional>
#include <mutex>
#include <queue>
#include <string>
#include <thread>
#include <utility>

/// Ereignis nach jedem Verbinden: leuchtfeuerd ist (wieder) da und kennt den Stand des Empfängers nicht.
inline constexpr const char* BUS_CONNECTED = "connected";

class Bus {
public:
    explicit Bus(std::string path);
    ~Bus();
    Bus(const Bus&) = delete;
    Bus& operator=(const Bus&) = delete;

    void start();

    /// Liefert wartende Ereignisse aus (Name, JSON).
    void poll(const std::function<void(const std::string& name, const std::string& json)>& handle);

    /// Schickt JSON an einen Pfad; false, wenn leuchtfeuerd nicht antwortet.
    bool post(const std::string& path, const std::string& json) const;

    static std::string default_path();

private:
    void listen_loop();
    void listen_once();

    std::string path_;
    std::atomic<bool> running_{false};
    std::atomic<int> fd_{-1};
    std::mutex mu_;
    std::queue<std::pair<std::string, std::string>> events_;
    std::thread thread_;
};
