#include "schedule/master.h"

#include <algorithm>

namespace musica::schedule {

static_assert(effects::Limiter::kLate == kBlock);

Master::Master(int rate, size_t players) : limiter_(rate), now_(players), after_(players) {}

void Master::silence() {
    limiter_.silence();
    started_ = false;
    more_ = true;
}

bool Master::block(const Next& next, float* out) {
    Block all;
    if (!started_) { // the limiter hears one block before it lets the first one out
        started_ = true;
        more_ = next(all, after_);
        if (more_) limiter_.run(all.data());
    }
    if (!more_) return false;
    std::swap(now_, after_);
    more_ = next(all, after_);
    if (!more_) all.fill(0);
    limiter_.run(all.data());
    std::copy(all.begin(), all.end(), out);
    for (auto& player : now_) {
        for (size_t i = 0; i < size_t(kBlock); ++i) {
            player[2 * i] *= limiter_.gains()[i];
            player[(2 * i) + 1] *= limiter_.gains()[i];
        }
    }
    return true;
}

} // namespace musica::schedule
