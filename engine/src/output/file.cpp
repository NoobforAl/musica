#include "output/file.h"

#include <miniaudio.h>

#include <algorithm>
#include <cmath>
#include <memory>
#include <stdexcept>
#include <system_error>
#include <vector>

#include "media/audio_file.h"

namespace muse::output {

namespace {

constexpr int kBytes = 3; // 24 bits

// Writes plain WAV as it goes, so a long piece needs little memory.
class Wav {
public:
    Wav(const std::filesystem::path& file, int rate) {
        const auto config = ma_encoder_config_init(ma_encoding_format_wav, ma_format_s24, 2, ma_uint32(rate));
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
        bytes_.resize(samples.size() * kBytes);
        for (size_t i = 0; i < samples.size(); ++i) {
            const auto value = std::lround(std::clamp(samples[i], -1.0F, 1.0F) * 8388607.0F);
            for (size_t b = 0; b < kBytes; ++b)
                bytes_[(i * kBytes) + b] =
                    static_cast<unsigned char>((static_cast<unsigned long>(value) >> (8 * b)) & 0xFFU);
        }
        ma_uint64 done = 0;
        const ma_uint64 frames = samples.size() / 2;
        if (ma_encoder_write_pcm_frames(&encoder_, bytes_.data(), frames, &done) != MA_SUCCESS || done != frames)
            throw std::runtime_error("cannot write the file. Is the disk full?");
    }

private:
    ma_encoder encoder_{};
    std::vector<unsigned char> bytes_;
};

} // namespace

Saved save(schedule::Renderer& renderer, const std::filesystem::path& file,
           const std::map<std::string, std::string>& tags) {
    // Write beside the file first. The ending stays last, because it chooses the format.
    auto part = file;
    part.replace_filename(file.stem().concat(".part").concat(file.extension().native()));
    const bool wav = file.extension() == ".wav" || file.extension() == ".WAV";
    Saved saved;
    try {
        std::unique_ptr<Wav> out = wav ? std::make_unique<Wav>(part, renderer.rate()) : nullptr;
        media::Audio audio{renderer.rate(), 2, {}, tags};
        std::vector<float> block(size_t(schedule::kBlock) * 2);
        std::int64_t frames = 0;
        for (; renderer.block(block.data()); frames += schedule::kBlock) {
            for (const float s : block) saved.peak = std::max(saved.peak, std::abs(s));
            if (out) {
                out->write(block);
            } else {
                for (const float s : block) audio.samples.push_back(std::clamp(s, -1.0F, 1.0F));
            }
        }
        out.reset();
        if (!wav) media::writeAudio(part, audio);
        std::filesystem::rename(part, file);
        saved.seconds = double(frames) / renderer.rate();
    } catch (...) {
        std::error_code ignored;
        std::filesystem::remove(part, ignored);
        throw;
    }
    return saved;
}

} // namespace muse::output
