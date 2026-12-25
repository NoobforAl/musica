// musica-engine: the audio process started by the musica command.
#include <csignal>
#include <cstdio>
#include <exception>
#include <filesystem>
#include <iostream>
#include <string_view>
#include <vector>

#include "media/audio_file.h"
#include "protocol/session.h"

#ifdef _WIN32
#include <fcntl.h>
#include <io.h>
#include <windows.h>
#endif

namespace {

int run(const std::vector<std::filesystem::path>& args) {
    if (args.empty()) {
        std::cout << "musica-engine " << MUSICA_ENGINE_VERSION << '\n';
        return 0;
    }
    if (args[0] == "convert" && args.size() == 3) {
        std::error_code ignored;
        if (std::filesystem::equivalent(args[1], args[2], ignored)) {
            std::cerr << "musica-engine: the two files must be different\n";
            return 2;
        }
        musica::media::writeAudio(args[2], musica::media::readAudio(args[1], 48000));
        return 0;
    }
    if (args[0] == "serve" && args.size() == 1) {
        // Ctrl+C reaches both programs. musica decides what to do, then closes our input.
#ifdef _WIN32
        SetConsoleCtrlHandler(nullptr, TRUE);
        _setmode(_fileno(stdin), _O_BINARY);
        _setmode(_fileno(stdout), _O_BINARY);
#else
        std::signal(SIGINT, SIG_IGN);
        std::signal(SIGPIPE, SIG_IGN);
#endif
        return musica::protocol::serve(std::cin, std::cout, MUSICA_ENGINE_VERSION);
    }
    std::cerr << "Usage: musica-engine serve              (used by the musica command)\n"
                 "       musica-engine convert <from> <to>\n"
                 "The name of <to> chooses the format: .mp3 .m4a .opus .ogg .flac .wav\n";
    return 2;
}

int guarded(const std::vector<std::filesystem::path>& args) {
    try {
        return run(args);
    } catch (const std::exception& error) {
        std::cerr << "musica-engine: " << error.what() << '\n';
        return 1;
    }
}

} // namespace

#ifdef _WIN32
// Wide characters keep file names in every language intact.
int wmain(int count, wchar_t** values) { return guarded({values + 1, values + count}); }
#else
int main(int count, char** values) { return guarded({values + 1, values + count}); }
#endif
