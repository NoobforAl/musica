// The numbers come from the strings of the Salamander piano: how far their overtones are from
// those of an ideal string, and how long they ring. How loud the hum is was fitted to recordings
// of the same notes without and with the pedal, from Lehtonen, Penttinen, Rauhala and Välimäki,
// "Analysis and modeling of piano sustain-pedal effects", J. Acoust. Soc. Am. 122(3), 2007.
#include "effects/strings.h"

#include <algorithm>
#include <cmath>
#include <numbers>
#include <random>

namespace musica::effects {

namespace {

constexpr int kFirst = 21, kLast = 88; // MIDI keys. Higher strings have no dampers and are always free
constexpr int kOvertones = 40;
constexpr double kTop = 6000;     // hertz
constexpr double kAmount = 0.94;  // of the hum. 1 is as measured, and this was chosen by listening
constexpr double kOpening = 0.03; // seconds until the dampers have left the strings
constexpr double kDamping = 0.06; // seconds in which a damper takes away two thirds

// Decibels at 62.5, 125, 250 ... 8000 Hz.
constexpr std::array kLevels = {-23.5, -23.5, -25.0, -21.9, -27.2, -29.4, -23.2, -23.2};

double cubic(const std::array<double, 4>& c, double x) { return (((((c[0] * x) + c[1]) * x) + c[2]) * x) + c[3]; }

// How far a string of a piano is tuned from the plain scale, in cents.
double stretched(int key) { return cubic({2.3975e-4, -4.01608e-2, 2.3898185, -51.426748}, key); }

// How stiff a string is, which makes its overtones higher.
double stiffness(int key) { return std::exp(cubic({-3.650817e-5, 7.4465778e-3, -0.408245984, -2.650007912}, key)); }

// Seconds until a tone has died away (60 dB).
double ringing(double hertz) { return 20 / (1 + std::pow(hertz / 2200, 1.6)); }

double loudness(double hertz) {
    const double place = std::clamp(std::log2(hertz / 62.5), 0.0, double(kLevels.size() - 1));
    const auto below = std::min(size_t(place), kLevels.size() - 2);
    const double part = place - double(below);
    return std::pow(10, ((kLevels[below] * (1 - part)) + (kLevels[below + 1] * part)) / 20);
}

} // namespace

Strings::Strings(int rate)
    : opening_(float(1 / (kOpening * rate))),
      damped_(float(std::exp(-1 / (kDamping * rate)))),
      quiet_(std::int64_t(kDamping * 20 * rate)) {
    // No two strings are alike. The same numbers each time, so the same music sounds the same.
    std::mt19937 dice(7); // NOLINT(bugprone-random-generator-seed)
    const auto between = [&](double low, double high) { return low + ((high - low) * double(dice()) / 4294967296.0); };
    size_t count = 0;
    for (int key = kFirst; key <= kLast; ++key) {
        const double hertz = 440 * std::exp2(((key - 69) / 12.0) + (stretched(key) / 1200));
        const double stiff = stiffness(key);
        const double side = ((double(key - kFirst) / (kLast - kFirst)) * 1.2) - 0.6; // the low strings are on the left
        for (int n = 1; n <= kOvertones; ++n) {
            const double tone = n * hertz * std::sqrt((1 + (stiff * n * n)) / (1 + stiff));
            if (tone > std::min(kTop, rate * 0.45)) break;
            for (const double cents : {-0.35, 0.4}) { // the strings of one key are never quite equal
                if (count % kTogether == 0) bells_.emplace_back();
                auto& bells = bells_.back();
                const size_t i = count++ % kTogether;
                const double turn = 2 * std::numbers::pi * tone * std::exp2(cents / 1200) / rate;
                const double left = std::exp(-std::log(1000.0) / (ringing(tone) * between(0.6, 1.15) * rate));
                bells.turnX[i] = float(left * std::cos(turn));
                bells.turnY[i] = float(left * std::sin(turn));
                bells.push[i] = float(kAmount * loudness(tone) * between(0.5, 1) * std::sqrt(48000.0) / (20.0 * rate));
                const double wide = between(-0.6, 0.6); // the sides do not hear it at the same moment
                bells.leftX[i] = float(std::sin(wide) * std::sqrt((1 - side) / 2));
                bells.leftY[i] = float(std::cos(wide) * std::sqrt((1 - side) / 2));
                bells.rightX[i] = float(-std::sin(wide) * std::sqrt((1 + side) / 2));
                bells.rightY[i] = float(std::cos(wide) * std::sqrt((1 + side) / 2));
            }
        }
    }
}

void Strings::pedal(int offset, bool down) { moves_.push_back({offset, down}); }

void Strings::silence(bool down) {
    for (auto& bells : bells_) {
        bells.x.fill(0);
        bells.y.fill(0);
    }
    moves_.clear();
    down_ = down;
    open_ = down ? 1.0F : 0.0F;
    still_ = !down;
}

void Strings::run(float* left, float* right, int frames) {
    int at = 0;
    for (const auto& move : moves_) {
        const int to = std::clamp(move.offset, at, frames);
        hum(left + at, right + at, to - at);
        at = to;
        if (move.down == down_) continue;
        down_ = move.down;
        up_ = 0;
        if (down_) still_ = false;
        else open_ = 0;
    }
    moves_.clear();
    hum(left + at, right + at, frames - at);
}

void Strings::hum(float* left, float* right, int frames) {
    if (still_ || frames <= 0) return;
    const auto size = size_t(frames);
    in_.resize(size);
    sumLeft_.assign(size, {});
    sumRight_.assign(size, {});
    for (size_t i = 0; i < size; ++i) {
        if (down_) open_ = std::min(1.0F, open_ + opening_);
        in_[i] = open_ * (left[i] + right[i]) / 2;
    }
    const float keep = down_ ? 1 : damped_;
    for (auto& bells : bells_) {
        Bells now = bells;
        for (size_t k = 0; k < kTogether; ++k) {
            now.turnX[k] *= keep;
            now.turnY[k] *= keep;
        }
        for (size_t i = 0; i < size; ++i) {
            Lane x, toLeft = sumLeft_[i], toRight = sumRight_[i];
            for (size_t k = 0; k < kTogether; ++k) {
                x[k] = ((now.x[k] * now.turnX[k]) - (now.y[k] * now.turnY[k])) + (in_[i] * now.push[k]);
                now.y[k] = (now.x[k] * now.turnY[k]) + (now.y[k] * now.turnX[k]);
                now.x[k] = x[k];
                toLeft[k] += (x[k] * now.leftX[k]) + (now.y[k] * now.leftY[k]);
                toRight[k] += (x[k] * now.rightX[k]) + (now.y[k] * now.rightY[k]);
            }
            sumLeft_[i] = toLeft;
            sumRight_[i] = toRight;
        }
        bells.x = now.x;
        bells.y = now.y;
    }
    for (size_t i = 0; i < size; ++i)
        for (size_t k = 0; k < kTogether; ++k) {
            left[i] += sumLeft_[i][k];
            right[i] += sumRight_[i][k];
        }
    if (down_) return;
    up_ += frames;
    if (up_ >= quiet_) silence(false);
}

} // namespace musica::effects
