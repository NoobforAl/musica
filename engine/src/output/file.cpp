#include "output/file.h"

#include <miniaudio.h>

#include <algorithm>
#include <cmath>
#include <memory>
#include <stdexcept>
#include <utility>
#include <vector>

#include "effects/loudness.h"
#include "media/audio_file.h"

namespace musica::output {

namespace {

constexpr int kBytes = 3;         // 24 bits
constexpr double kSilence = -70;  // LUFS
constexpr double kClose = 0.05;   // LU; near enough to the loudness that was asked for
constexpr int kTries = 6;         // to come that near
constexpr double kMostLift = 100; // 40 dB

// Writes plain WAV as it goes, so a long piece needs little memory.
class Wav {
public:
    // exact keeps also what is louder than a file for listening can be. Players alone need that.
    Wav(const std::filesystem::path& file, int rate, bool exact) : exact_(exact) {
        const auto config =
            ma_encoder_config_init(ma_encoding_format_wav, exact ? ma_format_f32 : ma_format_s24, 2, ma_uint32(rate));
#ifdef _WIN32
        const auto result = ma_encoder_init_file_w(file.c_str(), &config, &encoder_);
#else
        const auto result = ma_encoder_init_file(file.c_str(), &config, &encoder_);
#endif
        if (result != MA_SUCCESS) throw std::runtime_error("cannot write the file");
    }
    Wav(const Wav&) = delete;
    Wav& operator=(const Wav&) = delete;
    ~Wav() { ma_encoder_uninit(&encoder_); }

    void write(const std::vector<float>& samples) {
        const void* from = samples.data();
        if (!exact_) {
            bytes_.resize(samples.size() * kBytes);
            for (size_t i = 0; i < samples.size(); ++i) {
                const auto value = std::lround(std::clamp(samples[i], -1.0F, 1.0F) * 8388607.0F);
                for (size_t b = 0; b < kBytes; ++b)
                    bytes_[(i * kBytes) + b] =
                        static_cast<unsigned char>((static_cast<unsigned long>(value) >> (8 * b)) & 0xFFU);
            }
            from = bytes_.data();
        }
        ma_uint64 done = 0;
        const ma_uint64 frames = samples.size() / 2;
        if (ma_encoder_write_pcm_frames(&encoder_, from, frames, &done) != MA_SUCCESS || done != frames)
            throw std::runtime_error("cannot write the file. Is the disk full?");
    }

private:
    bool exact_;
    ma_encoder encoder_{};
    std::vector<unsigned char> bytes_;
};

// Plays the piece once, and writes it if there are files to write.
Saved once(schedule::Renderer& renderer, const std::filesystem::path& file, const Wish& wish) {
    const bool wav = file.extension() == ".wav" || file.extension() == ".WAV";
    Saved saved;
    const auto out = wav ? std::make_unique<Wav>(file, renderer.rate(), false) : nullptr;
    std::vector<std::unique_ptr<Wav>> players;
    for (size_t i = 0; i < renderer.players(); ++i) {
        const auto found = wish.players.find(renderer.name(i));
        players.push_back(found == wish.players.end() ? nullptr
                                                      : std::make_unique<Wav>(found->second, renderer.rate(), true));
    }
    media::Audio audio{renderer.rate(), 2, {}, wish.tags};
    effects::Loudness meter(renderer.rate());
    std::vector<effects::Loudness> each(renderer.players(), effects::Loudness(renderer.rate()));
    std::vector<float> block(size_t(schedule::kBlock) * 2);
    renderer.seek(wish.from);
    const auto start = renderer.position();
    std::int64_t frames = 0;
    for (; renderer.block(block.data()); frames += schedule::kBlock) {
        meter.hear(block.data(), schedule::kBlock);
        for (size_t i = 0; i < each.size(); ++i) {
            each[i].hear(renderer.alone(i).data(), schedule::kBlock);
            if (players[i]) players[i]->write(renderer.alone(i));
        }
        if (out) out->write(block);
        else if (!file.empty())
            for (const float s : block) audio.samples.push_back(std::clamp(s, -1.0F, 1.0F));
    }
    if (!out && !file.empty()) media::writeAudio(file, audio);
    saved.seconds = double(frames) / renderer.rate();
    saved.peak = meter.peak();
    saved.held = -20 * std::log10(renderer.least());
    saved.loudness = meter.whole();
    saved.loudest = start + meter.loudest();
    for (size_t i = 0; i < each.size(); ++i) saved.players.push_back({renderer.name(i), each[i].whole()});
    return saved;
}

} // namespace

Saved save(schedule::Renderer& renderer, const std::filesystem::path& file, const Wish& wish) {
    renderer.lift(1);
    if (!wish.loudness) return once(renderer, file, wish);
    // Turning the loudest moments down makes everything softer than calculated, so look again.
    Wish measure;
    measure.from = wish.from;
    double lift = 1, before = 0, got = once(renderer, {}, measure).loudness;
    if (got < kSilence) return once(renderer, file, wish);
    double slope = 1; // how much louder it gets for each decibel
    for (int i = 0; i < kTries && std::abs(*wish.loudness - got) > kClose; ++i) {
        const double add = std::clamp((*wish.loudness - got) / slope, -40.0, 12.0);
        const double wanted = std::clamp(lift * std::pow(10, add / 20), 1 / kMostLift, kMostLift);
        if (wanted == lift) break;
        const double moved = 20 * std::log10(wanted / lift);
        lift = wanted;
        renderer.lift(lift);
        before = std::exchange(got, once(renderer, {}, measure).loudness);
        if (std::abs(moved) > 0.01) slope = std::clamp((got - before) / moved, 0.2, 1.0);
    }
    return once(renderer, file, wish);
}

} // namespace musica::output
