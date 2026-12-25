// Starts musica-plugin-host and takes turns with it. link_windows.cpp and link_posix.cpp do the
// same thing for their systems.
#pragma once

#include <chrono>
#include <memory>

#include "plugins/shared.h"

namespace musica::plugins {

enum class Answer : std::uint8_t { yes, gone, late };

// Musica's side. The other program ends together with this, also in the middle of its work.
class Child {
public:
    // Throws std::runtime_error if the program does not start. fill writes the first part of
    // the memory. The host answers once by itself, when it is ready or has failed.
    explicit Child(void (*fill)(Shared&, const void*), const void* from);
    Child(const Child&) = delete;
    Child& operator=(const Child&) = delete;
    ~Child();

    Shared& shared() const;
    void ask() const;
    Answer wait(std::chrono::milliseconds longest) const;

private:
    struct System;
    std::unique_ptr<System> system_;
};

// The host's side.
class Parent {
public:
    // Takes what the command line gives. Throws std::runtime_error if it is not from Musica.
    Parent(const char* memory, const char* first, const char* second);
    Parent(const Parent&) = delete;
    Parent& operator=(const Parent&) = delete;
    ~Parent();

    Shared& shared() const;
    bool wait() const; // false when Musica is gone
    void answer() const;

private:
    struct System;
    std::unique_ptr<System> system_;
};

} // namespace musica::plugins
