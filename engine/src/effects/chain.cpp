#include "effects/chain.h"

#include <algorithm>
#include <array>
#include <cmath>
#include <numbers>
#include <stdexcept>

#include "effects/sweep.h"
#include "plugins/plugin.h"

namespace musica::effects {

using plan::Kind;
using plan::Value;
using Values = std::array<float, plan::kValues>;

namespace {

constexpr int kStep = 16; // samples; how often a changing value is looked at
constexpr double kTau = 2 * std::numbers::pi;

float of(const Values& values, Value which) { return values[size_t(which)]; }

// The four samples around a place between two of them, in a line that begins at its oldest.
double between(double a, double b, double c, double d, double t) {
    const double c1 = (c - a) / 2, c2 = a - (2.5 * b) + (2 * c) - (d / 2), c3 = ((d - a) / 2) + (1.5 * (b - c));
    return (((((c3 * t) + c2) * t) + c1) * t) + b;
}

// What was heard before.
class Memory {
public:
    explicit Memory(size_t frames) : line_(frames + 4) {}
    void write(float x) {
        line_[at_] = x;
        at_ = at_ + 1 == line_.size() ? 0 : at_ + 1;
    }
    // 1 is the sample that was written last.
    float back(size_t frames) const { return line_[at_ >= frames ? at_ - frames : at_ + line_.size() - frames]; }
    double back(double frames) const {
        const auto whole = size_t(frames);
        return between(back(whole - 1), back(whole), back(whole + 1), back(whole + 2), frames - double(whole));
    }
    void silence() { std::fill(line_.begin(), line_.end(), 0.0F); }

private:
    std::vector<float> line_;
    size_t at_ = 0;
};

} // namespace

class Chain::Effect {
public:
    Effect() = default;
    Effect(const Effect&) = delete;
    Effect& operator=(const Effect&) = delete;
    virtual ~Effect() = default;
    // At most kStep samples, during which the values stay the same.
    virtual void run(const std::vector<Lane>& lanes, int frames, const Values& values, float loud) = 0;
    virtual void silence() = 0;
};

namespace {

class Filtering final : public Chain::Effect {
public:
    Filtering(Kind kind, int rate, size_t lanes) : kind_(kind), rate_(rate), filters_(lanes) {}

    void run(const std::vector<Lane>& lanes, int frames, const Values& values, float) override {
        if (!set_ || values != last_) {
            for (auto& filter : filters_) {
                if (kind_ == Kind::boost) filter.bell(of(values, Value::hertz), of(values, Value::decibels), rate_);
                else filter.set(of(values, Value::hertz), of(values, Value::sharp), rate_);
            }
            last_ = values;
            set_ = true;
        }
        for (size_t k = 0; k < lanes.size(); ++k) {
            for (const size_t side : {0, 1}) {
                float* x = side == 0 ? lanes[k].left : lanes[k].right;
                auto& filter = filters_[k];
                for (int i = 0; i < frames; ++i) {
                    if (kind_ == Kind::lowpass) x[i] = float(filter.low(side, x[i]));
                    else if (kind_ == Kind::highpass) x[i] = float(filter.high(side, x[i]));
                    else x[i] = float(filter.peak(side, x[i]));
                }
            }
        }
    }
    void silence() override {
        for (auto& filter : filters_) filter.silence();
    }

private:
    Kind kind_;
    int rate_;
    std::vector<Sweep> filters_;
    Values last_{};
    bool set_ = false;
};

// Turns loud moments down, so that everything is closer together.
class Compressor final : public Chain::Effect {
public:
    explicit Compressor(int rate) : rate_(rate), sink_(std::exp(-1 / (0.03 * rate))) {}

    void run(const std::vector<Lane>& lanes, int frames, const Values& values, float loud) override {
        const double limit = of(values, Value::decibels), slope = (1 / double(of(values, Value::ratio))) - 1;
        const double down = pace(of(values, Value::attack)), up = pace(of(values, Value::release));
        const double more = of(values, Value::gain);
        for (int i = 0; i < frames; ++i) {
            const double now = std::max(std::abs(lanes[0].left[i]), std::abs(lanes[0].right[i])) * double(loud);
            peak_ = std::max(now, peak_ * sink_);
            const double over = (20 * std::log10(peak_ + 1e-9)) - limit;
            double wanted = 0;
            if (over > kKnee / 2) wanted = slope * over;
            else if (over > -kKnee / 2) wanted = slope * (over + (kKnee / 2)) * (over + (kKnee / 2)) / (2 * kKnee);
            turned_ += (wanted < turned_ ? down : up) * (wanted - turned_);
            const auto gain = float(std::pow(10, (turned_ + more) / 20));
            for (const auto& lane : lanes) {
                lane.left[i] *= gain;
                lane.right[i] *= gain;
            }
        }
    }
    void silence() override { peak_ = turned_ = 0; }

private:
    static constexpr double kKnee = 6; // decibels in which it begins to work

    double pace(double seconds) const { return seconds > 0 ? 1 - std::exp(-1 / (seconds * rate_)) : 1; }

    int rate_;
    double sink_;
    double peak_ = 0;
    double turned_ = 0; // decibels
};

// An amplifier that is turned up too far. It works at four times the sample rate, because the
// new high tones would otherwise come back as false low ones.
class Distortion final : public Chain::Effect {
public:
    explicit Distortion(size_t lanes) : sides_(lanes * 2) {}

    void run(const std::vector<Lane>& lanes, int frames, const Values& values, float loud) override {
        const double drive = std::pow(10, -1 + (3 * std::pow(of(values, Value::amount), 0.7)));
        if (drive_ == 0) drive_ = drive;
        const double step = (drive - drive_) / frames;
        for (size_t k = 0; k < sides_.size(); ++k) {
            float* x = k % 2 == 0 ? lanes[k / 2].left : lanes[k / 2].right;
            double now = drive_;
            for (int i = 0; i < frames; ++i) {
                now += step;
                x[i] = float(sides_[k].run(x[i] * loud, now) / loud);
            }
        }
        drive_ = drive;
    }
    void silence() override {
        for (auto& side : sides_) side = {};
        drive_ = 0;
    }

private:
    static constexpr size_t kTimes = 4, kTaps = (kTimes * 32) + 1;
    static constexpr double kSame = 0.25; // a sound of this size stays as loud as it is

    // A filter for sounds below half the sample rate, with a Blackman window.
    static const std::array<double, kTaps>& taps() {
        static const auto made = [] {
            std::array<double, kTaps> out{};
            double sum = 0;
            for (size_t i = 0; i < kTaps; ++i) {
                const double x = double(i) - (double(kTaps - 1) / 2), wide = 2 * 0.112;
                const double wave = x == 0 ? 1 : std::sin(std::numbers::pi * wide * x) / (std::numbers::pi * wide * x);
                const double t = kTau * double(i) / double(kTaps - 1);
                out[i] = wave * (0.42 - (0.5 * std::cos(t)) + (0.08 * std::cos(2 * t)));
                sum += out[i];
            }
            for (auto& x : out) x /= sum;
            return out;
        }();
        return made;
    }

    struct Side {
        std::array<double, 40> in{};   // the last samples, newest first at place
        std::array<double, 160> out{}; // the same after the amplifier, four times as many
        size_t inAt = 0, outAt = 0;

        double run(double x, double drive) {
            const auto& tap = taps();
            inAt = (inAt + in.size() - 1) % in.size();
            in[inAt] = x;
            const double size = kSame / std::tanh(drive * kSame);
            for (size_t p = 0; p < kTimes; ++p) {
                double sum = 0;
                for (size_t k = p, n = inAt; k < kTaps; k += kTimes, n = n + 1 == in.size() ? 0 : n + 1)
                    sum += tap[k] * in[n];
                outAt = (outAt + out.size() - 1) % out.size();
                out[outAt] = std::tanh(drive * sum * double(kTimes)) * size;
            }
            double sum = 0;
            for (size_t k = 0, n = outAt; k < kTaps; ++k, n = n + 1 == out.size() ? 0 : n + 1) sum += tap[k] * out[n];
            return sum;
        }
    };

    std::vector<Side> sides_;
    double drive_ = 0;
};

// Several players who are never quite together: a second one comes a little later, and moves.
class Chorus final : public Chain::Effect {
public:
    Chorus(int rate, size_t lanes) : rate_(rate), lines_(lanes * 2, Memory(size_t(rate * (kLate + kMove)) + 4)) {}

    void run(const std::vector<Lane>& lanes, int frames, const Values& values, float) override {
        const double angle = of(values, Value::amount) * std::numbers::pi / 4;
        if (angle_ < 0) angle_ = angle;
        const double step = (angle - angle_) / frames, turn = kTau * kSpeed / rate_;
        for (int i = 0; i < frames; ++i) {
            angle_ += step;
            phase_ = std::fmod(phase_ + turn, kTau);
            const double dry = std::cos(angle_), wet = std::sin(angle_);
            const std::array<double, 2> late = {rate_ * (kLate + (kMove * std::sin(phase_))),
                                                rate_ * (kLate + (kMove * std::cos(phase_)))};
            for (size_t k = 0; k < lines_.size(); ++k) {
                float& x = (k % 2 == 0 ? lanes[k / 2].left : lanes[k / 2].right)[i];
                lines_[k].write(x);
                x = float((dry * x) + (wet * lines_[k].back(late[k % 2])));
            }
        }
        angle_ = angle;
    }
    void silence() override {
        for (auto& line : lines_) line.silence();
        phase_ = 0;
        angle_ = -1;
    }

private:
    static constexpr double kLate = 0.012, kMove = 0.003, kSpeed = 0.7; // seconds, and Hz

    int rate_;
    std::vector<Memory> lines_;
    double phase_ = 0, angle_ = -1;
};

// Echoes in a fixed time. When the time changes, the old echo fades into the new one, so the
// pitch stays the same.
class Delay final : public Chain::Effect {
public:
    Delay(double longest, int rate, size_t lanes)
        : rate_(rate), swap_(1 / (0.02 * rate)), lines_(lanes * 2, Memory(size_t(longest * rate) + 2)) {}

    void run(const std::vector<Lane>& lanes, int frames, const Values& values, float) override {
        const double amount = of(values, Value::amount), again = of(values, Value::feedback);
        if (now_ == 0) {
            now_ = next_ = place(values);
            amount_ = amount;
            again_ = again;
        }
        const double step = (amount - amount_) / frames, stepAgain = (again - again_) / frames;
        for (int i = 0; i < frames; ++i) {
            if (now_ == next_) next_ = place(values);
            amount_ += step;
            again_ += stepAgain;
            for (size_t k = 0; k < lines_.size(); ++k) {
                float& x = (k % 2 == 0 ? lanes[k / 2].left : lanes[k / 2].right)[i];
                double echo = lines_[k].back(now_);
                if (now_ != next_) echo += (lines_[k].back(next_) - echo) * part_;
                lines_[k].write(float(x + (echo * again_)));
                x = float(x + (echo * amount_));
            }
            if (now_ != next_ && (part_ += swap_) >= 1) {
                now_ = next_;
                part_ = 0;
            }
        }
        amount_ = amount;
        again_ = again;
    }
    void silence() override {
        for (auto& line : lines_) line.silence();
        now_ = next_ = 0;
        part_ = 0;
    }

private:
    size_t place(const Values& values) const {
        return std::max<size_t>(1, size_t(std::lround(double(of(values, Value::seconds)) * rate_)));
    }

    int rate_;
    double swap_;
    std::vector<Memory> lines_;
    size_t now_ = 0, next_ = 0; // samples
    double part_ = 0, amount_ = 0, again_ = 0;
};

std::unique_ptr<Chain::Effect> make(const plan::Effect& effect, double longest, int rate, size_t lanes) {
    switch (effect.kind) {
        case Kind::compressor:
            return std::make_unique<Compressor>(rate);
        case Kind::distortion:
            return std::make_unique<Distortion>(lanes);
        case Kind::chorus:
            return std::make_unique<Chorus>(rate, lanes);
        case Kind::delay:
            return std::make_unique<Delay>(longest, rate, lanes);
        default:
            return std::make_unique<Filtering>(effect.kind, rate, lanes);
    }
}

// The most that a value ever is.
double most(const plan::Effect& effect, Value which) {
    double out = effect.changes[size_t(which)].empty() ? of(effect.values, which) : 0;
    for (const auto& point : effect.changes[size_t(which)]) out = std::max(out, double(point.value));
    return out;
}

} // namespace

// A plugin, once for each lane. When it stops working, the sound goes on without it, just as
// late as before, so that everything stays together.
class Chain::Outside {
public:
    Outside(const plan::Plugin& plugin, int rate, size_t lanes) {
        for (size_t i = 0; i < lanes; ++i) all_.push_back(std::make_unique<plugins::Plugin>(plugin, rate, false));
    }

    int latency() {
        if (latency_ >= 0) return latency_;
        latency_ = 0;
        for (auto& one : all_) works_ = one->ready() && works_;
        if (!works_) return 0;
        latency_ = all_[0]->latency();
        for (const auto& one : all_) works_ = works_ && one->latency() == latency_;
        lines_.assign(all_.size() * 2, std::vector<float>(size_t(latency_)));
        return latency_;
    }

    void run(const std::vector<Lane>& lanes, int frames, std::int64_t at, float loud) {
        latency();
        for (size_t i = 0; i < lanes.size() && works_; ++i) {
            for (int k = 0; k < frames; ++k) {
                left_[size_t(k)] = lanes[i].left[k] * loud;
                right_[size_t(k)] = lanes[i].right[k] * loud;
            }
            all_[i]->begin(left_.data(), right_.data(), frames, at);
        }
        out_.resize(lanes.size());
        for (size_t i = 0; i < lanes.size() && works_; ++i)
            works_ = all_[i]->end(out_[i][0].data(), out_[i][1].data(), frames);
        for (size_t i = 0; i < lanes.size(); ++i)
            for (size_t side = 0; side < 2; ++side) {
                float* sound = side == 0 ? lanes[i].left : lanes[i].right;
                if (latency_ > 0) {
                    auto& line = lines_[(i * 2) + side];
                    size_t place = place_;
                    for (int k = 0; k < frames; ++k) {
                        std::swap(sound[k], line[place]);
                        place = (place + 1) % line.size();
                    }
                }
                if (works_)
                    for (int k = 0; k < frames; ++k) sound[k] = out_[i][side][size_t(k)] / loud;
            }
        if (latency_ > 0) place_ = (place_ + size_t(frames)) % size_t(latency_);
    }

    void silence() {
        for (auto& line : lines_) std::fill(line.begin(), line.end(), 0.0F);
        place_ = 0;
        if (works_)
            for (auto& one : all_) one->silence();
    }

    std::string trouble() const {
        for (const auto& one : all_)
            if (!one->trouble().empty()) return one->trouble();
        return {};
    }

private:
    using Side = std::array<float, voices::kBlock>;
    std::vector<std::unique_ptr<plugins::Plugin>> all_;
    std::vector<std::vector<float>> lines_; // the sound without the plugin
    std::vector<std::array<Side, 2>> out_;
    Side left_{}, right_{};
    size_t place_ = 0;
    int latency_ = -1; // not known yet
    bool works_ = true;
};

Chain::Chain(const std::vector<plan::Effect>& effects, float loud, int rate, size_t lanes)
    : loud_(loud), lanes_(lanes) {
    for (const auto& effect : effects) {
        if (effect.plugin) {
            steps_.push_back({{}, std::make_unique<Outside>(*effect.plugin, rate, lanes), {}, {}});
            pause_ += 0.5; // nobody knows, but it may have echoes too
            ring_ += 10;
            continue;
        }
        const double longest = most(effect, Value::seconds);
        Step step{make(effect, longest, rate, lanes), {}, effect.values, {}};
        for (size_t v = 0; v < plan::kValues; ++v)
            for (const auto& point : effect.changes[v]) {
                step.changes[v].push_back({plan::frame(point.at, rate), point.value});
                step.moves = true;
            }
        steps_.push_back(std::move(step));
        if (effect.kind != Kind::delay) continue;
        pause_ += longest;
        const double again = most(effect, Value::feedback);
        ring_ += longest * (1 + (again > 0 ? std::ceil(-3 / std::log10(again)) : 0)); // 60 dB
    }
}
double Chain::memory(const std::vector<plan::Effect>& effects) {
    double out = 0;
    for (const auto& effect : effects)
        if (effect.kind == Kind::delay) out += most(effect, Value::seconds);
    return out;
}

Chain::Chain() = default;
Chain::Chain(Chain&&) noexcept = default;
Chain& Chain::operator=(Chain&&) noexcept = default;
Chain::~Chain() = default;

void Chain::run(const std::vector<Lane>& lanes, int frames, std::int64_t at) {
    if (steps_.empty()) return;
    if (lanes.size() != lanes_) throw std::logic_error("the effects were made for another number of sounds");
    for (auto& step : steps_) {
        if (step.outside) {
            step.outside->run(lanes, frames, at, loud_);
            at -= step.outside->latency(); // what comes out belongs to an earlier time
            continue;
        }
        for (int from = 0; from < frames; from += kStep) {
            part_ = lanes;
            for (auto& lane : part_) {
                lane.left += from;
                lane.right += from;
            }
            if (step.moves)
                for (size_t v = 0; v < plan::kValues; ++v)
                    if (!step.changes[v].empty())
                        step.values[v] = value(step.changes[v], at + from, Value(v) == Value::hertz);
            step.effect->run(part_, std::min(kStep, frames - from), step.values, loud_);
        }
    }
}

// Between two points a value changes evenly. For a frequency, even means the same number of
// octaves in the same time, because that is how it sounds.
float Chain::value(const std::vector<Point>& points, std::int64_t at, bool octaves) {
    const auto after = std::partition_point(points.begin(), points.end(), [&](const Point& p) { return p.at <= at; });
    if (after == points.begin()) return points.front().value;
    if (after == points.end()) return points.back().value;
    const auto& before = *std::prev(after);
    const float part = float(at - before.at) / float(after->at - before.at);
    if (octaves) return before.value * std::pow(after->value / before.value, part);
    return before.value + ((after->value - before.value) * part);
}

void Chain::silence() {
    for (auto& step : steps_)
        if (step.outside) step.outside->silence();
        else step.effect->silence();
}

int Chain::latency() {
    int out = 0;
    for (auto& step : steps_)
        if (step.outside) out += step.outside->latency();
    return out;
}

void Chain::troubles(std::vector<std::string>& to) const {
    for (const auto& step : steps_)
        if (step.outside && !step.outside->trouble().empty()) to.push_back(step.outside->trouble());
}

} // namespace musica::effects
