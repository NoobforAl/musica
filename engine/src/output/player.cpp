#include "output/player.h"

#include <miniaudio.h>

#include <algorithm>
#include <atomic>
#include <chrono>
#include <cmath>
#include <mutex>
#include <optional>
#include <stdexcept>
#include <thread>
#include <vector>

#include "output/volume.h"
#include "plugins/plugin.h"

#if defined(__clang__) && __clang_major__ >= 20
#define MUSICA_REALTIME [[clang::nonblocking]]
#pragma clang diagnostic error "-Wfunction-effects"
#else
#define MUSICA_REALTIME
#endif

namespace musica::output {

namespace {

constexpr int kRate = 48000;
constexpr std::int64_t kAhead = 32768;                     // samples prepared in advance, 0.7 seconds; a power of two
constexpr std::int64_t kFirst = 4096;                      // prepared before sound starts after a jump, 0.09 seconds
constexpr auto kPatience = std::chrono::milliseconds(500); // for a plugin, while there is still prepared sound
constexpr auto kNap = std::chrono::milliseconds(5);
constexpr auto kReport = std::chrono::milliseconds(100);

} // namespace

// One thread prepares sound and puts it into a ring. The audio device takes it out in a
// callback, which must never wait: it only copies, and uses no locks and no new memory.
struct Player::State {
    explicit State(float loud) : volume(loud) {}

    std::unique_ptr<schedule::Renderer> renderer;
    std::function<void(const Status&)> report;

    // Counted in samples since the start of playback. They only grow.
    std::vector<float> ring = std::vector<float>(size_t(kAhead) * 2);
    std::atomic<std::int64_t> written = 0; // changed by the worker
    std::atomic<std::int64_t> skipTo = 0;  // changed by the worker: after a jump, older sound is dropped
    std::atomic<std::int64_t> taken = 0;   // changed by the device
    std::atomic<std::int64_t> dropouts = 0;
    std::atomic<bool> paused = false;
    Volume volume;
    std::atomic<bool> finished = false; // everything has been written

    std::mutex mutex; // protects jump, never used by the device
    std::optional<plan::Flicks> jump;
    std::atomic<bool> stop = false;

    // Only for the worker.
    std::int64_t origin = 0; // place in the piece of the sample at skipTo
    float least = 1;         // the most that anything was turned down

    ma_context context{};
    ma_device device; // filled in by ma_device_init
    std::thread worker;

    // Clang checks while compiling that this never waits and never asks for memory.
    void take(float* out, std::int64_t count) noexcept MUSICA_REALTIME {
        if (paused.load(std::memory_order_relaxed)) return; // the device has already written silence
        const auto start = skipTo.load(std::memory_order_acquire);
        const auto from = std::max(taken.load(std::memory_order_relaxed), start);
        const bool last = finished.load(std::memory_order_acquire);
        const auto there = written.load(std::memory_order_acquire) - from;
        if (from == start && !last && there < kFirst) {   // just after a jump
            taken.store(from, std::memory_order_release); // makes room for the new sound
            return;
        }
        const auto ready = std::min(count, there);
        for (std::int64_t i = 0; i < ready; ++i) {
            const auto place = size_t((from + i) & (kAhead - 1)) * 2;
            out[2 * i] = ring[place];
            out[(2 * i) + 1] = ring[place + 1];
        }
        volume.apply(out, ready);
        if (ready < count && !last) dropouts.fetch_add(count - ready, std::memory_order_relaxed);
        taken.store(from + ready, std::memory_order_release);
    }

    Status status() const {
        const auto heard = std::max<std::int64_t>(0, taken.load() - skipTo.load());
        return {(origin + heard) * (plan::kPerSecond / kRate), false, dropouts.load(), -20 * std::log10(least), {}};
    }

    void goTo(plan::Flicks time) {
        renderer->seek(time);
        origin = renderer->position();
        finished = false;
        skipTo.store(written.load(), std::memory_order_release);
    }

    // Adds one block if there is room. Returns false if there was nothing to do.
    bool prepare(std::vector<float>& block) {
        const auto at = written.load(std::memory_order_relaxed);
        const auto used = at - std::max(taken.load(std::memory_order_acquire), skipTo.load());
        // The device may still be reading old sound just after a jump, so keep out of its way.
        const auto kept = at - taken.load(std::memory_order_acquire);
        if (finished || std::max(used, kept) + schedule::kBlock > kAhead) return false;
        if (!renderer->block(block.data())) {
            finished.store(true, std::memory_order_release);
            return false;
        }
        for (std::int64_t i = 0; i < schedule::kBlock; ++i) {
            const auto place = size_t((at + i) & (kAhead - 1)) * 2;
            for (size_t side = 0; side < 2; ++side) {
                const float value = block[(size_t(i) * 2) + side];
                ring[place + side] = std::clamp(value, -1.0F, 1.0F);
            }
        }
        least = std::min(least, renderer->least());
        written.store(at + schedule::kBlock, std::memory_order_release);
        return true;
    }

    void work() {
        std::vector<float> block(size_t(schedule::kBlock) * 2);
        auto next = std::chrono::steady_clock::now();
        bool told = false;
        while (!stop) {
            std::optional<plan::Flicks> to;
            {
                const std::scoped_lock lock(mutex);
                to.swap(jump);
            }
            if (to) {
                goTo(*to);
                told = false;
            }
            const bool busy = prepare(block);
            if (const auto now = std::chrono::steady_clock::now(); now >= next && !told) {
                next = now + kReport;
                auto status = this->status();
                status.ended = finished && taken.load() >= written.load();
                told = status.ended;
                status.troubles = renderer->troubles();
                report(status);
            }
            if (!busy) std::this_thread::sleep_for(kNap);
        }
    }
};

int Player::rate() { return kRate; }

Player::Player(std::unique_ptr<schedule::Renderer> renderer, bool speakers, float volume,
               std::function<void(const Status&)> report)
    : state_(std::make_unique<State>(volume)) {
    auto& s = *state_;
    s.origin = renderer->position();
    s.renderer = std::move(renderer);
    plugins::Plugin::patience(kPatience);
    s.report = std::move(report);
    std::vector<float> block(size_t(schedule::kBlock) * 2);
    while (s.prepare(block)) {
    }

    const ma_backend none = ma_backend_null;
    if (ma_context_init(speakers ? nullptr : &none, speakers ? 0 : 1, nullptr, &s.context) != MA_SUCCESS)
        throw std::runtime_error("no sound output was found");
    auto config = ma_device_config_init(ma_device_type_playback);
    config.playback.format = ma_format_f32;
    config.playback.channels = 2;
    config.sampleRate = kRate;
    config.pUserData = &s;
    config.dataCallback = [](ma_device* device, void* out, const void*, ma_uint32 count) {
        static_cast<State*>(device->pUserData)->take(static_cast<float*>(out), count);
    };
    if (ma_device_init(&s.context, &config, &s.device) != MA_SUCCESS) {
        ma_context_uninit(&s.context);
        throw std::runtime_error("the speakers could not be opened");
    }
    if (ma_device_start(&s.device) != MA_SUCCESS) {
        ma_device_uninit(&s.device);
        ma_context_uninit(&s.context);
        throw std::runtime_error("the speakers did not start");
    }
    s.worker = std::thread([&s] { s.work(); });
}

Player::~Player() {
    state_->stop = true;
    state_->worker.join();
    ma_device_uninit(&state_->device);
    ma_context_uninit(&state_->context);
}

void Player::pause() { state_->paused = true; }
void Player::resume() { state_->paused = false; }
void Player::volume(float value) { state_->volume.set(value); }
void Player::seek(plan::Flicks time) {
    const std::scoped_lock lock(state_->mutex);
    state_->jump = time;
}

} // namespace musica::output
