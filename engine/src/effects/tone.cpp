#include "effects/tone.h"

#include <algorithm>
#include <cmath>
#include <cstdint>
#include <numbers>

namespace musica::effects {

namespace {

constexpr double kBass = 200, kMiddle = 1000, kTreble = 4000; // hertz

enum class Kind : std::uint8_t { low, peak, high };

// The usual formulas for tone knobs, from the Audio EQ Cookbook by Robert Bristow-Johnson.
Filter::Shape knob(Kind kind, double hertz, double decibels, int rate) {
    const double a = std::pow(10, decibels / 40);
    const double w = 2 * std::numbers::pi * std::min(hertz, rate * 0.45) / rate;
    const double c = std::cos(w);
    if (kind == Kind::peak) {
        const double alpha = std::sin(w) / (2 * 0.7);
        const double all = 1 + (alpha / a);
        return {(1 + (alpha * a)) / all, -2 * c / all, (1 - (alpha * a)) / all, -2 * c / all, (1 - (alpha / a)) / all};
    }
    const double root = 2 * std::sqrt(a) * std::sin(w) / std::numbers::sqrt2;
    const double s = kind == Kind::low ? 1 : -1; // the high knob is the low one in a mirror
    const double all = (a + 1) + (s * (a - 1) * c) + root;
    return {a * ((a + 1) - (s * (a - 1) * c) + root) / all, s * 2 * a * ((a - 1) - (s * (a + 1) * c)) / all,
            a * ((a + 1) - (s * (a - 1) * c) - root) / all, -s * 2 * ((a - 1) + (s * (a + 1) * c)) / all,
            ((a + 1) + (s * (a - 1) * c) - root) / all};
}

// How much of the way is done in one sample.
double pace(double seconds, int rate) { return 1 - std::exp(-1 / (seconds * rate)); }

constexpr double kUsual = -30;  // dB; about how loud one player is at mf. This stays as it is
constexpr double kQuiet = -60;  // dB; what is softer is the end of a note, and must not grow
constexpr double kMost = 12;    // dB; the most that is added or taken away
constexpr double kReach = 0.75; // how much of the difference goes at 100%

} // namespace

Tone::Tone(float bass, float middle, float treble, int rate)
    : filters_{Filter(knob(Kind::low, kBass, bass, rate)), Filter(knob(Kind::peak, kMiddle, middle, rate)),
               Filter(knob(Kind::high, kTreble, treble, rate))},
      used_{bass != 0, middle != 0, treble != 0} {}

void Tone::set(float bass, float middle, float treble, int rate) {
    filters_[0].set(knob(Kind::low, kBass, bass, rate));
    filters_[1].set(knob(Kind::peak, kMiddle, middle, rate));
    filters_[2].set(knob(Kind::high, kTreble, treble, rate));
    used_ = {true, true, true};
}

void Tone::run(float* left, float* right, int frames) {
    for (size_t k = 0; k < filters_.size(); ++k) {
        if (!used_[k]) continue;
        for (int i = 0; i < frames; ++i) {
            left[i] = float(filters_[k].run(0, left[i]));
            right[i] = float(filters_[k].run(1, right[i]));
        }
    }
}

void Tone::silence() {
    for (auto& filter : filters_) filter.silence();
}

Even::Even(float amount, float gain, int rate)
    : amount_(amount),
      before_(double(gain) * gain),
      hear_(pace(0.02, rate)),
      down_(pace(0.01, rate)),
      up_(pace(0.25, rate)) {}

void Even::run(float* left, float* right, int frames) {
    if (amount_ <= 0) return;
    for (int i = 0; i < frames; ++i) {
        const double now = ((double(left[i]) * left[i]) + (double(right[i]) * right[i])) / 2;
        power_ += hear_ * (now - power_);
        const double level = 10 * std::log10((power_ * before_) + 1e-12);
        double wanted = std::clamp((kUsual - level) * kReach * amount_, -kMost, kMost);
        // Below kQuiet, what was added goes away again, so that the room of a recording stays quiet.
        if (level < kQuiet) wanted = std::max(0.0, wanted - (2 * (kQuiet - level)));
        gain_ += (wanted < gain_ ? down_ : up_) * (wanted - gain_);
        const auto gain = float(std::pow(10, gain_ / 20));
        left[i] *= gain;
        right[i] *= gain;
    }
}

void Even::silence() { power_ = gain_ = 0; }

} // namespace musica::effects
