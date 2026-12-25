// A feedback delay network. Every line hears all the others, so the echoes soon become too
// many to tell apart. Blurring the sound before it enters makes that happen from the start.
#include "effects/room.h"

#include <algorithm>
#include <cmath>
#include <numbers>

namespace musica::effects {

namespace {

// Lengths in milliseconds. They share no common factor, or some tones would ring.
constexpr std::array kLengths = {23.3, 26.9, 29.7, 32.3, 35.9, 38.3, 41.1, 44.9,
                                 47.9, 51.7, 55.3, 59.9, 64.1, 68.9, 74.3, 79.7};
constexpr std::array<std::array<double, 4>, 2> kBlurLengths = {{{4.77, 3.59, 12.73, 9.31}, {4.93, 3.41, 11.97, 9.89}}};
constexpr std::array kBlurAmounts = {0.7F, 0.7F, 0.6F, 0.6F};
// The air of a real room moves, so no tone can ring for long. Each line changes its length by a
// few samples and back, which changes the pitch by less than one cent.
constexpr double kMove = 0.00012;  // seconds
constexpr double kSlowest = 0.31;  // times in a second; every line has its own
constexpr int kStep = 64;          // samples in which a line moves evenly
constexpr double kBefore = 0.012;  // seconds; the blur adds about as much again
constexpr double kDeep = 250.0;    // hertz; lower sounds stay out of the room
constexpr double kBright = 5000.0; // hertz; air and walls swallow what is higher twice as fast

// Every line gets a part of all the others, and nothing is lost: a Hadamard matrix.
template <size_t N> void share(std::array<float, N>& x) {
    for (size_t half = 1; half < N; half *= 2) {
        for (size_t i = 0; i < N; i += half * 2) {
            for (size_t k = i; k < i + half; ++k) {
                const float a = x[k], b = x[k + half];
                x[k] = a + b;
                x[k + half] = a - b;
            }
        }
    }
    const float scale = 1 / std::sqrt(float(N));
    for (auto& value : x) value *= scale;
}

// How much of the last value a filter must keep, so that at kBright only `left` of a tone passes.
double dullness(double left, int rate) {
    const double c = std::cos(2 * std::numbers::pi * std::min(kBright, rate * 0.45) / rate);
    const double g = left * left;
    // (1-p)^2 = g (1 - 2pc + p^2), solved for p between 0 and 1.
    const double half = (1 - (g * c)) / (1 - g);
    return half - std::sqrt((half * half) - 1);
}

} // namespace

Room::Room(float seconds, float amount, int rate)
    : before_(std::max<size_t>(1, size_t(kBefore * rate)) * 2),
      move_(float(std::min(kMove * rate, 20.0))),
      deep_(float(1 - std::exp(-2 * std::numbers::pi * kDeep / rate))) {
    double left = 0;
    for (size_t i = 0; i < kLines; ++i) {
        auto& line = lines_[i];
        const double length = kLengths[i] / 1000;
        line.echo.resize(std::max<size_t>(1, size_t(length * rate)));
        line.pace = 2 * std::numbers::pi * (kSlowest + (0.037 * double(i))) / rate;
        line.turn = double(i);
        line.keep = float(std::pow(0.001, length / seconds));
        line.dull = float(dullness(std::min(0.9999, double(line.keep)), rate));
        left += double(line.keep) * line.keep / kLines;
    }
    for (size_t side = 0; side < 2; ++side) {
        for (size_t i = 0; i < kBlurs; ++i) {
            blurs_[side][i].echo.resize(std::max<size_t>(1, size_t(kBlurLengths[side][i] / 1000 * rate)));
            blurs_[side][i].amount = kBlurAmounts[i];
        }
    }
    // The echoes of a held sound add up until as much is lost as comes in.
    level_ = amount * float(std::sqrt((1 - left) * 2 / kLines));
}

void Room::add(const float* sound, float* out, int frames) {
    for (int from = 0; from < frames; from += kStep) {
        const int count = std::min(kStep, frames - from);
        std::array<float, kLines> steps{};
        for (size_t k = 0; k < kLines; ++k) {
            auto& line = lines_[k];
            line.turn = std::fmod(line.turn + (line.pace * count), 2 * std::numbers::pi);
            steps[k] = (move_ * float(1 + std::sin(line.turn)) - line.early) / float(count);
        }
        add(sound + (size_t(from) * 2), out + (size_t(from) * 2), count, steps);
    }
}

void Room::add(const float* sound, float* out, int frames, std::array<float, kLines>& steps) {
    for (int i = 0; i < frames; ++i) {
        const float* now = sound + (size_t(i) * 2);
        float* early = before_.data() + beforeAt_;
        std::array<float, 2> in{early[0], early[1]};
        for (size_t side = 0; side < 2; ++side) {
            lows_[side] += deep_ * (now[side] - lows_[side]);
            early[side] = now[side] - lows_[side];
            for (auto& blur : blurs_[side]) {
                const float old = blur.echo[blur.at];
                const float fresh = in[side] + (blur.amount * old);
                blur.echo[blur.at] = fresh;
                in[side] = old - (blur.amount * fresh);
                if (++blur.at == blur.echo.size()) blur.at = 0;
            }
        }
        beforeAt_ = (beforeAt_ + 2) % before_.size();

        std::array<float, kLines> heard{};
        std::array<float, 2> sum{};
        for (size_t k = 0; k < kLines; ++k) {
            auto& line = lines_[k];
            line.early += steps[k];
            const auto whole = size_t(line.early);
            const float part = line.early - float(whole);
            const size_t size = line.echo.size();
            const size_t a = line.at + whole < size ? line.at + whole : line.at + whole - size;
            const size_t b = a + 1 < size ? a + 1 : 0;
            const float now = line.echo[a] + (part * (line.echo[b] - line.echo[a]));
            line.last = now + (line.dull * (line.last - now));
            heard[k] = line.last * line.keep;
            sum[k % 2] += (k / 2) % 2 == 0 ? heard[k] : -heard[k];
        }
        share(heard);
        for (size_t k = 0; k < kLines; ++k) {
            auto& line = lines_[k];
            line.echo[line.at] = heard[k] + ((k / 4) % 2 == 0 ? in[k % 2] : -in[k % 2]);
            if (++line.at == line.echo.size()) line.at = 0;
        }
        out[size_t(i) * 2] += level_ * sum[0];
        out[(size_t(i) * 2) + 1] += level_ * sum[1];
    }
}

void Room::silence() {
    std::fill(before_.begin(), before_.end(), 0.0F);
    lows_ = {};
    for (auto& side : blurs_)
        for (auto& blur : side) std::fill(blur.echo.begin(), blur.echo.end(), 0.0F);
    for (auto& line : lines_) {
        std::fill(line.echo.begin(), line.echo.end(), 0.0F);
        line.last = line.early = 0;
        line.turn = double(&line - lines_.data());
    }
}

} // namespace musica::effects
