#include "plugins/plugin.h"

#include <algorithm>
#include <atomic>
#include <cmath>
#include <cstring>

#include "plugins/link.h"

namespace musica::plugins {

namespace {

constexpr auto kLoading = std::chrono::seconds(30); // some plugins read many files
constexpr int kStep = 64;                           // samples between two values that change
constexpr float kBroken = 1000;                     // 60 dB too loud is not music
constexpr size_t kKept = 64;                        // events that only the end of a note may use

std::atomic<std::int64_t> longest = 10'000; // milliseconds

template <size_t N> bool copy(std::array<char, N>& to, const std::string& from) {
    if (from.size() >= N) return false;
    std::memcpy(to.data(), from.data(), from.size());
    return true;
}

struct Start {
    const plan::Plugin& plugin;
    int rate;
    bool instrument;
};

} // namespace

void Plugin::patience(std::chrono::milliseconds time) { longest = time.count(); }

Plugin::Plugin(const plan::Plugin& plugin, int rate, bool instrument) : name_(plugin.name), rate_(rate) {
    for (const auto& from : plugin.params) {
        Param param{from.id, from.value, {}, from.value};
        for (const auto& point : from.changes) param.changes.emplace_back(plan::frame(point.at, rate), point.value);
        params_.push_back(std::move(param));
    }
    const Start start{plugin, rate, instrument};
    try {
        child_ = std::make_unique<Child>(
            [](Shared& shared, const void* from) {
                const auto& wish = *static_cast<const Start*>(from);
                shared.layout = kLayout;
                shared.instrument = wish.instrument ? 1 : 0;
                shared.rate = wish.rate;
                if (!copy(shared.file, wish.plugin.file) || !copy(shared.id, wish.plugin.id))
                    throw std::runtime_error("its name is too long");
            },
            &start);
    } catch (const std::exception& error) {
        fail(std::string("cannot be used: ") + error.what());
    }
}

Plugin::~Plugin() {
    // Musica does not wait for a plugin to say goodbye. Whatever it does, it ends here.
}

void Plugin::fail(const std::string& why) {
    if (trouble_.empty()) trouble_ = "The plugin " + name_ + " " + why;
    child_.reset();
}

bool Plugin::ready() {
    if (loaded_ || !child_) return child_ != nullptr;
    loaded_ = true;
    switch (child_->wait(kLoading)) {
        case Answer::late:
            fail("does not start, so the music is played without it.");
            return false;
        case Answer::gone:
            fail("crashed while it was loaded, so the music is played without it.");
            return false;
        case Answer::yes:
            break;
    }
    const auto& shared = child_->shared();
    if (shared.state != State::ready) {
        auto text = shared.text; // a copy, so that nothing can change it now
        text.back() = 0;
        fail("cannot be used: " + std::string(text.data()) + ". The music is played without it.");
        return false;
    }
    // More than two seconds is not believable, and would cost much time at every start.
    const std::uint32_t latency = shared.latency;
    if (latency > std::uint32_t(rate_) * 2) {
        fail("wants to be too far ahead of the music, so the music is played without it.");
        return false;
    }
    latency_ = int(latency);
    return true;
}

float Plugin::Param::at(std::int64_t time) const {
    if (changes.empty()) return value;
    const auto after =
        std::partition_point(changes.begin(), changes.end(), [&](const auto& p) { return p.first <= time; });
    if (after == changes.begin()) return changes.front().second;
    if (after == changes.end()) return changes.back().second;
    const auto& before = *std::prev(after);
    return before.second +
           ((after->second - before.second) * float(time - before.first) / float(after->first - before.first));
}

void Plugin::add(const Event& event) {
    if (events_.size() < kMostEvents - (event.what == What::noteOff ? 0 : kKept)) events_.push_back(event);
}

void Plugin::note(int offset, int key, int velocity) {
    add({offset, velocity > 0 ? What::noteOn : What::noteOff, key, 0, velocity / 127.0});
}

void Plugin::silence() {
    events_.clear();
    fresh_ = true; // it hears all its settings again
    if (!ready()) return;
    child_->shared().command = Command::reset;
    child_->ask();
    if (child_->wait(std::chrono::milliseconds(longest)) != Answer::yes)
        fail("stopped working, so the music goes on without it.");
}

void Plugin::begin(const float* left, const float* right, int frames, std::int64_t at) {
    if (!ready()) return;
    for (int from = 0; from < frames; from += kStep)
        for (auto& param : params_) {
            const float now = param.at(at + from);
            if ((fresh_ && from == 0) || now != param.last) add({from, What::param, 0, param.id, now});
            param.last = now;
        }
    fresh_ = false;
    // Settings come before notes at the same time.
    std::stable_sort(events_.begin(), events_.end(), [](const Event& a, const Event& b) {
        return a.at != b.at ? a.at<b.at : (a.what == What::param)>(b.what == What::param);
    });
    auto& shared = child_->shared();
    std::copy(events_.begin(), events_.end(), shared.events.begin());
    shared.command = Command::process;
    shared.frames = frames;
    shared.at = at;
    shared.count = std::uint32_t(events_.size());
    events_.clear();
    if (left) {
        std::copy_n(left, frames, shared.sound[0].begin());
        std::copy_n(right, frames, shared.sound[1].begin());
    } else {
        for (auto& side : shared.sound) side.fill(0);
    }
    asked_ = true;
    child_->ask();
}

bool Plugin::end(float* left, float* right, int frames) {
    if (!child_ || !asked_) return false;
    asked_ = false;
    switch (child_->wait(std::chrono::milliseconds(longest))) {
        case Answer::late:
            fail("does not answer any more, so the music goes on without it.");
            return false;
        case Answer::gone:
            fail("crashed, so the music goes on without it.");
            return false;
        case Answer::yes:
            break;
    }
    const auto& shared = child_->shared();
    if (shared.state != State::ready) {
        fail("reported a problem, so the music goes on without it.");
        return false;
    }
    std::array<std::array<float, kFrames>, 2> sound = shared.sound; // a copy, so that nothing can change it now
    for (const auto& side : sound)
        for (int i = 0; i < frames; ++i)
            if (!(std::abs(side[size_t(i)]) < kBroken)) { // also if it is not a number
                fail("sent broken sound, so the music goes on without it.");
                return false;
            }
    std::copy_n(sound[0].begin(), frames, left);
    std::copy_n(sound[1].begin(), frames, right);
    return true;
}

namespace {

class Playing : public voices::Instrument {
public:
    explicit Playing(std::unique_ptr<Plugin> plugin) : plugin_(std::move(plugin)) {}
    void noteOn(int offset, int key, int velocity) override { plugin_->note(offset, key, velocity); }
    void noteOff(int offset, int key) override { plugin_->note(offset, key, 0); }
    void render(float* left, float* right, int frames) override {
        plugin_->begin(nullptr, nullptr, frames, at_);
        if (!plugin_->end(left, right, frames)) {
            std::fill_n(left, frames, 0.0F);
            std::fill_n(right, frames, 0.0F);
        }
        at_ += frames;
    }
    void silence() override { plugin_->silence(); }
    int latency() const override { return plugin_->latency(); }
    std::string trouble() const override { return plugin_->trouble(); }

private:
    std::unique_ptr<Plugin> plugin_;
    std::int64_t at_ = 0;
};

} // namespace

std::unique_ptr<voices::Instrument> makeInstrument(std::unique_ptr<Plugin> plugin) {
    return std::make_unique<Playing>(std::move(plugin));
}

} // namespace musica::plugins
