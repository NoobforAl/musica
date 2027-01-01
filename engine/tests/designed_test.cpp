// The synth that people describe themselves: pitch, clean waves, loudness over time, filters.
#include <array>
#include <catch2/catch_test_macros.hpp>
#include <catch2/generators/catch_generators.hpp>
#include <catch2/matchers/catch_matchers_floating_point.hpp>
#include <complex>

#include "signal.h"
#include "voices/design.h"
#include "voices/instrument.h"

using Catch::Matchers::WithinAbs;
using musica::voices::Design;
using musica::voices::Shape;

namespace {

struct Sound {
    std::vector<float> left, right;
};

Sound note(const Design& design, int rate, int key, double held, double seconds, int offset = 0) {
    const auto synth = musica::voices::makeDesigned(design, rate);
    Sound out;
    const int end = int(held * rate) + offset, frames = int(seconds * rate);
    synth->noteOn(offset, key, 127);
    std::array<float, musica::voices::kBlock> l{}, r{};
    for (int at = 0; at < frames; at += musica::voices::kBlock) {
        if (end >= at && end < at + musica::voices::kBlock) synth->noteOff(end - at, key);
        synth->render(l.data(), r.data(), musica::voices::kBlock);
        out.left.insert(out.left.end(), l.begin(), l.end());
        out.right.insert(out.right.end(), r.begin(), r.end());
    }
    return out;
}

double power(const std::vector<float>& x, double from, double to, int rate) {
    double sum = 0;
    const auto a = size_t(from * rate), b = size_t(to * rate);
    for (size_t i = a; i < b; ++i) sum += double(x[i]) * x[i];
    return 10 * std::log10((sum / double(b - a)) + 1e-20);
}

// Decibels of one frequency, looked at through a window that hides everything a little away.
double at(const std::vector<float>& x, double hertz, int rate) {
    std::complex<double> sum = 0;
    const double n = double(x.size());
    for (size_t i = 0; i < x.size(); ++i) {
        const double t = 2 * std::numbers::pi * double(i) / n;
        const double window =
            0.35875 - (0.48829 * std::cos(t)) + (0.14128 * std::cos(2 * t)) - (0.01168 * std::cos(3 * t));
        sum += double(x[i]) * window * std::polar(1.0, -2 * std::numbers::pi * hertz * double(i) / rate);
    }
    return 20 * std::log10((std::abs(sum) / n * 2 / 0.35875) + 1e-12);
}

Design simple(Shape shape) {
    Design d;
    d.waves = {{shape}};
    d.attack = 0;
    return d;
}

} // namespace

TEST_CASE("a designed synth plays in tune and as loud as a sine", "[designed]") {
    const int rate = GENERATE(44100, 48000, 96000);
    const auto shape = GENERATE(Shape::sine, Shape::triangle, Shape::saw, Shape::square);
    CAPTURE(rate, int(shape));
    const auto x = note(simple(shape), rate, 69, 2, 1).left;
    CHECK(std::abs(test::cents(test::pitch(x, rate), 440)) < 0.1);
    CHECK_THAT(power(x, 0.1, 0.9, rate), WithinAbs(20 * std::log10(0.12) - 3.01, 0.1));
}

TEST_CASE("noise is as loud as the other waves", "[designed]") {
    CHECK_THAT(power(note(simple(Shape::noise), 48000, 60, 2, 1).left, 0.1, 0.9, 48000),
               WithinAbs(20 * std::log10(0.12) - 3.01, 0.2));
}

TEST_CASE("the waves have the right partials and no false tones", "[designed]") {
    const int rate = 48000;
    // A little beside a key, so that false tones do not fall on the real ones: 100 cents are a key.
    const int key = GENERATE(45, 69, 93, 105);
    const double hertz = 440 * std::pow(2, (key - 69) / 12.0);
    CAPTURE(key);
    auto x = note(simple(Shape::saw), rate, key, 2, 1.1).left;
    x.erase(x.begin(), x.begin() + 4000);
    x.resize(size_t(rate));
    const double first = at(x, hertz, rate);
    for (int k = 2; k <= 5 && k * hertz < 18000; ++k)
        CHECK_THAT(at(x, k * hertz, rate) - first, WithinAbs(-20 * std::log10(k), 0.1));
    // Between the partials, where tones above half the sample rate would come back.
    for (int k = int(rate / 2.0 / hertz) + 1; k < int(rate / 2.0 / hertz) + 20; ++k) {
        const double back = std::abs((k * hertz) - (std::round(k * hertz / rate) * rate));
        const double away = std::abs(back - (std::round(back / hertz) * hertz));
        if (back > 30 && away > 8) CHECK(at(x, back, rate) - first < -85);
    }
}

TEST_CASE("attack, decay, sustain and release take their time", "[designed]") {
    const int rate = 48000;
    auto d = simple(Shape::sine);
    d.attack = 0.1, d.decay = 0.5, d.sustain = 0.25, d.release = 0.3;
    const auto x = note(d, rate, 81, 1.5, 2.5, 100).left;
    const double loud = 20 * std::log10(0.12) - 3.01;
    CHECK_THAT(power(x, 0.0471, 0.0571, rate), WithinAbs(loud - 6.02, 0.4)); // half way up
    CHECK_THAT(power(x, 0.098, 0.106, rate), WithinAbs(loud, 0.9));
    CHECK_THAT(power(x, 1.2, 1.4, rate), WithinAbs(loud - 12.04, 0.1));
    // 60 dB softer 0.3 seconds after the end, so 30 dB after half of it.
    CHECK_THAT(power(x, 1.647, 1.657, rate), WithinAbs(loud - 12.04 - 30, 0.5));
    CHECK(power(x, 2.2, 2.4, rate) < -150);
}

TEST_CASE("a designed synth never clicks", "[designed]") {
    // The biggest step between two samples belongs to the wave itself, also where notes begin and end.
    const int rate = 48000;
    auto d = simple(Shape::sine);
    d.release = 0;
    d.sustain = GENERATE(1.0, 0.3);
    const auto x = note(d, rate, 45, 0.5001, 1).left;
    double most = 0;
    for (size_t i = 1; i < x.size(); ++i) most = std::max(most, double(std::abs(x[i] - x[i - 1])));
    CHECK(most < 0.12 * 2 * std::numbers::pi * 110 / rate * 2);
}

TEST_CASE("the filters of a designed synth work at their frequency", "[designed]") {
    const int rate = GENERATE(44100, 96000);
    const auto change = [&](int key, auto set) {
        auto d = simple(Shape::sine);
        const double before = power(note(d, rate, key, 2, 1).left, 0.3, 0.9, rate);
        set(d);
        return power(note(d, rate, key, 2, 1).left, 0.3, 0.9, rate) - before;
    };
    const auto low = [](Design& d) { d.lowpass = {880, 0}; };
    CHECK_THAT(change(81, low), WithinAbs(-3.01, 0.1));
    CHECK_THAT(change(45, low), WithinAbs(0, 0.1));
    CHECK_THAT(change(105, low), WithinAbs(-24.1, 0.6)); // two octaves above
    const auto high = [](Design& d) { d.highpass = {880, 0}; };
    CHECK_THAT(change(81, high), WithinAbs(-3.01, 0.1));
    CHECK_THAT(change(57, high), WithinAbs(-24.1, 0.6));
    CHECK_THAT(change(105, high), WithinAbs(0, 0.1));
    CHECK_THAT(change(81, [](Design& d) { d.lowpass = {880, 1}; }), WithinAbs(23, 0.2)); // sharp
}

TEST_CASE("vibrato and detune move the pitch as far as they say", "[designed]") {
    const int rate = 48000;
    auto d = simple(Shape::sine);
    d.vibratoHertz = 2, d.vibratoCents = 50;
    const auto x = note(d, rate, 81, 2, 1).left;
    const auto part = [&](double from, double to) {
        return test::pitch({x.begin() + std::ptrdiff_t(from * rate), x.begin() + std::ptrdiff_t(to * rate)}, rate);
    };
    CHECK_THAT(test::cents(part(0.115, 0.135), 880), WithinAbs(50, 2)); // highest after a quarter of 0.5 seconds
    CHECK_THAT(test::cents(part(0.365, 0.385), 880), WithinAbs(-50, 2));

    d = simple(Shape::sine);
    d.waves[0].detune = 20;
    d.waves[0].octave = 1;
    const auto wide = note(d, rate, 69, 3, 2);
    const double down = 880 * std::pow(2, -20 / 1200.0), up = 880 * std::pow(2, 20 / 1200.0);
    CHECK_THAT(at(wide.left, down, rate) - at(wide.left, up, rate),
               WithinAbs(20 * std::log10(0.9 / std::sqrt(0.19)), 0.3));
    CHECK_THAT(at(wide.right, up, rate) - at(wide.right, down, rate),
               WithinAbs(20 * std::log10(0.9 / std::sqrt(0.19)), 0.3));
}

TEST_CASE("the same notes always give the same sound, wherever the blocks are", "[designed]") {
    Design d;
    d.waves = {{Shape::saw, 1, 0, 8}, {Shape::square, 0.4, -1}, {Shape::noise, 0.05}};
    d.lowpass = {1200, 0.3};
    d.vibratoHertz = 5, d.vibratoCents = 20;
    const auto a = note(d, 48000, 60, 0.4, 1), b = note(d, 48000, 60, 0.4, 1), late = note(d, 48000, 60, 0.4, 1, 77);
    CHECK(a.left == b.left);
    // Only the last, silent moment is cut at the end of a block.
    float most = 0;
    for (size_t i = 0; i + 77 < a.left.size(); ++i) most = std::max(most, std::abs(a.left[i] - late.left[i + 77]));
    CHECK(most < 0.00003F);
}
