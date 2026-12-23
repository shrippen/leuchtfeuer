#include "bus.h"

#include <chrono>
#include <cstdlib>
#include <cstring>
#include <string_view>
#include <sys/socket.h>
#include <sys/time.h>
#include <sys/un.h>
#include <unistd.h>

namespace {
constexpr auto RETRY_AFTER = std::chrono::seconds(2);
constexpr int POST_TIMEOUT_S = 2;
constexpr int EVENTS_TIMEOUT_S = 60;  // leuchtfeuerd schickt alle 25 s ein Lebenszeichen

int dial(const std::string& path, int timeout_s) {
    sockaddr_un addr{};
    addr.sun_family = AF_UNIX;
    if (path.size() >= sizeof(addr.sun_path)) {
        return -1;
    }
    std::memcpy(addr.sun_path, path.c_str(), path.size());

    const int fd = ::socket(AF_UNIX, SOCK_STREAM | SOCK_CLOEXEC, 0);
    if (fd < 0) {
        return -1;
    }
    const timeval tv{timeout_s, 0};
    ::setsockopt(fd, SOL_SOCKET, SO_RCVTIMEO, &tv, sizeof tv);
    ::setsockopt(fd, SOL_SOCKET, SO_SNDTIMEO, &tv, sizeof tv);
    if (::connect(fd, reinterpret_cast<const sockaddr*>(&addr), sizeof addr) != 0) {
        ::close(fd);
        return -1;
    }
    return fd;
}

bool send_all(int fd, std::string_view data) {
    while (!data.empty()) {
        const ssize_t n = ::send(fd, data.data(), data.size(), MSG_NOSIGNAL);
        if (n <= 0) {
            return false;
        }
        data.remove_prefix(static_cast<size_t>(n));
    }
    return true;
}

bool take_prefix(std::string_view& line, std::string_view prefix) {
    if (line.substr(0, prefix.size()) != prefix) {
        return false;
    }
    line.remove_prefix(prefix.size());
    return true;
}
}  // namespace

std::string Bus::default_path() {
    const char* run = std::getenv("LEUCHTFEUER_RUN");
    return std::string(run != nullptr && *run != '\0' ? run : "/run") + "/leuchtfeuer-bus.sock";
}

Bus::Bus(std::string path) : path_(std::move(path)) {}

Bus::~Bus() {
    running_ = false;
    const int fd = fd_.load();
    if (fd >= 0) {
        ::shutdown(fd, SHUT_RDWR);
    }
    if (thread_.joinable()) {
        thread_.join();
    }
}

void Bus::start() {
    running_ = true;
    thread_ = std::thread([this] { listen_loop(); });
}

void Bus::poll(const std::function<void(const std::string&, const std::string&)>& handle) {
    std::queue<std::pair<std::string, std::string>> due;
    {
        std::lock_guard<std::mutex> lock(mu_);
        due.swap(events_);
    }
    for (; !due.empty(); due.pop()) {
        handle(due.front().first, due.front().second);
    }
}

bool Bus::post(const std::string& path, const std::string& json) const {
    const int fd = dial(path_, POST_TIMEOUT_S);
    if (fd < 0) {
        return false;
    }

    const std::string request = "POST " + path + " HTTP/1.0\r\nHost: bus\r\nContent-Type: application/json\r\nContent-Length: " +
                                std::to_string(json.size()) + "\r\n\r\n" + json;
    char reply[64] = {};
    const bool ok = send_all(fd, request) && ::recv(fd, reply, sizeof reply - 1, 0) > 0 && std::strstr(reply, " 200 ") != nullptr;
    ::close(fd);
    return ok;
}

void Bus::listen_loop() {
    while (running_) {
        listen_once();
        for (auto waited = std::chrono::milliseconds(0); running_ && waited < RETRY_AFTER; waited += std::chrono::milliseconds(100)) {
            std::this_thread::sleep_for(std::chrono::milliseconds(100));
        }
    }
}

// Server-Sent Events: "event: name", "data: json", Leerzeile. HTTP/1.0, damit nichts in Blöcken (chunked) kommt.
void Bus::listen_once() {
    const int fd = dial(path_, EVENTS_TIMEOUT_S);
    if (fd < 0) {
        return;
    }
    fd_ = fd;

    std::string buf, name;
    char chunk[1024];
    bool alive = send_all(fd, "GET /events HTTP/1.0\r\nHost: bus\r\n\r\n");
    {
        std::lock_guard<std::mutex> lock(mu_);
        events_.emplace(BUS_CONNECTED, "{}");
    }
    while (alive && running_) {
        const ssize_t n = ::recv(fd, chunk, sizeof chunk, 0);
        if (n <= 0) {
            break;
        }
        buf.append(chunk, static_cast<size_t>(n));

        for (size_t end = buf.find('\n'); end != std::string::npos; end = buf.find('\n')) {
            const std::string row = buf.substr(0, end);
            buf.erase(0, end + 1);
            std::string_view line = row;
            if (take_prefix(line, "event: ")) {
                name = line;
                continue;
            }
            if (take_prefix(line, "data: ") && !name.empty()) {
                std::lock_guard<std::mutex> lock(mu_);
                events_.emplace(name, line);
            }
        }
    }
    fd_ = -1;
    ::close(fd);
}
