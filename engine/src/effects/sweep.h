// A filter whose frequency may change at any moment without a click: 12 dB for each octave.
// It is the state variable filter in the form of Andrew Simper.
#pragma once

#include <algorithm>
#include <array>
#include <cmath>
#include <numbers>

namespace musica::effects {

class Sweep {
public:
    // sharp makes the sound stronger just at the border: 0 is flat, 1 almost whistles.
    void set(double hertz, double sharp, int rate) {
        const double g = std::tan(std::numbers::pi * std::min(hertz, rate * 0.49) / rate);
        k_ = std::numbers::sqrt2 * (1 - (0.95 * sharp));
        a1_ = 1 / (1 + (g * (g + k_)));
        a2_ = g * a1_;
        a3_ = g * a2_;
    }

    double low(size_t side, double in) { return run(side, in)[1]; }
    double high(size_t side, double in) {
        const auto [band, low] = run(side, in);
        return in - (k_ * band) - low;
    }

    // Louder or softer around a frequency, about an octave wide.
    void bell(double hertz, double decibels, int rate) {
        const double a = std::pow(10, decibels / 40);
        const double g = std::tan(std::numbers::pi * std::min(hertz, rate * 0.49) / rate);
        k_ = 1 / a;
        a1_ = 1 / (1 + (g * (g + k_)));
        a2_ = g * a1_;
        a3_ = g * a2_;
        more_ = k_ * ((a * a) - 1);
    }
    double peak(size_t side, double in) { return in + (more_ * run(side, in)[0]); }

    void silence() { state_ = {}; }

private:
    std::array<double, 2> run(size_t side, double in) {
        auto& [one, two] = state_[side];
        const double v3 = in - two;
        const double band = (a1_ * one) + (a2_ * v3);
        const double low = two + (a2_ * one) + (a3_ * v3);
        one = (2 * band) - one;
        two = (2 * low) - two;
        return {band, low};
    }

    double k_ = 0, a1_ = 0, a2_ = 0, a3_ = 0, more_ = 0;
    std::array<std::array<double, 2>, 2> state_{};
};

} // namespace musica::effects
