// musica-listen: writes down the notes of a recording. It is started by musica import, and it is a
// program of its own, so that a strange file or the model cannot disturb the audio engine.
#include <algorithm>
#include <cmath>
#include <cstdlib>
#include <exception>
#include <filesystem>
#include <iostream>
#include <nlohmann/json.hpp>
#include <stdexcept>
#include <string>
#include <vector>

#include "listen/model.h"
#include "listen/notes.h"
#include "media/audio_file.h"

namespace {

using std::filesystem::path;

constexpr double kLongest = 30.0 * 60; // seconds
constexpr float kSilence = 0.0005F;    // 66 dB below the loudest sound

// Puts the channels together. Broken numbers would spoil the whole answer.
std::vector<float> mono(const musica::media::Audio& audio) {
    std::vector<float> out(audio.frames());
    for (size_t i = 0; i < out.size(); ++i) {
        for (int c = 0; c < audio.channels; ++c) {
            const float x = audio.samples[i * audio.channels + c];
            if (std::isfinite(x)) out[i] += std::clamp(x, -8.0F, 8.0F) / float(audio.channels);
        }
    }
    return out;
}

int run(const std::vector<path>& args) {
    if (args.size() < 2 || args.size() > 4) {
        std::cerr << "Usage: musica-listen <folder with basic-pitch.onnx> <sound file> [shortest note in milliseconds] "
                     "[copy.wav]\n";
        return 2;
    }
    const double shortest =
        args.size() >= 3 ? std::strtod(args[2].string().c_str(), nullptr) : musica::listen::kShortest;
    if (!(shortest >= 20 && shortest <= 5000)) throw std::runtime_error("the shortest note must be from 20 to 5000");
    const auto sound = mono(musica::media::readAudio(args[1], musica::listen::kRate, kLongest));
    if (sound.empty()) throw std::runtime_error("there is no sound in this file");
    // For a program that must not see the file of a stranger, only its sound.
    if (args.size() == 4) musica::media::writeAudio(args[3], {musica::listen::kRate, 1, sound, {}});
    auto notes = nlohmann::json::array();
    // The model makes quiet sounds louder, so it would hear music in the noise of silence.
    if (std::any_of(sound.begin(), sound.end(), [](float x) { return std::abs(x) > kSilence; })) {
        musica::listen::Model model(args[0]);
        for (const auto& n : musica::listen::findNotes(model.hear(sound), shortest))
            notes.push_back({n.from, n.to, n.key, n.strength, n.attack});
    }
    std::cout << nlohmann::json{{"seconds", double(sound.size()) / musica::listen::kRate}, {"notes", notes}} << '\n';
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
