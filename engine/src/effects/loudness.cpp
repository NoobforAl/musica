#include "effects/loudness.h"

#include <algorithm>
#include <cmath>
#include <numbers>

namespace musica::effects {

namespace {

constexpr size_t kBetween = 4; // places looked at for each sample
constexpr size_t kTaps = 12;

// Weights for the places between two samples: a sine cardinal that ends softly.
std::array<std::array<float, kTaps>, kBetween> weights() {
    std::array<std::array<float, kTaps>, kBetween> out{};
    for (size_t place = 0; place < kBetween; ++place) {
        double sum = 0;
        std::array<double, kTaps> row{};
        for (size_t i = 0; i < kTaps; ++i) {
            // last_ holds the oldest sample first, so the wanted place is after sample 5.
            const double x = double(i) - 5 - (double(place) / kBetween);
            const double sinc = x == 0 ? 1 : std::sin(std::numbers::pi * x) / (std::numbers::pi * x);
            const double window = std::pow(std::cos(std::numbers::pi * x / 13), 2);
            row[i] = sinc * window;
            sum += row[i];
        }
        for (size_t i = 0; i < kTaps; ++i) out[place][i] = float(row[i] / sum);
    }
    return out;
}

const std::array<std::array<float, kTaps>, kBetween> kWeights = weights();

// The two filters of BS.1770 for any sample rate: the head, and what the ear does not hear.
Filter::Shape head(int rate) {
    const double k = std::tan(std::numbers::pi * 1681.974450955533 / rate);
    const double q = 0.7071752369554196;
    const double high = std::pow(10, 3.999843853973347 / 20);
    const double band = std::pow(high, 0.4996667741545416);
    const double all = 1 + (k / q) + (k * k);
    return {(high + (band * k / q) + (k * k)) / all, 2 * ((k * k) - high) / all,
            (high - (band * k / q) + (k * k)) / all, 2 * ((k * k) - 1) / all, (1 - (k / q) + (k * k)) / all};
}

Filter::Shape low(int rate) {
    const double k = std::tan(std::numbers::pi * 38.13547087602444 / rate);
    const double q = 0.5003270373238773;
    const double all = 1 + (k / q) + (k * k);
    return {1, -2, 1, 2 * ((k * k) - 1) / all, (1 - (k / q) + (k * k)) / all};
}

double units(double power) { return -0.691 + (10 * std::log10(power + 1e-20)); }

} // namespace

float Crest::next(float sample) {
    last_[at_] = last_[at_ + kLength] = sample;
    at_ = (at_ + 1) % kLength;
    const float* x = last_.data() + at_;
    float most = 0;
    for (const auto& row : kWeights) {
        float value = 0;
        for (size_t i = 0; i < kLength; ++i) value += row[i] * x[i];
        most = std::max(most, std::abs(value));
    }
    return most;
}

void Crest::silence() { last_ = {}; }

Loudness::Loudness(int rate, bool peaks)
    : ear_{Filter(head(rate)), Filter(low(rate))}, step_(std::max(1, rate / 10)), peaks_(peaks) {}

void Loudness::hear(const float* sound, int frames) {
    for (int i = 0; i < frames; ++i) {
        for (size_t side = 0; side < 2; ++side) {
            const float now = sound[(size_t(i) * 2) + side];
            if (peaks_) peak_ = std::max(peak_, crest_[side].next(now));
            const double x = ear_[1].run(side, ear_[0].run(side, now));
            sum_ += x * x;
        }
        if (++heard_ % step_ != 0) continue;
        powers_.push_back(sum_ / double(step_));
        sum_ = 0;
        double place = 0;
        const size_t from = powers_.size() - std::min(powers_.size(), kPlace);
        for (size_t k = from; k < powers_.size(); ++k) place += powers_[k];
        if (place > most_ * 1.0001) {
            most_ = place;
            loudestAt_ = std::int64_t(from) * step_;
        }
    }
}

double Loudness::whole() const {
    std::vector<double> blocks;
    for (size_t i = kSteps; i <= powers_.size(); ++i) {
        double sum = 0;
        for (size_t k = i - kSteps; k < i; ++k) sum += powers_[k];
        blocks.push_back(sum / kSteps);
    }
    // Rests do not count: first what is nearly silent, then what is much softer than the rest.
    double gate = -70;
    for (int round = 0; round < 2; ++round) {
        double sum = 0;
        size_t count = 0;
        for (const double block : blocks) {
            if (units(block) <= gate) continue;
            sum += block;
            ++count;
        }
        if (count == 0) return units(0);
        if (round == 1) return units(sum / double(count));
        gate = units(sum / double(count)) - 10;
    }
    return gate;
}

} // namespace musica::effects
