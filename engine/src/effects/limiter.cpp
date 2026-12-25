#include "effects/limiter.h"

#include <algorithm>
#include <cmath>
#include <utility>

namespace musica::effects {

namespace {

constexpr float kMost = 0.891F;  // -1 dB. What is left is for players that change the format
constexpr double kReturn = 0.15; // seconds

} // namespace

Limiter::Limiter(int rate) : back_(1 - std::exp(-1 / (kReturn * rate))) { silence(); }

void Limiter::silence() {
    for (auto& crest : crest_) crest.silence();
    needs_.clear();
    recent_.fill(0);
    sum_ = 0;
    held_ = 1;
    now_ = 0;
    before_.fill(0);
    gains_.fill(1);
    least_ = 1;
}

void Limiter::run(float* sound) {
    for (size_t i = 0; i < size_t(kLate); ++i, ++now_) {
        const float peak = std::max(crest_[0].next(sound[2 * i]), crest_[1].next(sound[(2 * i) + 1]));
        const float need = peak > kMost ? kMost / peak : 1.0F;
        while (!needs_.empty() && needs_.back().gain >= need) needs_.pop_back();
        needs_.push_back({now_, need});
        if (needs_.front().at <= now_ - kWindow) needs_.pop_front();
        held_ = std::min(double(needs_.front().gain), held_ + (back_ * (1 - held_)));
        // The mean of the last values goes down in a straight line and arrives in time. It is kept as
        // what is missing from 1, so that nothing at all happens to music that is not too loud.
        const double less = held_ > 0.999999 ? 0 : 1 - held_;
        auto& place = recent_[size_t(now_ % kSmooth)];
        sum_ += less - place;
        place = less;
        if (less == 0 && sum_ < 1e-7) sum_ = 0;
        gains_[i] = float(1 - (sum_ / kSmooth));
        for (size_t side = 0; side < 2; ++side)
            sound[(2 * i) + side] = std::exchange(before_[(2 * i) + side], sound[(2 * i) + side]) * gains_[i];
        least_ = std::min(least_, gains_[i]);
    }
}

} // namespace musica::effects
