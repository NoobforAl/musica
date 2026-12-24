#include "schedule/renderer.h"

#include <algorithm>
#include <cmath>
#include <numbers>

namespace muse::schedule {

namespace {

constexpr float kSilent = 0.0001F; // -80 dB
constexpr std::ptrdiff_t kSamples = std::ptrdiff_t(kBlock) * 2;
constexpr int kLongestTail = 10; // seconds that the last notes may ring

} // namespace

Renderer::Renderer(const plan::Plan& plan, int rate)
    : rate_(rate), gain_(plan.gain), end_(plan::frame(plan.length, rate)) {
    if (plan.roomSeconds > 0 && plan.roomAmount > 0) room_.emplace(plan.roomSeconds, plan.roomAmount, rate);
    for (const auto& track : plan.tracks) {
        const bool recorded = !track.sfz.empty();
        // Moving a sound to one side keeps its power the same. In the middle nothing changes.
        const double angle = (track.pan + 1) * std::numbers::pi / 4;
        const double gain = track.gain * (recorded ? track.sfzGain : 1) * std::numbers::sqrt2;
        tracks_.push_back({recorded ? voices::makeSampler(track.sfz, rate) : voices::makeSynth(track.synth, rate),
                           float(gain * std::cos(angle)),
                           float(gain * std::sin(angle)),
                           {},
                           {}});
        for (const auto& point : track.fade) tracks_.back().fade.push_back({plan::frame(point.at, rate), point.gain});
    }
    for (const auto& note : plan.notes) {
        const auto start = plan::frame(note.start, rate);
        const auto end = std::max(start + 1, plan::frame(note.start + note.length, rate));
        auto& events = tracks_[note.track].events;
        events.push_back({start, note.key, note.velocity});
        events.push_back({end, note.key, 0});
    }
    // At the same sample, notes end before others begin.
    for (auto& track : tracks_)
        std::stable_sort(track.events.begin(), track.events.end(), [](const Event& a, const Event& b) {
            return a.at != b.at ? a.at<b.at : (a.velocity == 0)>(b.velocity == 0);
        });
}

void Renderer::seek(plan::Flicks time) {
    position_ = plan::frame(std::max<plan::Flicks>(0, time), rate_);
    quiet_ = 0;
    if (room_) room_->silence();
    for (auto& track : tracks_) {
        track.instrument->silence();
        track.next = size_t(std::partition_point(track.events.begin(), track.events.end(),
                                                 [&](const Event& event) { return event.at < position_; }) -
                            track.events.begin());
    }
}

float Renderer::loudness(const std::vector<Point>& fade, std::int64_t at) {
    if (at <= fade.front().at) return fade.front().gain;
    for (size_t i = 1; i < fade.size(); ++i) {
        const auto &a = fade[i - 1], &b = fade[i];
        if (at < b.at) return a.gain + ((b.gain - a.gain) * float(at - a.at) / float(b.at - a.at));
    }
    return fade.back().gain;
}

bool Renderer::block(float* out) {
    if (position_ >= end_ && (quiet_ >= rate_ / 10 || position_ >= end_ + (std::int64_t(kLongestTail) * rate_)))
        return false;
    std::fill_n(out, kSamples, 0.0F);
    for (auto& track : tracks_) {
        for (; track.next < track.events.size() && track.events[track.next].at < position_ + kBlock; ++track.next) {
            const auto& event = track.events[track.next];
            const int offset = int(event.at - position_);
            if (event.velocity > 0) track.instrument->noteOn(offset, event.key, event.velocity);
            else track.instrument->noteOff(offset, event.key);
        }
        track.instrument->render(left_.data(), right_.data(), kBlock);
        if (!track.fade.empty()) {
            for (int i = 0; i < kBlock; ++i) {
                const float gain = loudness(track.fade, position_ + i);
                left_[size_t(i)] *= gain;
                right_[size_t(i)] *= gain;
            }
        }
        for (size_t i = 0; i < size_t(kBlock); ++i) {
            out[2 * i] += left_[i] * track.left * gain_;
            out[(2 * i) + 1] += right_[i] * track.right * gain_;
        }
    }
    if (room_) room_->add(out, kBlock);
    position_ += kBlock;
    const bool silent = std::all_of(out, out + kSamples, [](float s) { return std::abs(s) < kSilent; });
    quiet_ = silent ? quiet_ + kBlock : 0;
    return true;
}

} // namespace muse::schedule
