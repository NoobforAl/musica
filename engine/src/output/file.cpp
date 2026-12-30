#include "output/file.h"

#include <miniaudio.h>

#include <algorithm>
#include <cmath>
#include <cstdio>
#include <memory>
#include <random>
#include <stdexcept>
#include <utility>
#include <vector>

#include "effects/loudness.h"
#include "effects/tiny.h"
#include "media/audio_file.h"
#include "schedule/master.h"

namespace musica::output {

namespace {

constexpr int kBytes = 3;         // 24 bits
constexpr double kSilence = -70;  // LUFS
constexpr double kClose = 0.05;   // LU; near enough to the loudness that was asked for
constexpr int kTries = 6;         // to come that near
constexpr double kMostLift = 100; // 40 dB
constexpr auto kFull = "cannot write a temporary file. Is the disk full?";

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

    void write(const schedule::Block& samples) {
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

// The music before the last step. If it is wanted more than once, it is kept in a file:
// playing again would take long, and other recordings of the same notes could be chosen.
class Music {
public:
    // beside is the file that will be written, or empty.
    Music(schedule::Renderer& renderer, bool keep, const std::filesystem::path& beside)
        : renderer_(renderer), start_(renderer.position()), at_(start_) {
        if (keep) file_ = open(beside);
    }

    // From the start again, this time so much louder.
    void again(float louder) {
        louder_ = louder;
        at_ = start_;
        quiet_ = 0;
        read_ = 0;
        if (std::fseek(file_.get(), 0, SEEK_SET) != 0) throw std::runtime_error("cannot read a temporary file");
    }

    bool next(schedule::Block& all, std::vector<schedule::Block>& alone) {
        if (renderer_.over(at_, quiet_)) return false;
        if (read_ < kept_) {
            load(all);
            for (auto& player : alone) load(player);
        } else { // also after the end of what is kept: when it is louder, it is heard for longer
            renderer_.make(all, alone);
            if (file_) {
                std::fseek(file_.get(), 0, SEEK_END); // between reading and writing
                store(all);
                for (const auto& player : alone) store(player);
                // Going to another place would hide that the disk is full.
                if (std::fflush(file_.get()) != 0) throw std::runtime_error(kFull);
                ++kept_;
            }
        }
        ++read_;
        at_ += schedule::kBlock;
        quiet_ = schedule::Renderer::silent(all, louder_) ? quiet_ + schedule::kBlock : 0;
        raise(all);
        for (auto& player : alone) raise(player);
        return true;
    }

private:
    struct Close {
        void operator()(std::FILE* file) const { std::fclose(file); }
    };
    using File = std::unique_ptr<std::FILE, Close>;

    // A file that the system removes by itself, also if the engine is stopped. It stands beside
    // the finished one: the usual place for temporary files is often in memory, and too small.
    static File open(const std::filesystem::path& beside) {
        std::random_device random; // another engine may be at work
        const auto folder = beside.empty() ? std::filesystem::temp_directory_path() : beside.parent_path();
        const auto name = folder / ("musica-" + std::to_string(random()) + std::to_string(random()) + ".mix");
#ifdef _WIN32
        std::FILE* opened = nullptr;
        if (_wfopen_s(&opened, name.c_str(), L"w+bxTD") != 0) opened = nullptr;
        File file(opened);
#else
        File file(std::fopen(name.c_str(), "w+bx"));
        std::error_code none; // it stays usable without its name
        if (file) std::filesystem::remove(name, none);
#endif
        if (!file) throw std::runtime_error("cannot write a temporary file");
        return file;
    }

    void store(const schedule::Block& block) {
        if (std::fwrite(block.data(), sizeof(float), block.size(), file_.get()) != block.size())
            throw std::runtime_error(kFull);
    }

    void load(schedule::Block& block) {
        if (std::fread(block.data(), sizeof(float), block.size(), file_.get()) != block.size())
            throw std::runtime_error("cannot read a temporary file");
    }

    void raise(schedule::Block& block) const {
        if (louder_ == 1) return;
        for (auto& sample : block) sample *= louder_;
    }

    schedule::Renderer& renderer_;
    std::int64_t start_, at_;
    std::int64_t quiet_ = 0;
    std::int64_t kept_ = 0, read_ = 0; // blocks
    float louder_ = 1;
    File file_;
};

// Only how loud the piece is.
double measure(schedule::Renderer& renderer, Music& music) {
    schedule::Master master(renderer.rate(), renderer.players());
    effects::Loudness meter(renderer.rate(), false);
    schedule::Block block;
    const auto next = [&](auto& all, auto& alone) { return music.next(all, alone); };
    while (master.block(next, block.data())) meter.hear(block.data(), schedule::kBlock);
    return meter.whole();
}

// Goes through the piece once, and writes it if there are files to write.
Saved once(schedule::Renderer& renderer, Music& music, const std::filesystem::path& file, const Wish& wish) {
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
    schedule::Master master(renderer.rate(), renderer.players());
    effects::Loudness meter(renderer.rate());
    std::vector<effects::Loudness> each(renderer.players(), effects::Loudness(renderer.rate(), false));
    schedule::Block block;
    std::int64_t frames = 0;
    const auto next = [&](auto& all, auto& alone) { return music.next(all, alone); };
    for (; master.block(next, block.data()); frames += schedule::kBlock) {
        meter.hear(block.data(), schedule::kBlock);
        for (size_t i = 0; i < each.size(); ++i) {
            const auto& alone = master.alone()[i];
            each[i].hear(alone.data(), schedule::kBlock);
            if (players[i]) players[i]->write(alone);
        }
        if (out) out->write(block);
        else if (!file.empty())
            for (const float s : block) audio.samples.push_back(std::clamp(s, -1.0F, 1.0F));
    }
    if (!out && !file.empty()) media::writeAudio(file, audio);
    saved.seconds = double(frames) / renderer.rate();
    saved.peak = meter.peak();
    saved.held = -20 * std::log10(master.least());
    saved.loudness = meter.whole();
    saved.loudest = renderer.position() + meter.loudest();
    for (size_t i = 0; i < each.size(); ++i) saved.players.push_back({renderer.name(i), each[i].whole()});
    return saved;
}

} // namespace

Saved save(schedule::Renderer& renderer, const std::filesystem::path& file, const Wish& wish) {
    const effects::Tiny tiny;
    renderer.seek(wish.from);
    Music music(renderer, wish.loudness.has_value(), file);
    if (!wish.loudness) return once(renderer, music, file, wish);
    // Turning the loudest moments down makes everything softer than calculated, so look again.
    double lift = 1, got = measure(renderer, music);
    double slope = 1; // how much louder it gets for each decibel
    for (int i = 0; i < kTries && got >= kSilence && std::abs(*wish.loudness - got) > kClose; ++i) {
        const double add = std::clamp((*wish.loudness - got) / slope, -40.0, 12.0);
        const double wanted = std::clamp(lift * std::pow(10, add / 20), 1 / kMostLift, kMostLift);
        if (wanted == lift) break;
        const double moved = 20 * std::log10(wanted / lift);
        lift = wanted;
        music.again(float(lift));
        const double before = std::exchange(got, measure(renderer, music));
        if (std::abs(moved) > 0.01) slope = std::clamp((got - before) / moved, 0.2, 1.0);
    }
    music.again(float(lift));
    return once(renderer, music, file, wish);
}

} // namespace musica::output
