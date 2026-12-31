#include "judge/measure.h"

#include <catch2/catch_approx.hpp>
#include <catch2/catch_test_macros.hpp>
#include <cmath>
#include <limits>
#include <optional>
#include <random>
#include <vector>

#include "signal.h"

using musica::judge::kRate;
using musica::judge::Measured;
using musica::media::Audio;

namespace {

// Notes of half a second that ring out, each on another pitch, like a plucked string.
std::vector<float> plucked(double seconds = 8) {
    std::vector<float> out(size_t(seconds * kRate));
    for (size_t i = 0; i < out.size(); ++i) {
        const size_t note = i / (kRate / 2);
        const double t = double(i % (kRate / 2)) / kRate, hz = 220 * std::pow(2, double(note * 7 % 12) / 12);
        double x = 0;
        for (int k = 1; k <= 8; ++k)
            x += std::sin(2 * std::numbers::pi * hz * k * t) / (k * k) * std::exp(-t * (4 + 2 * k));
        out[i] = float(0.3 * x * std::min(1.0, (0.5 - t) * 100)); // no jump at the end
    }
    return out;
}

Measured measured(const std::vector<float>& left, const std::vector<float>& right) {
    Audio a{kRate, 2, std::vector<float>(left.size() * 2), {}};
    for (size_t i = 0; i < left.size(); ++i) {
        a.samples[i * 2] = left[i];
        a.samples[i * 2 + 1] = right[i];
    }
    return musica::judge::measure(a);
}

Measured measured(const std::vector<float>& x) { return measured(x, x); }

// So that a missing number fails a comparison instead of stopping the tests.
double number(const std::optional<double>& x) { return x.value_or(std::numeric_limits<double>::quiet_NaN()); }

std::vector<float> withNoise(std::vector<float> x, double level) {
    std::mt19937 random(1); // NOLINT(bugprone-random-generator-seed): the same every time
    std::normal_distribution<double> noise(0, level);
    for (float& v : x) v += float(noise(random));
    return x;
}

} // namespace

TEST_CASE("Only jumps that are alone count as clicks", "[judge]") {
    auto x = plucked();
    CHECK(measured(x).clicks == 0);
    CHECK(measured(withNoise(x, 0.01)).clicks == 0);
    for (const size_t at : {50000, 130001, 250007}) x[at] += 0.2F;
    CHECK(measured(x).clicks == 3);

    auto cut = test::sine(330, kRate, 4); // a held tone that stops from one sample to the next
    std::fill(cut.begin() + 96037, cut.begin() + 144000, 0.0F);
    CHECK(measured(cut).clicks >= 1);

    std::vector<float> drum(size_t{4} * kRate); // noise that starts at once is a drum, and no click
    std::mt19937 random(2);                     // NOLINT(bugprone-random-generator-seed): the same every time
    std::uniform_real_distribution<float> noise(-0.5F, 0.5F);
    for (size_t i = 0; i < drum.size(); ++i)
        drum[i] = noise(random) * float(std::exp(-double(i % kRate) / (0.05 * kRate)));
    CHECK(measured(drum).clicks == 0);
}

TEST_CASE("The steep waves of a synthesizer are not clicks", "[judge]") {
    for (const double hz : {27.5, 55.0, 110.0}) {
        std::vector<float> saw(size_t{4} * kRate);
        for (size_t i = 0; i < saw.size(); ++i) saw[i] = float(0.4 * (std::fmod(hz * double(i) / kRate, 1.0) - 0.5));
        CHECK(measured(saw).clicks == 0);
    }
}

TEST_CASE("Both sides are measured", "[judge]") {
    const auto clean = plucked(), hiss = withNoise(plucked(), 0.003);
    const auto left = measured(hiss, clean), right = measured(clean, hiss);
    CHECK(number(left.noise) == Catch::Approx(number(right.noise)).margin(0.01));
    CHECK(number(left.noise) > number(measured(clean).noise) + 20);
    CHECK(left.brightness == Catch::Approx(right.brightness).epsilon(1e-3));
    CHECK(measured(std::vector<float>(clean.size()), clean).brightness ==
          Catch::Approx(measured(clean).brightness).epsilon(0.01));
}

TEST_CASE("Noise is found under music that never stops", "[judge]") {
    const auto clean = measured(plucked());
    const auto soft = measured(withNoise(plucked(), 0.0003)), loud = measured(withNoise(plucked(), 0.003));
    REQUIRE(clean.noise);
    REQUIRE(soft.noise);
    REQUIRE(loud.noise);
    CHECK(number(clean.noise) < number(soft.noise) - 6);
    CHECK(number(loud.noise) - number(soft.noise) == Catch::Approx(20).margin(2));
    double power = 0; // of the music, to know the right answer
    for (const float v : plucked()) power += double(v) * v / (8.0 * kRate);
    CHECK(number(loud.noise) == Catch::Approx(10 * std::log10(0.003 * 0.003 / power)).margin(2));
    CHECK_FALSE(measured(plucked(0.6)).noise);
}

TEST_CASE("Brightness and width", "[judge]") {
    CHECK(measured(test::sine(1000, kRate, 3)).brightness == Catch::Approx(1000).epsilon(0.05));
    const auto a = plucked();
    auto b = a, silent = a;
    for (float& x : b) x = -x;
    std::fill(silent.begin(), silent.end(), 0.0F);
    CHECK(measured(a, a).width == Catch::Approx(0).margin(1e-6));
    CHECK(measured(a, silent).width == Catch::Approx(0.5).margin(1e-6));
    CHECK(measured(a, b).width == Catch::Approx(1).margin(1e-6));
}

TEST_CASE("A louder copy measures the same, apart from its loudness", "[judge]") {
    auto x = withNoise(plucked(), 0.001);
    x[70000] += 0.1F;
    const auto one = measured(x);
    for (float& v : x) v *= 0.25F;
    const auto two = measured(x);
    CHECK(number(one.loudness) - number(two.loudness) == Catch::Approx(12.04).margin(0.05));
    CHECK(one.peak == Catch::Approx(4 * two.peak).epsilon(1e-3));
    CHECK(one.clicks == two.clicks);
    CHECK(number(one.noise) == Catch::Approx(number(two.noise)).margin(0.01));
    CHECK(one.brightness == Catch::Approx(two.brightness).epsilon(1e-3));
}

TEST_CASE("A very short sound is not silent", "[judge]") {
    for (const double seconds : {0.05, 0.35, 0.45}) CHECK(measured(test::sine(440, kRate, seconds)).loudness);
}

TEST_CASE("Silence, broken numbers and one channel", "[judge]") {
    CHECK_FALSE(measured(std::vector<float>(kRate)).loudness);
    CHECK_FALSE(measured({}).loudness);
    auto x = plucked();
    x[1000] = std::numeric_limits<float>::quiet_NaN();
    x[2000] = std::numeric_limits<float>::infinity();
    CHECK(std::isfinite(measured(x).brightness));
    Audio mono{kRate, 1, plucked(), {}};
    const auto m = musica::judge::measure(mono);
    CHECK(m.width == 0);
    CHECK(number(m.loudness) == Catch::Approx(number(measured(plucked()).loudness)).margin(0.01));
}
