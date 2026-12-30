// The last step of all music, for speakers and files: nothing may be too loud.
#pragma once

#include <array>
#include <functional>
#include <vector>

#include "effects/limiter.h"
#include "voices/instrument.h"

namespace musica::schedule {

constexpr int kBlock = voices::kBlock;

// Left and right take turns.
using Block = std::array<float, size_t(kBlock) * 2>;

class Master {
public:
    // Makes the next block of everything, and of each player if they are wanted alone. Returns
    // false once the music has ended.
    using Next = std::function<bool(Block& all, std::vector<Block>& alone)>;

    Master(int rate, size_t players);

    // Writes the next block of the finished sound, or returns false after the last one.
    bool block(const Next& next, float* out);

    // What each player did in that block. All of them together are exactly what block wrote.
    const std::vector<Block>& alone() const { return now_; }

    // The most that the loudest moments were turned down; 1 is not at all.
    float least() const { return limiter_.least(); }

    void silence();

private:
    effects::Limiter limiter_;
    std::vector<Block> now_, after_; // the limiter is one block late, so the players must wait
    bool started_ = false;
    bool more_ = true;
};

} // namespace musica::schedule
