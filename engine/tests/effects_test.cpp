// The effects: how much, how fast and exactly when, and that nothing clicks.
#include <array>
#include <catch2/catch_test_macros.hpp>
#include <catch2/generators/catch_generators.hpp>
#include <catch2/matchers/catch_matchers_floating_point.hpp>

#include "effects/chain.h"
#include "effects/strings.h"
#include "schedule/renderer.h"
#include "signal.h"

using Catch::Matchers::WithinAbs;
using musica::effects::Chain;
using musica::plan::Effect;
using musica::plan::Kind;
using musica::plan::kPerSecond;
using musica::plan::Plan;
using musica::plan::Value;
using musica::schedule::kBlock;
using musica::schedule::Renderer;

namespace {

Effect effect(Kind kind, const std::vector<std::pair<Value, float>>& values) {
    Effect out;
    out.kind = kind;
    out.values[size_t(Value::ratio)] = 1;
    for (const auto& [which, value] : values) out.values[size_t(which)] = value;
    return out;
}

struct Stereo {
    std::vector<float> left, right;
};

Stereo through(const std::vector<Effect>& effects, const std::vector<float>& in, int rate, float loud = 1) {
    Chain chain(effects, loud, rate);
    Stereo out{in, in};
    for (size_t at = 0; at < in.size(); at += size_t(kBlock))
        chain.run({{out.left.data() + at, out.right.data() + at}}, int(std::min(size_t(kBlock), in.size() - at)),
                  std::int64_t(at));
    return out;
}

double level(const std::vector<float>& x, double from, double to, int rate) {
    double sum = 0;
    const auto a = size_t(from * rate), b = size_t(to * rate);
    for (size_t i = a; i < b; ++i) sum += double(x[i]) * x[i];
    return 10 * std::log10((sum / double(b - a)) + 1e-20);
}

double change(const Effect& one, double hertz, int rate, double size = 0.1) {
    const auto in = test::sine(hertz, rate, 1, size);
    return level(through({one}, in, rate).left, 0.5, 0.9, rate) - level(in, 0.5, 0.9, rate);
}

double jump(const std::vector<float>& x) {
    double out = 0;
    for (size_t i = 1; i < x.size(); ++i) out = std::max(out, double(std::abs(x[i] - x[i - 1])));
    return out;
}

Plan pad() {
    Plan plan;
    plan.length = kPerSecond * 2;
    plan.room = {1.0F, 0.3F};
    plan.tracks.push_back({"A", "organ"});
    plan.tracks.push_back({"B", "organ"});
    plan.tracks[1].pan = 0.5F;
    plan.tracks[1].echo = 2;
    for (int i = 0; i < 4; ++i) plan.notes.push_back({kPerSecond / 2 * i, kPerSecond / 3, i % 2, 60 + i, 90});
    return plan;
}

std::vector<float> all(const Plan& plan, int rate = 48000) {
    Renderer renderer(plan, rate);
    std::vector<float> out, block(size_t(kBlock) * 2);
    while (renderer.block(block.data())) out.insert(out.end(), block.begin(), block.end());
    return out;
}

double apart(const std::vector<float>& a, const std::vector<float>& b) {
    double most = 0;
    for (size_t i = 0; i < std::max(a.size(), b.size()); ++i)
        most = std::max(most, double(std::abs((i < a.size() ? a[i] : 0) - (i < b.size() ? b[i] : 0))));
    return most;
}

} // namespace

TEST_CASE("filters and boost change what they should", "[effects]") {
    const int rate = GENERATE(44100, 48000, 96000);
    CAPTURE(rate);
    const auto low = effect(Kind::lowpass, {{Value::hertz, 1000}});
    CHECK_THAT(change(low, 1000, rate), WithinAbs(-3.01, 0.05));
    CHECK_THAT(change(low, 100, rate), WithinAbs(0, 0.05));
    CHECK_THAT(change(low, 4000, rate), WithinAbs(-24.1, 0.8));
    const auto high = effect(Kind::highpass, {{Value::hertz, 1000}});
    CHECK_THAT(change(high, 1000, rate), WithinAbs(-3.01, 0.05));
    CHECK_THAT(change(high, 250, rate), WithinAbs(-24.1, 0.3));
    const auto boost = effect(Kind::boost, {{Value::hertz, 1000}, {Value::decibels, GENERATE(6.0F, -9.0F)}});
    CHECK_THAT(change(boost, 1000, rate), WithinAbs(boost.values[size_t(Value::decibels)], 0.05));
    CHECK_THAT(change(boost, 60, rate), WithinAbs(0, 0.1));
}

TEST_CASE("a compressor turns down what is above its limit", "[effects]") {
    const int rate = 48000;
    const auto one = effect(
        Kind::compressor, {{Value::decibels, -20}, {Value::ratio, 4}, {Value::attack, 0.01F}, {Value::release, 0.1F}});
    const auto at = [&](double decibels, float loud) {
        const auto in = test::sine(1000, rate, 1, std::pow(10, decibels / 20));
        return level(through({one}, in, rate, loud).left, 0.5, 0.9, rate) - level(in, 0.5, 0.9, rate);
    };
    CHECK_THAT(at(-30, 1), WithinAbs(0, 0.01));
    CHECK_THAT(at(-8, 1), WithinAbs(-9, 0.4));   // 12 dB above becomes 3 dB above
    CHECK_THAT(at(-28, 10), WithinAbs(-9, 0.4)); // as loud as it will be, not as it is
    // How fast: after the attack time, 63% of the way.
    auto in = test::sine(1000, rate, 2, std::pow(10, -40.0 / 20));
    const auto loud = test::sine(1000, rate, 1, std::pow(10, -8.0 / 20));
    std::copy(loud.begin(), loud.end(), in.begin() + rate / 2);
    const auto out = through({one}, in, rate).left;
    const auto gain = [&](double t) { return level(out, t, t + 0.002, rate) - level(in, t, t + 0.002, rate); };
    CHECK_THAT(gain(0.509), WithinAbs(-9 * 0.63, 0.8));
    CHECK_THAT(gain(1.45), WithinAbs(-9, 0.4));
    CHECK(gain(1.52) < -6); // still coming back
    CHECK_THAT(gain(1.98), WithinAbs(0, 0.4));
}

TEST_CASE("a delay repeats to the sample", "[effects]") {
    const int rate = GENERATE(44100, 48000, 96000);
    std::vector<float> in(size_t(rate) * 2);
    in[10] = 1;
    const auto out =
        through({effect(Kind::delay, {{Value::seconds, 0.25F}, {Value::amount, 0.5F}, {Value::feedback, 0.4F}})}, in,
                rate)
            .left;
    for (size_t i = 0; i < out.size(); ++i) {
        const size_t past = i - 10, step = size_t(rate) / 4, echo = past / step;
        const double want = i == 10 ? 1 : i > 10 && past % step == 0 ? 0.5 * std::pow(0.4, double(echo) - 1) : 0;
        if (std::abs(out[i] - want) > 1e-6) FAIL_CHECK(i << ": " << out[i] << ", not " << want);
    }
}

TEST_CASE("distortion adds only the tones that belong to a sound", "[effects]") {
    const int rate = 48000;
    const auto in = test::sine(5000, rate, 1, 0.25);
    const auto soft = through({effect(Kind::distortion, {{Value::amount, 0}})}, in, rate).left;
    CHECK(test::noise({soft.begin() + 4800, soft.end()}, 5000, rate) < -45); // hardly anything
    const auto hard = through({effect(Kind::distortion, {{Value::amount, 0.8F}})}, in, rate).left;
    CHECK(test::noise({hard.begin() + 4800, hard.end()}, 5000, rate) > -20);
    CHECK_THAT(level(hard, 0.2, 0.9, rate) - level(in, 0.2, 0.9, rate), WithinAbs(2, 2)); // about as loud
    // 5000 Hz has partials at 15, 25 and 35 kHz. The last two would be heard at 23 and 13 kHz.
    double s = 0, c = 0;
    for (size_t i = 4800; i < 4800 + 38400; ++i) {
        s += hard[i] * std::sin(2 * std::numbers::pi * 13000 * double(i) / rate);
        c += hard[i] * std::cos(2 * std::numbers::pi * 13000 * double(i) / rate);
    }
    CHECK(20 * std::log10((std::hypot(s, c) / 19200) + 1e-12) - (20 * std::log10(0.25)) < -65);
}

TEST_CASE("a chorus is wide and keeps the loudness", "[effects]") {
    const int rate = 48000;
    const auto in = test::sine(440, rate, 4, 0.2);
    const auto out = through({effect(Kind::chorus, {{Value::amount, 0.5F}})}, in, rate);
    CHECK(out.left != out.right);
    CHECK_THAT(level(out.left, 0.5, 3.9, rate) - level(in, 0.5, 3.9, rate), WithinAbs(0, 2));
    const auto none = through({effect(Kind::chorus, {{Value::amount, 0}})}, in, rate);
    CHECK(none.left == in);
}

TEST_CASE("effects that change do not click", "[effects]") {
    const int rate = 48000;
    const auto in = test::sine(200, rate, 2, 0.5);
    const double own = jump(in);
    auto one =
        GENERATE(effect(Kind::lowpass, {{Value::sharp, 0.3F}}), effect(Kind::boost, {{Value::hertz, 200}}),
                 effect(Kind::delay, {{Value::seconds, 0.3F}, {Value::feedback, 0.3F}}), effect(Kind::chorus, {}),
                 effect(Kind::compressor, {{Value::ratio, 4}, {Value::release, 0.1F}, {Value::attack, 0.01F}}));
    const auto move = [&](Value which, float from, float to) {
        one.changes[size_t(which)] = {{kPerSecond / 2, from}, {kPerSecond * 3 / 4, to}};
    };
    switch (one.kind) {
        case Kind::lowpass:
            move(Value::hertz, 100, 8000);
            break;
        case Kind::boost:
            move(Value::decibels, -12, 0);
            break;
        case Kind::delay:
            move(Value::amount, 0, 0.5F);
            one.changes[size_t(Value::seconds)] = {{kPerSecond, 0.3F}, {kPerSecond + 1, 0.21F}};
            break;
        case Kind::compressor:
            move(Value::decibels, 0, -30);
            break;
        default:
            move(Value::amount, 0, 1);
    }
    CAPTURE(int(one.kind));
    const auto out = through({one}, in, rate).left;
    CHECK(jump({out.begin() + rate / 10, out.end()}) < own * 2.2);
}

TEST_CASE("a frequency moves by octaves", "[effects]") {
    auto one = effect(Kind::lowpass, {});
    one.changes[size_t(Value::hertz)] = {{0, 250}, {kPerSecond * 2, 4000}};
    // Half way it is at 1000 Hz, where the sound is 3 dB softer.
    const auto in = test::sine(1000, 48000, 2, 0.1);
    const auto out = through({one}, in, 48000).left;
    CHECK_THAT(level(out, 0.99, 1.01, 48000) - level(in, 0.99, 1.01, 48000), WithinAbs(-3.01, 0.15));
}

TEST_CASE("a bus without effects changes nothing", "[effects]") {
    const auto plain = all(pad());
    auto plan = pad();
    // One player through a bus of their own, as Musica does it.
    plan.buses.push_back({"B"});
    plan.buses[0].pan = 0.5F;
    plan.buses[0].echo = 2;
    plan.tracks[1].pan = 0;
    plan.tracks[1].echo = 0;
    plan.tracks[1].bus = 0;
    CHECK(apart(plain, all(plan)) < 1e-6);
    // Then everything through a bus for the piece, which keeps the room of each player.
    plan.buses.push_back({"Piece"});
    plan.buses[1].echo = 0;
    plan.buses[0].bus = 1;
    plan.tracks[0].bus = 1;
    CHECK(apart(plain, all(plan)) < 1e-6);
    // A filter treats a sound and its echoes alike, wherever it stands.
    const auto filter = effect(Kind::lowpass, {{Value::hertz, 500}});
    auto end = pad();
    end.effects = {filter};
    plan.buses[1].effects = {filter};
    CHECK(apart(all(end), all(plan)) < 5e-5); // not 0, because the walls of the room move a little
    CHECK(apart(all(end), plain) > 0.001);
}

TEST_CASE("the players alone are still parts of the whole", "[effects]") {
    auto plan = pad();
    plan.effects = {effect(Kind::compressor,
                           {{Value::decibels, -40}, {Value::ratio, 8}, {Value::attack, 0.01F}, {Value::release, 0.1F}}),
                    effect(Kind::delay, {{Value::seconds, 0.1F}, {Value::amount, 0.3F}})};
    const auto whole = all(plan);
    Renderer renderer(plan, 48000, true);
    std::vector<float> block(size_t(kBlock) * 2), out, sum;
    while (renderer.block(block.data())) {
        out.insert(out.end(), block.begin(), block.end());
        for (size_t i = 0; i < block.size(); ++i) {
            float all = 0;
            for (size_t p = 0; p < renderer.players(); ++p) all += renderer.alone(p)[i];
            sum.push_back(all);
        }
    }
    CHECK(renderer.players() == 2);
    CHECK(apart(whole, out) < 1e-5);
    CHECK(apart(out, sum) < 1e-5);
}

TEST_CASE("the music waits for the last echo", "[effects]") {
    auto plan = pad();
    plan.room = {};
    const auto plain = all(plan).size();
    plan.effects = {effect(Kind::delay, {{Value::seconds, 3}, {Value::amount, 0.8F}, {Value::feedback, 0.3F}})};
    const auto out = all(plan);
    CHECK(out.size() > plain + (size_t(48000) * 2 * 6));
    CHECK(out.size() < plain + (size_t(48000) * 2 * 30));
    // Again from the start: nothing of the first time is left.
    Renderer renderer(plan, 48000);
    std::vector<float> block(size_t(kBlock) * 2), again;
    for (int i = 0; i < 900; ++i) renderer.block(block.data());
    renderer.seek(0);
    while (renderer.block(block.data())) again.insert(again.end(), block.begin(), block.end());
    CHECK(again == out);
}

TEST_CASE("many rooms cannot multiply the memory of delays without end", "[effects]") {
    Plan plan;
    plan.length = kPerSecond;
    plan.buses.push_back({"Piece"});
    for (int i = 0; i < 200; ++i) {
        musica::plan::Track track{"A", "organ"};
        track.room = {1.0F + (float(i) / 100), 0.2F}; // each in another room
        track.bus = 0;
        plan.tracks.push_back(track);
    }
    const auto delay = effect(Kind::delay, {{Value::seconds, 4}, {Value::amount, 0.5F}});
    plan.buses[0].effects.assign(16, delay);
    CHECK_THROWS(Renderer(plan, 48000));
    plan.buses[0].effects.assign(2, effect(Kind::delay, {{Value::seconds, 0.1F}, {Value::amount, 0.5F}}));
    CHECK_NOTHROW(Renderer(plan, 48000));
}

TEST_CASE("a room that only comes in later also goes through the effects of a bus", "[effects]") {
    auto plan = pad();
    plan.tracks.pop_back();
    plan.notes = {{0, kPerSecond * 2, 0, 45, 90}};
    plan.room = {1.0F, 0.3F};
    plan.tracks[0].echo = 0;
    plan.tracks[0].changes[4] = {{kPerSecond, 0}, {kPerSecond + 1000, 2}};
    const auto direct = all(plan);
    plan.buses.push_back({"Piece"});
    plan.buses[0].effects = {effect(Kind::boost, {{Value::hertz, 1000}, {Value::decibels, 0}}),
                             effect(Kind::delay, {{Value::seconds, 0.1F}})};
    plan.buses[0].echo = 0; // each player has their own room
    plan.tracks[0].bus = 0;
    CHECK(apart(direct, all(plan)) < 5e-5);
}

TEST_CASE("tone, evenness and room can change while a player plays", "[effects]") {
    auto plan = pad();
    plan.room = {};
    plan.tracks.pop_back();
    plan.notes = {{0, kPerSecond * 2, 0, 45, 90}};
    const auto usual = all(plan);
    const auto left = [](const std::vector<float>& x) {
        std::vector<float> out;
        for (size_t i = 0; i < x.size(); i += 2) out.push_back(x[i]);
        return out;
    };
    auto same = plan;
    same.tracks[0].changes[0] = {{0, 0}};
    CHECK(apart(usual, all(same)) < 1e-4); // a knob at 0 changes nothing
    same.tracks[0].changes[0] = {{kPerSecond / 2, 0}, {kPerSecond, -12}};
    const auto out = left(all(same));
    const double before = level(out, 0.2, 0.45, 48000) - level(left(usual), 0.2, 0.45, 48000);
    const double after = level(out, 1.3, 1.9, 48000) - level(left(usual), 1.3, 1.9, 48000);
    CHECK_THAT(before, WithinAbs(0, 0.05));
    // Once it is there, it sounds like a knob that always stood there.
    auto still = plan;
    still.tracks[0].bass = -12;
    const double wanted = level(left(all(still)), 1.3, 1.9, 48000) - level(left(usual), 1.3, 1.9, 48000);
    CHECK(wanted < -3);
    CHECK_THAT(after, WithinAbs(wanted, 0.05));
    CHECK(jump(out) < jump(left(usual)) * 1.1);
    // The room comes in only in the second half.
    plan.room = {1.0F, 0.3F};
    plan.tracks[0].echo = 0;
    plan.tracks[0].changes[4] = {{kPerSecond, 0}, {kPerSecond + 1000, 2}};
    const auto late = left(all(plan)), dry = left(usual);
    double first = 0, second = 0;
    for (size_t i = 0; i < 90000; ++i)
        (i < 47000 ? first : second) = std::max(i < 47000 ? first : second, double(std::abs(late[i] - dry[i])));
    CHECK(first < 1e-6);
    CHECK(second > 0.005);
}

namespace {

// A tone of one second, through the strings of a piano. The pedal moves at these times.
Stereo humming(const std::vector<std::pair<double, bool>>& moves, double hertz, int rate) {
    auto in = test::sine(hertz, rate, 1, 0.3);
    in.resize(size_t(rate) * 3);
    musica::effects::Strings strings(rate);
    Stereo out{in, in};
    for (size_t at = 0; at < in.size(); at += size_t(kBlock)) {
        for (const auto& [seconds, down] : moves)
            if (const auto place = size_t(seconds * rate); place >= at && place < at + size_t(kBlock))
                strings.pedal(int(place - at), down);
        strings.run(out.left.data() + at, out.right.data() + at, int(std::min(size_t(kBlock), in.size() - at)));
    }
    for (size_t i = 0; i < in.size(); ++i) out.left[i] -= in[i], out.right[i] -= in[i]; // only what was added
    return out;
}

} // namespace

TEST_CASE("the strings of a piano hum only while the pedal is down", "[strings]") {
    const int rate = GENERATE(44100, 48000, 96000);
    CAPTURE(rate);
    const auto none = humming({}, 261.6, rate);
    CHECK(test::peak(none.left) == 0);
    const auto held = humming({{0, true}}, 261.6, rate);
    // They ring on after the tone, softer than it was, and slowly less.
    CHECK(level(held.left, 1.1, 1.3, rate) < level(test::sine(261.6, rate, 1, 0.3), 0, 1, rate) - 3);
    CHECK(level(held.left, 1.1, 1.3, rate) > -60);
    CHECK(level(held.left, 2.7, 2.9, rate) < level(held.left, 1.1, 1.3, rate));
    CHECK(level(held.left, 2.7, 2.9, rate) > level(held.left, 1.1, 1.3, rate) - 20);
    // The same at every rate.
    const auto usual = humming({{0, true}}, 261.6, 48000);
    CHECK_THAT(level(held.right, 1.1, 1.3, rate), WithinAbs(level(usual.right, 1.1, 1.3, 48000), 0.5));

    const auto let = humming({{0, true}, {1.5, false}}, 261.6, rate);
    CHECK(level(let.left, 1.1, 1.3, rate) == level(held.left, 1.1, 1.3, rate));
    CHECK(level(let.left, 1.8, 1.9, rate) < level(held.left, 1.8, 1.9, rate) - 35);
    CHECK(level(let.left, 2.8, 2.9, rate) < -190);
    const auto late = humming({{0.5, true}}, 261.6, rate);
    CHECK(level(late.left, 0, 0.5, rate) < -190);
    CHECK(level(late.left, 1.1, 1.3, rate) > -60);
}

TEST_CASE("a pedal does not click", "[strings]") {
    const auto sound = humming({{0.3, true}, {0.7, false}, {0.7, true}, {0.9, false}}, 220, 48000);
    CHECK(jump(sound.left) < 0.01);
}

TEST_CASE("a player's pedal changes only what comes after it", "[strings]") {
    Plan plan;
    plan.length = kPerSecond * 3;
    plan.tracks.push_back({"Piano", "struck"});
    for (int i = 0; i < 5; ++i) plan.notes.push_back({kPerSecond / 2 * i, kPerSecond / 3, 0, 48 + (4 * i), 90});
    const auto play = [&](musica::plan::Flicks from) {
        Renderer renderer(plan, 48000);
        renderer.seek(from);
        std::vector<float> out, block(size_t(kBlock) * 2);
        while (renderer.block(block.data())) out.insert(out.end(), block.begin(), block.end());
        return out;
    };
    const auto dry = play(0);
    plan.tracks[0].pedals = {{kPerSecond, kPerSecond / 2}, {kPerSecond * 8 / 5, kPerSecond}};
    const auto wet = play(0);
    const auto same = size_t(48000 * 2 * 0.9);
    CHECK(std::equal(dry.begin(), dry.begin() + std::ptrdiff_t(same), wet.begin()));
    CHECK(dry != wet);
    CHECK(wet == play(0));
    // In the middle of a pedal it is down at once.
    const auto later = play(kPerSecond * 2);
    plan.tracks[0].pedals.clear();
    CHECK(later != play(kPerSecond * 2));
}
