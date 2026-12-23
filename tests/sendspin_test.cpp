// Tonausgabe und Bus des Sendspin-Empfängers ohne die Bibliothek sendspin-cpp (tests/sendspin_test.sh).
#include "alsa_out.h"
#include "bus.h"

#include <cstdio>
#include <cstring>
#include <sys/socket.h>
#include <sys/un.h>
#include <unistd.h>

static int failed = 0;
static void check(const char* what, bool ok) {
    std::printf("%s %s\n", ok ? "ok    " : "FEHLER", what);
    failed += ok ? 0 : 1;
}

// Ein Rest kleiner als ein Frame darf nicht liegen bleiben: Die Bibliothek böte ihn sonst ohne Pause immer wieder an.
static void test_partial_frame() {
    AlsaOut out("test");
    check("libasound geladen", out.load());
    out.configure({48000, 2, 16});
    const uint8_t pcm[10] = {};
    check("ganze Frames gemeldet", out.write(pcm, 10, 0) == 8);
    check("Rest unter einem Frame verworfen", out.write(pcm, 2, 0) == 2);
}

// Nach jedem (neuen) Verbinden mit leuchtfeuerd erfährt der Empfänger davon und meldet seinen Stand erneut.
static void test_connected_event(const char* path) {
    sockaddr_un addr{};
    addr.sun_family = AF_UNIX;
    std::strncpy(addr.sun_path, path, sizeof addr.sun_path - 1);
    const int srv = socket(AF_UNIX, SOCK_STREAM, 0);
    if (bind(srv, reinterpret_cast<sockaddr*>(&addr), sizeof addr) != 0 || listen(srv, 4) != 0) {
        check("Test-Bus", false);
        return;
    }

    Bus bus(path);
    bus.start();
    int seen = 0;
    for (int round = 0; round < 2; ++round) {
        const int c = accept(srv, nullptr, nullptr);
        for (int i = 0; i < 100 && seen <= round; ++i) {
            bus.poll([&](const std::string& name, const std::string&) { seen += name == BUS_CONNECTED ? 1 : 0; });
            usleep(10'000);
        }
        close(c);  // leuchtfeuerd startet neu
    }
    check("Verbinden und Wiederverbinden gemeldet", seen == 2);
    close(srv);
}

int main(int, char** argv) {
    test_partial_frame();
    test_connected_event(argv[1]);
    return failed == 0 ? 0 : 1;
}
