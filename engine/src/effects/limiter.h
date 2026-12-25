// Turns the music down for a moment where it would be too loud for a file or a speaker. It
// looks ahead, so it is never late and never distorts.
#pragma once

#include <array>
#include <cstdint>
#include <deque>
#include <vector>

#include "effects/loudness.h"

namespace musica::effects {

class Limiter {
public:
    // How many samples later the sound comes out.
    static constexpr int kLate = 256;

    explicit Limiter(int rate);

    // Changes kLate samples of left and right, which take turns, into the ones before them.
    void run(float* sound);

    // How much each of those samples was turned down; 1 is not at all.
    const std::array<float, kLate>& gains() const { return gains_; }

    // The most that anything was turned down; 1 is not at all.
    float least() const { return least_; }

    void silence();

private:
    static constexpr std::int64_t kSmooth = 240;
    static constexpr std::int64_t kWindow = kSmooth + 12;

    struct Need {
        std::int64_t at;
        float gain;
    };

    std::array<Crest, 2> crest_;
    std::deque<Need> needs_; // of the last kWindow samples, the smallest first
    std::array<double, kSmooth> recent_{};
    double sum_ = 0;
    double held_ = 1;
    double back_; // how fast the music comes back
    std::int64_t now_ = 0;
    std::array<float, size_t(kLate) * 2> before_{};
    std::array<float, kLate> gains_{};
    float least_ = 1;
};

} // namespace musica::effects
