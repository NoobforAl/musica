#include "listen/notes.h"

#include <algorithm>
#include <cmath>
#include <tuple>

namespace musica::listen {
namespace {

constexpr double kStart = 0.5; // how sure a start must be
constexpr double kSound = 0.3; // how sure a sound must be to go on
constexpr int kGap = 11;       // frames that a note may be weaker without ending

// The windows of the model do not fit its frames exactly, so the times are moved a little.
// The last number is from Basic Pitch, which found it by trying.
double secondsAt(int frame) {
    const double offset = double(kHop) / kRate * (kWindowFrames - double(kWindow) / kHop) + 0.0018;
    const int windows = frame / kWindowFrames;
    return double(frame) * kHop / kRate - offset * windows;
}

class Finder {
public:
    Finder(const Heard& heard, int shortest)
        : heard_(heard), left_(heard.sounding), frames_(int(heard.frames())), shortest_(shortest) {}

    std::vector<Note> find() {
        fromStarts();
        fromRest();
        std::sort(notes_.begin(), notes_.end(),
                  [](const Note& a, const Note& b) { return std::tie(a.from, a.key) < std::tie(b.from, b.key); });
        return std::move(notes_);
    }

private:
    static size_t at(int frame, int key) { return size_t(frame) * kKeys + size_t(key); }

    // The starts that the model gave, and places where a sound quickly gets stronger.
    std::vector<double> starts() const {
        std::vector<double> rise(heard_.sounding.size());
        double steepest = 0;
        for (int f = 2; f < frames_; ++f)
            for (int k = 0; k < kKeys; ++k) {
                const double now = heard_.sounding[at(f, k)];
                const double by = std::min(now - heard_.sounding[at(f - 1, k)], now - heard_.sounding[at(f - 2, k)]);
                rise[at(f, k)] = std::max(0.0, by);
                steepest = std::max(steepest, by);
            }
        const double most = *std::max_element(heard_.starting.begin(), heard_.starting.end());
        for (size_t i = 0; i < rise.size(); ++i)
            rise[i] = std::max(double(heard_.starting[i]), steepest > 0 ? most * rise[i] / steepest : 0.0);
        return rise;
    }

    // A part of a sound is used only once. The keys beside it are only its echo.
    void use(int frame, int key) {
        for (int k = std::max(0, key - 1); k <= std::min(kKeys - 1, key + 1); ++k) left_[at(frame, k)] = 0;
    }

    void add(int from, int to, int key) {
        if (to - from <= shortest_) return;
        double sum = 0;
        for (int f = from; f < to; ++f) sum += heard_.sounding[at(f, key)];
        double attack = 0; // the surest place can be one frame away
        for (int f = std::max(0, from - 1); f <= from + 1; ++f)
            attack = std::max(attack, double(heard_.starting[at(f, key)]));
        notes_.push_back({secondsAt(from), secondsAt(to), key + kLowest, sum / (to - from), attack});
    }

    // The latest start comes first, so that a note ends where the same key starts again.
    void fromStarts() {
        const std::vector<double> sure = starts();
        for (int f = frames_ - 2; f > 0; --f)
            for (int k = kKeys - 1; k >= 0; --k) {
                const double here = sure[at(f, k)];
                if (here < kStart || here <= sure[at(f - 1, k)] || here <= sure[at(f + 1, k)]) continue;
                int end = f + 1, weak = 0;
                for (; end < frames_ - 1 && weak < kGap; ++end) weak = left_[at(end, k)] < kSound ? weak + 1 : 0;
                end -= weak;
                if (end - f <= shortest_) continue;
                for (int i = f; i < end; ++i) use(i, k);
                add(f, end, k);
            }
    }

    // What still sounds has no clear start, like a singer who slides into a note. The surest
    // place comes first, and the note grows from there to both sides.
    void fromRest() {
        std::vector<size_t> places;
        for (size_t i = 0; i < left_.size(); ++i)
            if (left_[i] > kSound) places.push_back(i);
        std::stable_sort(places.begin(), places.end(), [&](size_t a, size_t b) { return left_[a] > left_[b]; });
        for (const size_t place : places) {
            if (left_[place] == 0) continue; // it belongs to a note by now
            const int middle = int(place / kKeys), k = int(place % kKeys);
            left_[place] = 0;
            int to = middle + 1, weak = 0;
            for (; to < frames_ - 1 && weak < kGap; ++to) {
                weak = left_[at(to, k)] < kSound ? weak + 1 : 0;
                use(to, k);
            }
            to -= 1 + weak;
            int from = middle - 1;
            for (weak = 0; from > 0 && weak < kGap; --from) {
                weak = left_[at(from, k)] < kSound ? weak + 1 : 0;
                use(from, k);
            }
            add(from + 1 + weak, to, k);
        }
    }

    const Heard& heard_;
    std::vector<float> left_; // how much of the sound no note has used
    int frames_, shortest_;
    std::vector<Note> notes_;
};

} // namespace

std::vector<Note> findNotes(const Heard& heard, double shortest) {
    if (heard.frames() < 3 || heard.starting.size() != heard.sounding.size()) return {};
    return Finder(heard, int(std::lround(shortest / 1000 * kRate / kHop))).find();
}

} // namespace musica::listen
