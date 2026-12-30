// Mixing: tone, evenness, rooms, clips, players alone, the limiter and the loudness meter.
#include <catch2/catch_test_macros.hpp>
#include <catch2/generators/catch_generators.hpp>
#include <catch2/matchers/catch_matchers_floating_point.hpp>
#include <chrono>
#include <filesystem>
#include <random>

#include "effects/limiter.h"
#include "effects/loudness.h"
#include "effects/room.h"
#include "effects/tone.h"
#include "media/audio_file.h"
#include "output/file.h"
#include "schedule/renderer.h"
#include "signal.h"

using Catch::Matchers::WithinAbs;
using musica::plan::kPerSecond;
using musica::plan::Plan;
using musica::schedule::kBlock;
using musica::schedule::Renderer;

namespace {

constexpr int kRate = 48000;

double decibels(double x) { return 20 * std::log10(x + 1e-12); }

double level(const std::vector<float>& x, size_t from, size_t to) {
    double sum = 0;
    for (size_t i = from; i < to; ++i) sum += double(x[i]) * x[i];
    return 10 * std::log10((sum / double(to - from)) + 1e-20);
}

std::vector<float> both(const std::vector<float>& mono) {
    std::vector<float> out;
    for (const float s : mono) out.insert(out.end(), 2, s);
    return out;
}

// LUFS of tones one after another, each with a level in dB and seconds.
double heard(double hertz, const std::vector<std::pair<double, double>>& parts, int rate) {
    musica::effects::Loudness meter(rate);
    for (const auto& [loud, seconds] : parts) {
        const auto tone = both(test::sine(hertz, rate, seconds, std::pow(10, loud / 20)));
        meter.hear(tone.data(), int(tone.size() / 2));
    }
    return meter.whole();
}

// Three players in a room, loud enough for the limiter.
Plan band(float gain) {
    Plan plan;
    plan.length = kPerSecond * 4;
    plan.gain = gain;
    plan.room = {1.0F, 0.3F};
    int key = 48;
    for (const auto* name : {"A", "B", "C"}) {
        plan.tracks.push_back({name, "organ"});
        for (int i = 0; i < 8; ++i)
            plan.notes.push_back(
                {kPerSecond / 2 * i, kPerSecond / 3, int(plan.tracks.size()) - 1, key + i, 50 + 10 * i});
        key += 7;
    }
    plan.tracks[1].room = {3.0F, 0.5F};
    plan.tracks[1].even = 0.5F;
    plan.tracks[2].bass = -6;
    plan.tracks[2].echo = 2;
    return plan;
}

std::vector<float> all(Renderer& renderer) {
    std::vector<float> out, block(size_t(kBlock) * 2);
    while (renderer.block(block.data())) out.insert(out.end(), block.begin(), block.end());
    return out;
}

std::filesystem::path scratch(const std::string& name) { return std::filesystem::temp_directory_path() / name; }

} // namespace

TEST_CASE("the loudness meter gives the values of EBU Tech 3341", "[loudness]") {
    const int rate = GENERATE(44100, 48000, 96000);
    CAPTURE(rate);
    CHECK_THAT(heard(1000, {{-23, 20}}, rate), WithinAbs(-23, 0.1));
    CHECK_THAT(heard(1000, {{-33, 20}}, rate), WithinAbs(-33, 0.1));
    CHECK_THAT(heard(1000, {{-36, 10}, {-23, 60}, {-36, 10}}, rate), WithinAbs(-23, 0.1));
    CHECK_THAT(heard(1000, {{-72, 10}, {-36, 10}, {-23, 60}, {-36, 10}, {-72, 10}}, rate), WithinAbs(-23, 0.1));
    CHECK_THAT(heard(1000, {{-26, 20}, {-20, 20.1}, {-26, 20}}, rate), WithinAbs(-23, 0.1));
    CHECK(heard(1000, {{-120, 5}}, rate) < -70);
}

TEST_CASE("a peak between two samples is found", "[loudness]") {
    // A quarter of the sample rate, half a sample late: every sample is at 0.707 of the peak.
    musica::effects::Loudness meter(kRate);
    std::vector<float> wave(size_t(kRate) * 2);
    for (size_t i = 0; i < size_t(kRate); ++i)
        wave[2 * i] = wave[(2 * i) + 1] = float(0.5 * std::sin((double(i) + 0.5) * std::numbers::pi / 2));
    meter.hear(wave.data(), kRate);
    CHECK_THAT(decibels(meter.peak()), WithinAbs(decibels(0.5), 0.4));
}

TEST_CASE("the limiter keeps everything below the limit, and leaves the rest alone", "[limiter]") {
    std::mt19937 random(1); // NOLINT: the same numbers each time
    std::normal_distribution<float> noise(0, 0.05F);
    std::vector<float> wave(size_t(kBlock) * 2 * 1000);
    for (size_t i = 0; i < wave.size(); ++i) {
        const bool burst = (i / 40000) % 2 == 1 || i % 90001 < 4;
        wave[i] = noise(random) * (burst ? 40.0F : 1.0F);
    }
    musica::effects::Limiter limiter(kRate);
    musica::effects::Loudness meter(kRate);
    auto out = wave;
    for (size_t i = 0; i < out.size(); i += size_t(kBlock) * 2) limiter.run(out.data() + i);
    meter.hear(out.data(), int(out.size() / 2));
    CHECK(meter.peak() < 0.94);
    CHECK(limiter.least() < 0.3);

    limiter.silence();
    std::vector<float> soft(size_t(kBlock) * 2 * 50);
    for (auto& s : soft) s = noise(random);
    auto same = soft;
    for (size_t i = 0; i < same.size(); i += size_t(kBlock) * 2) limiter.run(same.data() + i);
    CHECK(std::equal(soft.begin(), soft.end() - std::ptrdiff_t(kBlock) * 2, same.begin() + std::ptrdiff_t(kBlock) * 2));
    CHECK(limiter.least() == 1);
}

TEST_CASE("tone knobs change what they are named after", "[tone]") {
    struct Case {
        float bass, middle, treble;
        double hertz, more;
    };
    const auto c = GENERATE(Case{12, 0, 0, 40, 12}, Case{12, 0, 0, 5000, 0}, Case{-6, 0, 0, 40, -6},
                            Case{0, 6, 0, 1000, 6}, Case{0, 6, 0, 40, 0}, Case{0, 0, 12, 15000, 12},
                            Case{0, 0, -12, 15000, -12}, Case{0, 0, 12, 200, 0}, Case{0, 0, 0, 1000, 0});
    const int rate = GENERATE(44100, 96000);
    auto left = test::sine(c.hertz, rate, 1), right = left;
    const double before = level(left, size_t(rate / 2), size_t(rate));
    musica::effects::Tone(c.bass, c.middle, c.treble, rate).run(left.data(), right.data(), rate);
    CAPTURE(c.hertz, c.more, rate);
    CHECK_THAT(level(left, size_t(rate / 2), size_t(rate)) - before, WithinAbs(c.more, 0.5));
    CHECK(left == right);
}

TEST_CASE("even brings loud and soft closer, and lets notes end", "[even]") {
    std::vector<float> left;
    for (const double loud : {-40, -20, -40, -100})
        for (const float s : test::sine(440, kRate, 2, std::pow(10, loud / 20))) left.push_back(s);
    auto right = left;
    musica::effects::Even(1, 1, kRate).run(left.data(), right.data(), int(left.size()));
    const auto part = [&](int i) { return level(left, size_t(i * 2 + 1) * kRate, size_t(i * 2 + 2) * kRate); };
    CHECK(part(1) - part(0) < 9); // it was 20
    CHECK(part(1) - part(0) > 3);
    CHECK_THAT(part(2) - part(0), WithinAbs(0, 0.5));
    CHECK(part(3) < -95);
    auto same = right;
    musica::effects::Even(0, 1, kRate).run(same.data(), right.data(), int(same.size()));
    CHECK(same == right);
}

TEST_CASE("a room soon has too many echoes to tell apart, and does not ring", "[room]") {
    const float seconds = GENERATE(0.7F, 1.6F, 3.2F);
    musica::effects::Room room(seconds, 1, kRate);
    std::vector<float> click(size_t(kRate) * 2 * 4), echo(click.size());
    // A click without the deep sounds, which stay out of the room.
    click[0] = click[1] = 1;
    room.add(click.data(), echo.data(), int(click.size() / 2));
    // In a smooth echo, as many samples are far from the mean as in noise: 32%.
    const auto density = [&](double at) {
        const auto from = size_t(at * kRate) * 2, to = from + size_t(kRate / 50) * 2;
        const double usual = std::pow(10, level(echo, from, to) / 20);
        double count = 0;
        for (size_t i = from; i < to; i += 2) count += std::abs(echo[i]) > usual ? 1 : 0;
        return count / double(to - from) * 2 / 0.317;
    };
    CAPTURE(seconds, density(0.05), density(0.1), density(0.2));
    CHECK(density(0.1) > 0.7);
    CHECK(density(0.2) > 0.85);
    const auto at = [&](double x) { return size_t(x * kRate) * 2; };
    const double lost = level(echo, at(0.1), at(0.15)) - level(echo, at(0.1 + seconds / 3), at(0.15 + seconds / 3));
    CHECK(lost > 18); // high tones go sooner than 20 dB in a third of the time
    CHECK(lost < 32);
}

TEST_CASE("players alone add up to all of them together", "[file]") {
    const auto plan = band(GENERATE(1.0F, 12.0F));
    Renderer renderer(plan, kRate, true);
    REQUIRE(renderer.players() == 3);
    std::vector<float> block(size_t(kBlock) * 2);
    double most = 0;
    while (renderer.block(block.data())) {
        for (size_t i = 0; i < block.size(); ++i) {
            double sum = 0;
            for (size_t p = 0; p < renderer.players(); ++p) sum += renderer.alone(p)[i];
            most = std::max(most, std::abs(sum - block[i]));
        }
    }
    CHECK(most < 1e-5);
    CHECK((renderer.least() < 1) == (plan.gain > 1));
    // Mixing them apart changes nothing.
    Renderer usual(plan, kRate), apart(plan, kRate, true);
    const auto a = all(usual), b = all(apart);
    REQUIRE(a.size() == b.size());
    for (size_t i = 0; i < a.size(); ++i) most = std::max(most, std::abs(double(a[i]) - b[i]));
    CHECK(most < 1e-5);
}

TEST_CASE("nothing is too loud, and a piece can be as loud as asked", "[file]") {
    const auto file = scratch("musica-loudness.wav");
    Renderer renderer(band(GENERATE(0.05F, 1.0F, 30.0F)), kRate, true);
    const double wanted = GENERATE(-23, -14);
    musica::output::Wish wish;
    wish.loudness = wanted;
    wish.players["B"] = scratch("musica-loudness-b.wav");
    const auto saved = musica::output::save(renderer, file, wish);
    CHECK_THAT(saved.loudness, WithinAbs(wanted, 0.1));
    CHECK(saved.peak < 0.94);
    // The file itself says the same.
    const auto back = musica::media::readAudio(file, kRate);
    musica::effects::Loudness meter(kRate);
    meter.hear(back.samples.data(), int(back.frames()));
    CHECK_THAT(meter.whole(), WithinAbs(wanted, 0.1));
    const auto alone = musica::media::readAudio(wish.players["B"], kRate);
    CHECK(alone.frames() == back.frames());
    CHECK(saved.players.size() == 3);
    std::filesystem::remove(file);
    std::filesystem::remove(wish.players["B"]);
}

TEST_CASE("asking for a loudness changes nothing but the loudness", "[file]") {
    // Two recordings take turns, and an odd number of notes would swap them if the music were
    // played again. The last note dies away, so a louder file is longer.
    const auto folder = scratch("musica-turns");
    std::filesystem::create_directories(folder);
    musica::media::writeAudio(folder / "low.wav", {kRate, 1, test::sine(220, kRate, 1, 0.05), {}});
    musica::media::writeAudio(folder / "high.wav", {kRate, 1, test::sine(660, kRate, 1, 0.2), {}});
    Plan plan;
    plan.length = kPerSecond * 3;
    plan.room = {2.0F, 0.5F};
    plan.tracks.push_back({"A", "organ"});
    plan.tracks[0].sfz = (folder / "turns.sfz").string();
    plan.tracks[0].sfzText =
        "<group> seq_length=2 pitch_keytrack=0 ampeg_release=0.1\n"
        "<region> sample=low.wav seq_position=1\n<region> sample=high.wav seq_position=2\n";
    for (int i = 0; i < 3; ++i) plan.notes.push_back({kPerSecond * i, kPerSecond / 2, 0, 60, 100});
    const auto render = [&](std::optional<double> loudness) {
        Renderer renderer(plan, kRate, true);
        musica::output::Wish wish;
        wish.loudness = loudness;
        wish.players["A"] = folder / "alone.wav";
        const auto saved = musica::output::save(renderer, folder / "all.wav", wish);
        CHECK(saved.held == 0); // so everything is only multiplied
        return std::pair{musica::media::readAudio(folder / "all.wav", kRate).samples,
                         musica::media::readAudio(folder / "alone.wav", kRate).samples};
    };
    const auto [plain, plainAlone] = render({});
    const double wanted = GENERATE(-24, -40);
    const auto [asked, askedAlone] = render(wanted);
    CAPTURE(wanted, plain.size(), asked.size());
    CHECK((asked.size() > plain.size()) == (test::peak(asked) > test::peak(plain)));
    const double gain = test::peak(asked) / test::peak(plain);
    double most = 0;
    for (size_t i = 0; i < std::min(asked.size(), plain.size()); ++i) {
        most = std::max(most, std::abs(asked[i] - (plain[i] * gain)));
        most = std::max(most, std::abs(askedAlone[i] - (plainAlone[i] * gain)));
    }
    CHECK(most < 1e-5);
    std::filesystem::remove_all(folder);
}

TEST_CASE("rests take no longer than music", "[speed]") {
    // Echoes that die away must not slow the engine down.
    const auto time = [](bool rests) {
        auto plan = band(1);
        plan.length = kPerSecond * 40;
        if (!rests)
            for (int i = 8; i < 80; ++i)
                for (int k = 0; k < 3; ++k)
                    plan.notes.push_back({kPerSecond / 2 * i, kPerSecond / 3, k, 48 + (7 * k) + (i % 8), 80});
        Renderer renderer(plan, kRate);
        const auto start = std::chrono::steady_clock::now();
        all(renderer);
        return std::chrono::duration<double>(std::chrono::steady_clock::now() - start).count();
    };
    const double music = time(false), rests = time(true);
    CAPTURE(music, rests);
    CHECK(rests < music * 2);
}

TEST_CASE("a sound file is played in its place", "[clip]") {
    const auto file = scratch("musica-clip.wav");
    musica::media::writeAudio(file, {44100, GENERATE(1, 2), test::sine(441, 44100, 4), {}});
    Plan plan;
    plan.length = kPerSecond * 3;
    musica::plan::Track track;
    track.clip = file.string();
    plan.tracks.push_back(track);
    plan.clips.push_back({kPerSecond, kPerSecond, 0});
    Renderer renderer(plan, kRate);
    const auto wave = all(renderer);
    const auto at = [](double x) { return size_t(x * kRate) * 2; };
    CHECK(level(wave, 0, at(0.999)) < -100);
    CHECK_THAT(level(wave, at(1.1), at(1.9)), WithinAbs(-9, 0.1));
    CHECK(level(wave, at(2.001), at(3)) < -100);
    // From the middle it sounds the same.
    renderer.seek(kPerSecond * 3 / 2);
    const auto later = all(renderer);
    double most = 0;
    for (size_t i = 0; i < size_t(kRate); ++i) most = std::max(most, std::abs(double(later[i]) - wave[i + at(1.5)]));
    CHECK(most < 1e-6);
    CHECK_THROWS(musica::media::readAudio(file, kRate, 0.5));
    std::filesystem::remove(file);
}

TEST_CASE("a player moves from one side to the other", "[mix]") {
    Plan plan;
    plan.length = kPerSecond * 4;
    plan.tracks.push_back({"", "organ"});
    plan.tracks[0].pan = -1;
    plan.tracks[0].pans = {{kPerSecond, 0}, {kPerSecond * 3, 2}};
    plan.notes.push_back({0, kPerSecond * 4, 0, 60, 100});
    Renderer renderer(plan, kRate);
    const auto wave = all(renderer);
    const auto side = [&](double from, size_t which) {
        std::vector<float> out;
        for (size_t i = size_t(from * kRate) * 2; i < size_t((from + 0.1) * kRate) * 2; i += 2)
            out.push_back(wave[i + which]);
        return level(out, 0, out.size());
    };
    CHECK(side(0.5, 0) - side(0.5, 1) > 60);
    CHECK_THAT(side(1.95, 0) - side(1.95, 1), WithinAbs(0, 1));
    CHECK(side(3.5, 1) - side(3.5, 0) > 60);
}

TEST_CASE("mixing speed", "[.speed]") {
    // Of one minute of sound that is never silent.
    std::vector<float> wave(size_t(kBlock) * 2);
    std::mt19937 random(1); // NOLINT: the same numbers each time
    std::normal_distribution<float> noise(0, 0.05F);
    for (auto& s : wave) s = noise(random);
    const auto time = [&](const char* name, const auto& work) {
        const auto start = std::chrono::steady_clock::now();
        for (int i = 0; i < 60 * kRate / kBlock; ++i) work();
        const std::chrono::duration<double, std::milli> taken = std::chrono::steady_clock::now() - start;
        WARN(name << ": " << taken.count() << " ms");
    };
    auto out = wave;
    musica::effects::Room room(2, 0.3F, kRate);
    time("room", [&] { room.add(wave.data(), out.data(), kBlock); });
    musica::effects::Loudness peaks(kRate), meter(kRate, false);
    time("meter with peaks", [&] { peaks.hear(wave.data(), kBlock); });
    time("meter", [&] { meter.hear(wave.data(), kBlock); });
    musica::effects::Limiter limiter(kRate);
    time("limiter", [&] { limiter.run(out.data()); });
    musica::effects::Tone tone(3, 3, 3, kRate);
    time("tone", [&] { tone.run(out.data(), out.data() + kBlock, kBlock); });
}
