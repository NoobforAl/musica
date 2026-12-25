// Runs the model of Basic Pitch with ONNX Runtime.
#pragma once

#include <filesystem>
#include <memory>
#include <vector>

#include "listen/notes.h"

namespace musica::listen {

class Model {
public:
    // The folder has the model and ONNX Runtime. Throws std::runtime_error if one does not work.
    explicit Model(const std::filesystem::path& folder);
    Model(const Model&) = delete;
    Model& operator=(const Model&) = delete;
    ~Model();

    // Listens to one channel of sound with kRate samples per second.
    Heard hear(const std::vector<float>& sound);

private:
    struct Runtime;
    std::unique_ptr<Runtime> runtime_;
};

} // namespace musica::listen
