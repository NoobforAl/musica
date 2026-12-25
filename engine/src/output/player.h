// Plays a piece through the speakers.
#pragma once

#include <functional>
#include <memory>
#include <string>
#include <vector>

#include "schedule/renderer.h"

namespace musica::output {

class Player {
public:
    struct Status {
        plan::Flicks position = 0; // what is heard now
        bool ended = false;
        long long dropouts = 0;            // samples that were not ready in time
        double held = 0;                   // decibels that the loudest moment was turned down to fit
        std::vector<std::string> troubles; // with plugins, each told once
    };

    // report is called about ten times a second and once at the end, from another thread.
    // With speakers false, everything runs in the same way but nothing is heard.
    Player(std::unique_ptr<schedule::Renderer> renderer, bool speakers, float volume,
           std::function<void(const Status&)> report);
    Player(const Player&) = delete;
    Player& operator=(const Player&) = delete;
    ~Player(); // stops at once

    void pause();
    void resume();
    void seek(plan::Flicks time);
    void volume(float value); // from 0 to 1, heard at once

    static int rate(); // samples per second that the player needs

private:
    struct State;
    std::unique_ptr<State> state_;
};

} // namespace musica::output
