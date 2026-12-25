// Finds the notes in what the model of Basic Pitch says. This is note_creation.py of Basic Pitch
// 0.4.0 (Copyright 2022 Spotify AB, Apache-2.0), written again in C++. The results are the same.
#pragma once

#include <cstddef>
#include <vector>

namespace musica::listen {

constexpr int kRate = 22050;        // samples per second that the model was made for
constexpr int kHop = 256;           // samples from one frame to the next
constexpr int kWindow = 43844;      // samples that the model hears at once, about two seconds
constexpr int kWindowFrames = 172;  // frames that it answers with
constexpr int kKeys = 88;           // of a piano
constexpr int kLowest = 21;         // the MIDI number of its lowest key
constexpr double kShortest = 127.7; // milliseconds

// How sure the model is, from 0 to 1, for each frame and key.
struct Heard {
    std::vector<float> sounding; // frames times kKeys numbers
    std::vector<float> starting; // the same, for the starts of notes

    size_t frames() const { return sounding.size() / kKeys; }
};

struct Note {
    double from, to; // seconds
    int key;         // MIDI number
    double strength; // how sure the model is of the sound, from 0 to 1
    double attack;   // how sure it is that a note starts here, from 0 to 1
};

// The notes in the order of their starts. Those that are not longer than `shortest`
// milliseconds are left out.
std::vector<Note> findNotes(const Heard& heard, double shortest = kShortest);

} // namespace musica::listen
