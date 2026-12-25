// How loud the music is heard. It changes nothing in the music, and nothing in files.
#pragma once

#include <algorithm>
#include <atomic>
#include <cstdint>

namespace musica::output {

class Volume {
public:
    explicit Volume(float value) : wanted_(value), now_(value) {}

    // From any thread. 1 leaves the sound as it is, 0 is silence.
    void set(float value) { wanted_.store(value, std::memory_order_relaxed); }

    // Only from the audio device, for stereo sound. It moves there slowly enough that no click is heard.
    void apply(float* sound, std::int64_t frames) noexcept {
        const float wanted = wanted_.load(std::memory_order_relaxed);
        for (std::int64_t i = 0; i < frames; ++i) {
            now_ += std::clamp(wanted - now_, -kStep, kStep);
            sound[2 * i] *= now_;
            sound[(2 * i) + 1] *= now_;
        }
    }

private:
    static constexpr float kStep = 1.0F / 1440; // from silence to full in 30 ms at 48000 Hz

    static_assert(std::atomic<float>::is_always_lock_free);
    std::atomic<float> wanted_;
    float now_;
};

} // namespace musica::output
