// A feedback delay network. Every line hears all the others, so the echoes soon become too
// many to tell apart.
#include "effects/room.h"

#include <algorithm>
#include <cmath>
#include <numbers>

namespace muse::effects {

namespace {

// Lengths in milliseconds. They share no common factor, or some tones would ring.
constexpr std::array kLengths = {29.7, 37.1, 41.1, 43.7, 53.3, 61.9, 71.3, 79.7};
constexpr double kBefore = 0.018;  // seconds
constexpr double kDeep = 250.0;    // hertz; lower sounds stay out of the room
constexpr double kBright = 4500.0; // hertz; air and walls swallow what is higher

} // namespace

Room::Room(float seconds, float amount, int rate)
    : before_(size_t(kBefore * rate) * 2),
      soften_(float(1 - std::exp(-2 * std::numbers::pi * kBright / rate))),
      deep_(float(1 - std::exp(-2 * std::numbers::pi * kDeep / rate))) {
    double left = 0;
    for (size_t i = 0; i < kLines; ++i) {
        auto& line = lines_[i];
        const double length = kLengths[i] / 1000;
        line.echo.resize(size_t(length * rate));
        line.keep = float(std::pow(0.001, length / seconds));
        left += double(line.keep) * line.keep / kLines;
    }
    // The echoes of a held sound add up until as much is lost as comes in.
    level_ = amount * float(std::sqrt((1 - left) * 2 / kLines));
}

void Room::add(float* sound, int frames) {
    for (int i = 0; i < frames; ++i) {
        float* now = sound + (size_t(i) * 2);
        float* early = before_.data() + beforeAt_;
        std::array<float, 2> in{early[0], early[1]};
        for (size_t side = 0; side < 2; ++side) {
            lows_[side] += deep_ * (now[side] - lows_[side]);
            early[side] = now[side] - lows_[side];
        }
        beforeAt_ = (beforeAt_ + 2) % before_.size();

        std::array<float, kLines> heard{};
        float sum = 0;
        for (size_t k = 0; k < kLines; ++k) {
            auto& line = lines_[k];
            line.dull += soften_ * (line.echo[line.at] - line.dull);
            heard[k] = line.dull * line.keep;
            sum += heard[k];
        }
        for (size_t k = 0; k < kLines; ++k) {
            auto& line = lines_[k];
            line.echo[line.at] = in[k % 2] + heard[k] - (sum * 2 / kLines);
            line.at = (line.at + 1) % line.echo.size();
        }
        now[0] += level_ * (heard[0] - heard[2] + heard[4] - heard[6]);
        now[1] += level_ * (heard[1] - heard[3] + heard[5] - heard[7]);
    }
}

void Room::silence() {
    std::fill(before_.begin(), before_.end(), 0.0F);
    lows_ = {};
    for (auto& line : lines_) {
        std::fill(line.echo.begin(), line.echo.end(), 0.0F);
        line.dull = 0;
    }
}

} // namespace muse::effects
