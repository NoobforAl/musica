#include "listen/notes.h"

#include <catch2/catch_approx.hpp>
#include <catch2/catch_test_macros.hpp>

using musica::listen::findNotes;
using musica::listen::Heard;
using musica::listen::kKeys;

namespace {

Heard silence(int frames) {
    Heard h;
    h.sounding.resize(size_t(frames) * kKeys);
    h.starting.resize(size_t(frames) * kKeys);
    return h;
}

void sound(Heard& h, int key, int from, int to, float strength) {
    for (int f = from; f < to; ++f) h.sounding[size_t(f) * kKeys + key - 21] = strength;
}

void start(Heard& h, int key, int at) { h.starting[size_t(at) * kKeys + key - 21] = 0.9F; }

} // namespace

TEST_CASE("Notes are found where they start", "[listen]") {
    Heard h = silence(300);
    sound(h, 60, 50, 140, 0.8F);
    start(h, 60, 50);
    start(h, 60, 100); // struck again while it sounds
    sound(h, 67, 100, 140, 0.6F);
    start(h, 67, 100);
    const auto notes = findNotes(h);
    REQUIRE(notes.size() == 3);
    CHECK(notes[0].key == 60);
    CHECK(notes[0].from == Catch::Approx(50 * 256 / 22050.0));
    CHECK(notes[0].to == Catch::Approx(100 * 256 / 22050.0));
    CHECK(notes[0].strength == Catch::Approx(0.8));
    CHECK(notes[1].key == 60);
    CHECK(notes[2].key == 67);
    CHECK(notes[2].from == notes[1].from);
}

TEST_CASE("A sound without a clear start is a note too", "[listen]") {
    Heard h = silence(300);
    for (int f = 60; f < 100; ++f) h.sounding[size_t(f) * kKeys + 40] = 0.4F + 0.005F * float(f - 60);
    start(h, 21, 5); // a start without a sound is none
    const auto notes = findNotes(h);
    REQUIRE(notes.size() == 1);
    CHECK(notes[0].key == 61);
    CHECK(notes[0].to > notes[0].from);
}

TEST_CASE("Short sounds, silence and nothing", "[listen]") {
    Heard h = silence(300);
    sound(h, 108, 50, 58, 0.9F); // 93 ms, on the highest key
    start(h, 108, 50);
    CHECK(findNotes(h).empty());
    CHECK(findNotes(h, 60).size() == 1);
    CHECK(findNotes(silence(300)).empty());
    CHECK(findNotes(silence(0)).empty());
    CHECK(findNotes(silence(2)).empty());
    h.starting.pop_back();
    CHECK(findNotes(h).empty());
}
