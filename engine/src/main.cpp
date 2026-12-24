// muse-engine: the audio process started by the muse command.
#include "media/audio_file.h"

#include <exception>
#include <filesystem>
#include <iostream>
#include <string_view>
#include <vector>

namespace {

int run(const std::vector<std::filesystem::path>& args) {
    if (args.empty()) {
        std::cout << "muse-engine " << MUSE_ENGINE_VERSION << '\n';
        return 0;
    }
    if (args[0] == "convert" && args.size() == 3) {
        std::error_code ignored;
        if (std::filesystem::equivalent(args[1], args[2], ignored)) {
            std::cerr << "muse-engine: the two files must be different\n";
            return 2;
        }
        muse::media::writeAudio(args[2], muse::media::readAudio(args[1], 48000));
        return 0;
    }
    std::cerr << "Usage: muse-engine convert <from> <to>\n"
                 "The name of <to> chooses the format: .mp3 .m4a .opus .ogg .flac .wav\n";
    return 2;
}

int guarded(const std::vector<std::filesystem::path>& args) {
    try {
        return run(args);
    } catch (const std::exception& error) {
        std::cerr << "muse-engine: " << error.what() << '\n';
        return 1;
    }
}

} // namespace

#ifdef _WIN32
// Wide characters keep file names such as "موسیقی.mp3" intact.
int wmain(int count, wchar_t** values) { return guarded({values + 1, values + count}); }
#else
int main(int count, char** values) { return guarded({values + 1, values + count}); }
#endif
