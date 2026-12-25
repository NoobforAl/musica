// Small tools for checking sound in tests.
#pragma once

#include <algorithm>
#include <cmath>
#include <numbers>
#include <vector>

namespace test {

inline std::vector<float> sine(double hz, int rate, double seconds, double level = 0.5) {
    std::vector<float> out(size_t(rate * seconds));
    for (size_t i = 0; i < out.size(); ++i)
        out[i] = float(level * std::sin(2 * std::numbers::pi * hz * double(i) / rate));
    return out;
}

inline double peak(const std::vector<float>& x) {
    double out = 0;
    for (const float v : x) out = std::max(out, double(std::abs(v)));
    return out;
}

// The pitch of a simple tone, from the time between its first and last rising zero.
inline double pitch(const std::vector<float>& x, int rate) {
    double first = -1, last = -1;
    int cycles = -1;
    for (size_t i = 1; i < x.size(); ++i) {
        if (!(x[i - 1] < 0 && x[i] >= 0)) continue;
        const double at = double(i) - x[i] / double(x[i] - x[i - 1]);
        if (first < 0) first = at;
        last = at;
        ++cycles;
    }
    return cycles > 0 ? cycles * rate / (last - first) : 0;
}

// Distance between two pitches in cents. 100 cents is one semitone.
inline double cents(double a, double b) { return 1200 * std::log2(a / b); }

// Everything that is not the pure tone, in decibels below it. Lower is cleaner.
inline double residue(const std::vector<float>& x, double hz, int rate) {
    double ss = 0, cc = 0, sc = 0, xs = 0, xc = 0, total = 0;
    auto angle = [&](size_t i) { return 2 * std::numbers::pi * hz * double(i) / rate; };
    for (size_t i = 0; i < x.size(); ++i) {
        const double s = std::sin(angle(i)), c = std::cos(angle(i));
        ss += s * s, cc += c * c, sc += s * c, xs += x[i] * s, xc += x[i] * c, total += double(x[i]) * x[i];
    }
    const double det = ss * cc - sc * sc;
    const double a = (xs * cc - xc * sc) / det, b = (xc * ss - xs * sc) / det;
    double rest = 0;
    for (size_t i = 0; i < x.size(); ++i) {
        const double e = x[i] - a * std::sin(angle(i)) - b * std::cos(angle(i));
        rest += e * e;
    }
    return 10 * std::log10(rest / total + 1e-20);
}

// The same, but measured at the note's own pitch, up to 0.02 Hz away. Otherwise a tuning error far too
// small to hear counts as noise, and it differs between systems. The tuning has its own check.
inline double noise(const std::vector<float>& x, double hz, int rate) {
    double low = hz - 0.02, high = hz + 0.02;
    for (int i = 0; i < 20; ++i) {
        const double a = low + (high - low) / 3, b = high - (high - low) / 3;
        if (residue(x, a, rate) < residue(x, b, rate)) high = b;
        else low = a;
    }
    return residue(x, (low + high) / 2, rate);
}

} // namespace test
