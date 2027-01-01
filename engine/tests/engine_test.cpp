// The route from a plan to sound: timing, tuning, loudness, files and playback.
#include <catch2/catch_test_macros.hpp>
#include <catch2/generators/catch_generators.hpp>
#include <catch2/matchers/catch_matchers_floating_point.hpp>
#include <chrono>
#include <filesystem>
#include <fstream>
#include <mutex>
#include <nlohmann/json.hpp>
#include <thread>

#include "media/audio_file.h"
#include "output/file.h"
#include "output/player.h"
#include "plan/plan.h"
#include "schedule/renderer.h"
#include "signal.h"

using Catch::Matchers::WithinAbs;
using musica::plan::kPerSecond;
using musica::plan::Plan;
using musica::schedule::kBlock;
using musica::schedule::Renderer;

namespace {

constexpr int kRate = 48000;

Plan one(const std::string& synth, std::vector<musica::plan::Note> notes, double seconds) {
    Plan plan;
    plan.length = musica::plan::Flicks(seconds * double(kPerSecond));
    plan.tracks.push_back({"", synth, ""});
    plan.notes = std::move(notes);
    return plan;
}

std::vector<float> all(Renderer& renderer) {
    std::vector<float> out, block(size_t(kBlock) * 2);
    while (renderer.block(block.data())) out.insert(out.end(), block.begin(), block.end());
    return out;
}

std::vector<float> side(const std::vector<float>& both, int which) {
    std::vector<float> out;
    for (size_t i = size_t(which); i < both.size(); i += 2) out.push_back(both[i]);
    return out;
}

std::vector<float> sound(const Plan& plan, int rate = kRate) {
    Renderer renderer(plan, rate);
    return all(renderer);
}

std::int64_t first(const std::vector<float>& wave) {
    for (size_t i = 0; i < wave.size(); ++i)
        if (wave[i] != 0) return std::int64_t(i);
    return -1;
}

float peak(const std::vector<float>& wave) {
    float most = 0;
    for (const float s : wave) most = std::max(most, std::abs(s));
    return most;
}

} // namespace

TEST_CASE("a note begins within one sample of its time", "[schedule]") {
    const auto synth = GENERATE("struck", "plucked", "bowed", "blown", "reed", "brass", "organ", "voice", "drums");
    const int rate = GENERATE(44100, 48000, 96000);
    // Places inside a block, at its edge, and one that falls between two samples.
    const musica::plan::Flicks start = GENERATE(musica::plan::Flicks(0), kPerSecond / 48000 * 256, kPerSecond / 7);
    const auto wave = side(sound(one(synth, {{start, kPerSecond / 4, 0, 60, 90}}, 1), rate), 0);
    CAPTURE(synth, rate, start);
    CHECK(std::abs(first(wave) - musica::plan::frame(start, rate)) <= 1);
}

TEST_CASE("the synth is in tune", "[synth]") {
    const int key = GENERATE(33, 60, 81, 100);
    const auto wave = side(sound(one("blown", {{0, kPerSecond, 0, key, 100}}, 1)), 0);
    const std::vector<float> middle(wave.begin() + (kRate / 10), wave.begin() + (kRate * 9 / 10));
    CAPTURE(key);
    CHECK_THAT(test::cents(test::pitch(middle, kRate), 440 * std::pow(2, (key - 69) / 12.0)), WithinAbs(0, 0.5));
}

TEST_CASE("a note stops when it should", "[synth]") {
    const auto tone = GENERATE("struck", "plucked", "bowed", "blown", "reed", "brass", "organ", "voice");
    auto wave = side(sound(one(tone, {{0, kPerSecond / 2, 0, 60, 100}}, 2)), 0);
    CAPTURE(tone);
    CHECK(peak({wave.begin(), wave.begin() + (kRate / 2)}) > 0.02);
    CHECK(peak({wave.begin() + kRate, wave.end()}) < 0.001);
}

TEST_CASE("a track fades in and out", "[schedule]") {
    auto plan = one("organ", {{0, kPerSecond * 4, 0, 60, 100}}, 4);
    const auto whole = side(sound(plan), 0);
    plan.tracks[0].fades = {{{0, 0}, {kPerSecond, 1}}, {{kPerSecond * 3, 1}, {kPerSecond * 4, 0}}};
    const auto faded = side(sound(plan), 0);
    const auto same = [&](int at, float gain) {
        return std::abs(faded[size_t(at)] - (whole[size_t(at)] * gain)) < 0.0001F;
    };
    CHECK(same(100, 100.0F / kRate));
    CHECK(same(kRate / 2, 0.5F));
    CHECK(same(kRate * 2, 1));
    CHECK(same(kRate * 7 / 2, 0.5F));
    CHECK(peak({faded.begin() + (std::ptrdiff_t(kRate) * 4), faded.end()}) == 0);
    // Starting in the middle gives the same loudness.
    Renderer renderer(plan, kRate);
    renderer.seek(kPerSecond * 7 / 2);
    CHECK(renderer.position() == kRate * 7 / 2);
}

TEST_CASE("the same music always sounds the same", "[schedule]") {
    std::vector<musica::plan::Note> notes;
    notes.reserve(300);
    for (int i = 0; i < 40; ++i) notes.push_back({kPerSecond / 16 * i, kPerSecond / 5, 0, 40 + i, 40 + (2 * i)});
    const auto plan = one(GENERATE("struck", "bowed", "drums"), notes, 3);
    CHECK(sound(plan) == sound(plan));
}

TEST_CASE("one key twice in a row is two notes", "[schedule]") {
    // The second begins exactly where the first ends.
    const auto wave =
        side(sound(one("organ", {{0, kPerSecond, 0, 60, 100}, {kPerSecond, kPerSecond, 0, 60, 100}}, 2)), 0);
    CHECK(peak({wave.begin() + (kRate * 18 / 10), wave.begin() + (kRate * 19 / 10)}) > 0.02);
    CHECK(double(wave.size()) / kRate < 2.5); // nothing is left sounding
}

TEST_CASE("gain and pan", "[mix]") {
    auto plan = one("organ", {{0, kPerSecond, 0, 60, 100}}, 1);
    const auto middle = sound(plan);
    CHECK(side(middle, 0) == side(middle, 1));
    plan.tracks[0].gain = 0.5;
    CHECK_THAT(peak(sound(plan)) / peak(middle), WithinAbs(0.5, 0.001));
    plan.tracks[0].pan = -1;
    CHECK(peak(side(sound(plan), 1)) < 1e-6);
    CHECK_THAT(peak(side(sound(plan), 0)) / peak(middle), WithinAbs(0.5 * std::sqrt(2), 0.001));
}

TEST_CASE("jumping gives the same sound as playing up to there", "[schedule]") {
    const auto plan = one("bowed", {{0, kPerSecond / 4, 0, 60, 90}, {kPerSecond, kPerSecond, 0, 67, 90}}, 2);
    Renderer renderer(plan, kRate);
    renderer.seek(kPerSecond);
    const auto jumped = all(renderer);
    const auto whole = sound(plan);
    REQUIRE(jumped.size() > size_t(kRate) * 2);
    // Up to a block: silence is measured in whole blocks. The first note has died away by then.
    double most = 0;
    for (size_t i = 0; i < size_t(kRate) * 2; ++i)
        most = std::max(most, std::abs(double(jumped[i]) - whole[i + (size_t(kRate) * 2)]));
    CHECK(most < 0.0005);
}

TEST_CASE("sounds from files are played at the right time", "[sampler]") {
    const auto folder = std::filesystem::temp_directory_path() / u8"musica-آزمایش";
    std::filesystem::create_directories(folder);
    musica::media::Audio tone{kRate, 1, test::sine(440, kRate, 2), {}};
    musica::media::writeAudio(folder / "a4.wav", tone);
    std::ofstream(folder / "test.sfz") << "<region> sample=a4.wav pitch_keycenter=69 ampeg_release=0.1\n";
    const auto name = (folder / "test.sfz").u8string();
    auto plan = one("", {{kPerSecond / 7, kPerSecond / 2, 0, 69, 127}}, 1);
    plan.tracks[0].sfz = std::string(name.begin(), name.end());
    const auto wave = side(sound(plan), 0);
    CHECK(std::abs(first(wave) - musica::plan::frame(kPerSecond / 7, kRate)) <= 2);
    CHECK(peak(wave) > 0.1);
    CHECK(sound(plan) == sound(plan));
    plan.tracks[0].sfz += 'x';
    CHECK_THROWS(sound(plan));
    std::filesystem::remove_all(folder);
}

TEST_CASE("a piece is saved as a file", "[file]") {
    const std::string ending = GENERATE(".wav", ".flac", ".mp3");
    const auto file =
        std::filesystem::temp_directory_path() / (u8"musica-موسیقی" + std::u8string(ending.begin(), ending.end()));
    auto plan = one("organ", {{0, kPerSecond, 0, 69, 127}}, 1);
    Renderer renderer(plan, kRate);
    const auto saved = musica::output::save(renderer, file, {0, {{"title", "Test"}}, {}, {}});
    const auto back = musica::media::readAudio(file, kRate);
    CAPTURE(ending);
    CHECK_THAT(double(back.frames()) / kRate, WithinAbs(saved.seconds, 0.06));
    CHECK_THAT(peak(back.samples), WithinAbs(saved.peak, 0.02));
    std::filesystem::remove(file);
}

TEST_CASE("a file that cannot be written is reported", "[file]") {
    Renderer renderer(one("organ", {{0, kPerSecond, 0, 69, 127}}, 1), kRate);
    const auto file = std::filesystem::temp_directory_path() / "no-such-folder" / GENERATE("a.wav", "a.mp3");
    CHECK_THROWS(musica::output::save(renderer, file, {}));
}

TEST_CASE("playing, pausing and jumping without dropouts", "[player]") {
    std::vector<musica::plan::Note> notes;
    notes.reserve(300);
    for (int i = 0; i < 300; ++i) notes.push_back({kPerSecond / 10 * i, kPerSecond / 5, 0, 40 + (i % 40), 80});
    const auto plan = one("struck", notes, 30);
    std::mutex mutex;
    musica::output::Player::Status last;
    auto seen = [&] {
        const std::scoped_lock lock(mutex);
        return last;
    };
    const auto wait = [](int ms) { std::this_thread::sleep_for(std::chrono::milliseconds(ms)); };
    musica::output::Player player(std::make_unique<Renderer>(plan, kRate), false, 1, [&](const auto& status) {
        const std::scoped_lock lock(mutex);
        last = status;
    });
    wait(600);
    CHECK(seen().position > kPerSecond / 4);
    CHECK(seen().position < kPerSecond);
    player.pause();
    wait(250);
    const auto paused = seen().position;
    wait(250);
    CHECK(seen().position == paused);
    player.resume();
    player.seek(kPerSecond * 10);
    wait(500);
    CHECK(seen().position > kPerSecond * 10);
    CHECK(seen().position < kPerSecond * 11);
    CHECK_FALSE(seen().ended);
    player.seek(kPerSecond * 30);
    wait(500);
    CHECK(seen().ended);
    player.seek(kPerSecond); // again after the end
    wait(400);
    CHECK_FALSE(seen().ended);
    CHECK(seen().dropouts == 0);
}

TEST_CASE("wrong plans are refused", "[plan]") {
    const auto good = nlohmann::json::parse(
        R"({"version":3,"length":10,"tracks":[{"synth":"struck"}],"notes":[{"start":0,"length":1,"track":0,"key":60,"velocity":1}]})");
    CHECK(musica::plan::read(good).notes.size() == 1);
    const auto patch =
        GENERATE(R"({"version":1})", R"({"version":"2"})", R"({"length":-1})", R"({"length":9e18})", R"({"tracks":[]})",
                 R"({"tracks":[{"gain":1e99}]})", R"({"tracks":[{"pan":2}]})", R"({"tracks":[{"bass":25}]})",
                 R"({"tracks":[{"even":-1}]})", R"({"tracks":[{"fades":[[{"at":0,"value":1.5}]]}]})",
                 R"({"tracks":[{"fades":[[{"at":5,"value":1},{"at":4,"value":1}]]}]})",
                 R"({"tracks":[{"room":{"seconds":99}}]})", R"({"clips":[{"start":0,"length":1,"track":0}]})",
                 R"({"clips":[{"start":0,"length":1,"track":7}]})",
                 R"({"notes":[{"start":0,"length":0,"track":0,"key":60,"velocity":1}]})",
                 R"({"notes":[{"start":0,"length":1,"track":0,"key":128,"velocity":1}]})",
                 R"({"notes":[{"start":0,"length":1,"track":-1,"key":60,"velocity":1}]})",
                 R"({"notes":[{"start":0,"length":1,"track":0,"key":60,"velocity":0}]})", R"({"notes":[{}]})",
                 R"({"tracks":[{"design":{"waves":[]}}]})", R"({"tracks":[{"design":{"waves":[{"shape":"round"}]}}]})",
                 R"({"tracks":[{"design":{"waves":[{"shape":"saw","octave":9}]}}]})",
                 R"({"tracks":[{"design":{"waves":[{"shape":"saw"}],"lowpass":{"hertz":5}}}]})",
                 R"({"tracks":[{"design":{"waves":[{"shape":"saw"}],"release":11}}]})",
                 R"({"tracks":[{"effects":[{"kind":"magic"}]}]})",
                 R"({"tracks":[{"effects":[{"kind":"lowpass","values":{"hertz":5}}]}]})",
                 R"({"tracks":[{"effects":[{"kind":"delay","values":{"seconds":9}}]}]})",
                 R"({"tracks":[{"effects":[{"kind":"delay","changes":{"feedback":[{"at":0,"value":1}]}}]}]})",
                 R"({"tracks":[{"bus":1}]})", R"({"tracks":[{"bus":-1}]})", R"({"buses":[{"bus":1}]})",
                 R"({"buses":[{"bus":2},{"bus":1}]})", R"({"effects":[{"kind":"lowpass","values":{"sharp":2}}]})",
                 R"({"notes":null,"tracks":4})");
    auto bad = good;
    bad.merge_patch(nlohmann::json::parse(patch));
    CAPTURE(patch);
    CHECK_THROWS(musica::plan::read(bad));
}

TEST_CASE("a room adds echoes that die away in time", "[room]") {
    auto plan = one("organ", {{0, kPerSecond * 2, 0, 60, 100}}, 2);
    const auto dry = sound(plan);
    plan.room = {1.5F, 0.3F};
    const auto wet = sound(plan);
    CHECK(wet == sound(plan));
    // Loudness in dB of what the room added, from one time in seconds to another.
    const auto added = [&](double from, double to) {
        double sum = 0;
        const auto a = size_t(from * kRate) * 2, b = size_t(to * kRate) * 2;
        for (size_t i = a; i < b; ++i) {
            const double x = i < wet.size() ? wet[i] - (i < dry.size() ? dry[i] : 0) : 0;
            sum += x * x;
        }
        return 10 * std::log10((sum / double(b - a)) + 1e-20);
    };
    CHECK(added(0, 0.012) < -150);
    const double full = added(1.2, 2);
    CHECK(added(2.3, 2.4) < full - 5);
    // 60 dB in 1.5 seconds is 20 dB in half a second.
    CHECK_THAT(added(2.3, 2.4) - added(2.8, 2.9), WithinAbs(20, 6));
    CHECK(peak(wet) < 2 * peak(dry));
}

TEST_CASE("a sound file can come with the plan", "[plan]") {
    const auto plan = musica::plan::read(nlohmann::json::parse(R"({"version": 3, "length": 705600000,
        "texts": {"/nowhere/x.sfz": "<region>\nsample=*sine\n"}, "tracks": [{"sfz": "/nowhere/x.sfz"}],
        "notes": [{"start": 0, "length": 705600000, "track": 0, "key": 69, "velocity": 100}]})"));
    CHECK(peak(sound(plan)) > 0.02);
}

TEST_CASE("a pedal has a place and a length, one after another", "[plan]") {
    const auto read = [](const std::string& pedals) {
        return musica::plan::read(nlohmann::json::parse(
            R"({"version": 3, "length": 9, "notes": [], "tracks": [{"synth": "struck", "pedals": )" + pedals + "}]}"));
    };
    const auto plan = read(R"([{"start": 1, "length": 3}, {"start": 4, "length": 2}])");
    REQUIRE(plan.tracks[0].pedals.size() == 2);
    CHECK(plan.tracks[0].pedals[1].start == 4);
    CHECK_THROWS(read(R"([{"start": 1, "length": 3}, {"start": 3, "length": 2}])"));
    CHECK_THROWS(read(R"([{"start": 1, "length": 0}])"));
    CHECK_THROWS(read(R"([{"start": -1, "length": 5}])"));
    CHECK_THROWS(read(R"([{"start": 1}])"));
}

TEST_CASE("a pedal starts its noise, and takes turns", "[sampler]") {
    auto plan = musica::plan::read(nlohmann::json::parse(R"({"version": 3, "length": 2822400000, "notes": [],
        "tracks": [{"sfz": "/nowhere/x.sfz", "pedals": [{"start": 0, "length": 705600000},
            {"start": 1411200000, "length": 705600000}]}],
        "texts": {"/nowhere/x.sfz":
            "<global>\nhikey=-1\nseq_length=2\non_locc300=64\non_hicc300=127\noff_by=7\noff_time=0.05\n<region>\nsample=*sine\npitch_keycenter=60\nseq_position=1\n<region>\nsample=*sine\npitch_keycenter=72\nseq_position=2\n<global>\nhikey=-1\non_locc300=0\non_hicc300=63\ngroup=7\n<region>\nsample=*silence\n"}})"));
    const auto wave = side(sound(plan), 0);
    const auto part = [&](double from, double to) {
        std::vector<float> out;
        for (auto i = size_t(from * 48000); i < size_t(to * 48000); ++i) out.push_back(wave[i]);
        return out;
    };
    const double first = test::pitch(part(0.2, 0.8), 48000), second = test::pitch(part(2.2, 2.8), 48000);
    CAPTURE(first, second);
    CHECK_THAT(test::cents(first, 261.626), WithinAbs(0, 20));
    CHECK_THAT(test::cents(second, 523.251), WithinAbs(0, 20));
    CHECK(peak(part(1.3, 1.9)) < 0.1 * peak(part(0.2, 0.8)));
}
