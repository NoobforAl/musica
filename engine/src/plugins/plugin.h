// A plugin from someone else, seen from Musica. It runs in a program of its own, so a plugin that
// crashes, hangs or sends broken numbers only silences itself.
#pragma once

#include <chrono>
#include <cstdint>
#include <memory>
#include <string>
#include <vector>

#include "plan/plan.h"
#include "voices/instrument.h"

namespace musica::plugins {

class Child;
struct Event;

// One running plugin with two channels.
class Plugin {
public:
    // Starts it. Loading goes on in the background until ready is called.
    Plugin(const plan::Plugin& plugin, int rate, bool instrument);
    Plugin(const Plugin&) = delete;
    Plugin& operator=(const Plugin&) = delete;
    ~Plugin();

    bool ready();                            // waits until it is loaded; false if it cannot be used
    int latency() const { return latency_; } // samples, once it is ready

    void note(int offset, int key, int velocity); // for the next block; velocity 0 ends it
    void silence();

    // One block, from at on. begin gives it away and end takes it back, so that several plugins
    // can work at the same time. If the plugin has failed, end returns false and changes nothing.
    void begin(const float* left, const float* right, int frames, std::int64_t at);
    bool end(float* left, float* right, int frames);

    // Why it stopped, in a sentence for people. Empty if all is well.
    const std::string& trouble() const { return trouble_; }

    // How long to wait for an answer. While music is heard there is less time.
    static void patience(std::chrono::milliseconds longest);

private:
    struct Param {
        std::uint32_t id;
        float value;
        std::vector<std::pair<std::int64_t, float>> changes;
        float last;
        float at(std::int64_t time) const;
    };

    void fail(const std::string& why);
    void add(const Event& event);

    std::string name_;
    std::unique_ptr<Child> child_; // none once it has failed
    std::vector<Param> params_;
    std::string trouble_;
    int latency_ = 0;
    std::vector<Event> events_; // for the next block; the plugin cannot reach them here
    int rate_;
    bool loaded_ = false, asked_ = false, fresh_ = true;
};

std::unique_ptr<voices::Instrument> makeInstrument(std::unique_ptr<Plugin> plugin);

} // namespace musica::plugins
