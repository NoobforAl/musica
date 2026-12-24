#include "media/audio_file.h"
#include "signal.h"

#include <catch2/catch_test_macros.hpp>
#include <catch2/generators/catch_generators.hpp>
#include <catch2/matchers/catch_matchers_exception.hpp>
#include <catch2/matchers/catch_matchers_floating_point.hpp>
#include <catch2/matchers/catch_matchers_string.hpp>

#include <filesystem>
#include <fstream>

using namespace muse::media;
using Catch::Matchers::ContainsSubstring;
using Catch::Matchers::MessageMatches;
using Catch::Matchers::WithinAbs;
namespace fs = std::filesystem;

namespace {

fs::path temp(const fs::path& name) {
    const auto folder = fs::temp_directory_path() / "muse-audio-file-test";
    fs::create_directories(folder);
    return folder / name;
}

// A4 on the left, E5 on the right, so swapped or mixed channels are noticed.
Audio twoNotes(int rate = 48000) {
    const auto left = test::sine(440, rate, 2), right = test::sine(660, rate, 2);
    Audio audio{.rate = rate, .channels = 2, .samples = {}, .tags = {}};
    for (size_t i = 0; i < left.size(); ++i) audio.samples.insert(audio.samples.end(), {left[i], right[i]});
    return audio;
}

// One channel, without the first and last quarter second.
std::vector<float> middle(const Audio& audio, int channel) {
    std::vector<float> out;
    for (size_t i = audio.rate / 4; i + audio.rate / 4 < audio.frames(); ++i)
        out.push_back(audio.samples[i * audio.channels + channel]);
    return out;
}

} // namespace

TEST_CASE("FFmpeg is an LGPL build", "[ffmpeg]") {
    CHECK_THAT(ffmpegLicense(), Catch::Matchers::StartsWith("LGPL"));
}

TEST_CASE("sound survives being written and read", "[ffmpeg]") {
    struct Format { const char* ending; double noise; };
    const auto format = GENERATE(Format{"wav", -80}, Format{"flac", -100}, Format{"mp3", -40},
                                 Format{"m4a", -40}, Format{"opus", -30}, Format{"ogg", -30});
    const int rate = GENERATE(44100, 48000);
    CAPTURE(format.ending, rate);

    auto audio = twoNotes(rate);
    audio.tags = {{"title", "Dies irae"}, {"copyright", "CC0-1.0"}};
    const auto file = temp(std::string("sound.") + format.ending);
    writeAudio(file, audio);
    const auto back = readAudio(file, 48000);
    fs::remove(file);

    CHECK(back.rate == 48000);
    REQUIRE(back.channels == 2);
    CHECK_THAT(double(back.frames()) / back.rate, WithinAbs(2, 0.06));
    CHECK_THAT(test::cents(test::pitch(middle(back, 0), 48000), 440), WithinAbs(0, 0.5));
    CHECK_THAT(test::cents(test::pitch(middle(back, 1), 48000), 660), WithinAbs(0, 0.5));
    CHECK(test::noise(middle(back, 0), 440, 48000) < format.noise);
    CHECK(back.tags.at("title") == "Dies irae");
    CHECK(back.tags.at("copyright") == "CC0-1.0");
}

TEST_CASE("changing the sample rate keeps the sound clean", "[ffmpeg]") {
    const auto out = resample(twoNotes(44100), 96000);
    CHECK_THAT(double(out.frames()) / 96000, WithinAbs(2, 0.001));
    CHECK_THAT(test::cents(test::pitch(middle(out, 0), 96000), 440), WithinAbs(0, 0.1));
    CHECK(test::noise(middle(out, 0), 440, 96000) < -80);
}

TEST_CASE("file names in any language work", "[ffmpeg]") {
    const auto file = temp(fs::path(u8"موسیقی آرام.flac"));
    writeAudio(file, twoNotes());
    CHECK(fs::exists(file));
    CHECK(readAudio(file, 48000).frames() == 96000);
    fs::remove(file);
}

TEST_CASE("bad files give a clear message", "[ffmpeg]") {
    CHECK_THROWS_MATCHES(readAudio(temp("missing.mp3"), 48000), std::runtime_error,
                         MessageMatches(ContainsSubstring("cannot open")));
    CHECK_THROWS_MATCHES(writeAudio(temp("sound.unknown"), twoNotes()), std::runtime_error,
                         MessageMatches(ContainsSubstring("unknown sound format")));

    const auto text = temp("text.mp3");
    std::ofstream(text) << "This is not music.";
    CHECK_THROWS_AS(readAudio(text, 48000), std::runtime_error);
    fs::remove(text);
}

TEST_CASE("a playlist cannot make Muse open the internet", "[ffmpeg]") {
    const auto list = temp("list.m3u8");
    std::ofstream(list) << "#EXTM3U\n#EXT-X-TARGETDURATION:1\n#EXTINF:1,\nhttp://127.0.0.1:9/a.ts\n#EXT-X-ENDLIST\n";
    CHECK_THROWS_AS(readAudio(list, 48000), std::runtime_error);
    fs::remove(list);
}
