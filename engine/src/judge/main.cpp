// musica-judge: measures finished sounds, and asks a model what it thinks of them. It is started by
// musica compare, and it is a program of its own, so that a strange file or the model cannot
// disturb the audio engine.
#include <array>
#include <exception>
#include <filesystem>
#include <iostream>
#include <nlohmann/json.hpp>
#include <optional>
#include <stdexcept>
#include <string>
#include <vector>

#include "judge/measure.h"
#include "judge/scores.h"
#include "media/audio_file.h"

namespace {

using musica::media::Audio;
using nlohmann::json;
using std::filesystem::path;

constexpr double kLongest = 30.0 * 60; // seconds
constexpr std::array kNames = {"enjoyment", "usefulness", "complexity", "quality"};

template <class T> json orNull(const std::optional<T>& x) { return x ? json(*x) : json(); }

std::vector<float> forModel(const Audio& sound) {
    Audio mono{sound.rate, 1, std::vector<float>(sound.frames()), {}};
    for (size_t i = 0; i < mono.samples.size(); ++i)
        for (int c = 0; c < sound.channels; ++c)
            mono.samples[i] += sound.samples[i * size_t(sound.channels) + size_t(c)] / float(sound.channels);
    return musica::media::resample(mono, musica::judge::kHeard).samples;
}

int run(const std::vector<path>& args) {
    if (args.size() < 3) {
        std::cerr << "Usage: musica-judge <folder with ONNX Runtime> <model, or - for none> <sound file>...\n";
        return 2;
    }
    std::optional<musica::judge::Judge> judge;
    if (args[1] != "-") {
        if (!std::filesystem::is_regular_file(args[1])) throw std::runtime_error("the model of the judge is missing");
        judge.emplace(args[0], args[1]);
    }
    auto files = json::array();
    for (size_t i = 2; i < args.size(); ++i) {
        Audio sound = musica::media::readAudio(args[i], musica::judge::kRate, kLongest);
        if (sound.frames() == 0) {
            const auto name = args[i].filename().u8string();
            throw std::runtime_error("there is no sound in " + std::string(name.begin(), name.end()));
        }
        const auto m = musica::judge::measure(sound);
        json file = {{"seconds", double(sound.frames()) / sound.rate},
                     {"loudness", orNull(m.loudness)},
                     {"peak", m.peak},
                     {"clicks", m.clicks},
                     {"noise", orNull(m.noise)},
                     {"brightness", m.brightness},
                     {"width", m.width}};
        if (judge && m.loudness) { // silence cannot be good or bad
            const auto scores = judge->hear(forModel(sound));
            for (size_t k = 0; k < scores.size(); ++k) file["scores"][kNames[k]] = scores[k];
        }
        files.push_back(std::move(file));
    }
    std::cout << json{{"files", files}} << '\n';
    return std::cout.flush() ? 0 : 1;
}

int guarded(const std::vector<path>& args) {
    try {
        return run(args);
    } catch (const std::exception& error) {
        std::cerr << error.what() << '\n';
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
