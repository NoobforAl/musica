// Opens ONNX Runtime, for the programs that run a model.
#pragma once

#define ORT_API_MANUAL_INIT // the library is opened by hand, not when the program starts
#include <onnxruntime_cxx_api.h>

#include <filesystem>

namespace musica::listen {

// Opens the library. Nothing else of ONNX Runtime may exist before, not even something empty:
// taking it away again would already need the library.
struct Library {
    explicit Library(const std::filesystem::path& folder);
};

// A model that is ready to answer.
struct Runtime {
    Library library; // stays the first
    Ort::Env env;
    Ort::Session session;

    // The folder has ONNX Runtime. Throws std::runtime_error if it is missing or does not start.
    Runtime(const std::filesystem::path& folder, const std::filesystem::path& model, unsigned mostThreads);
};

} // namespace musica::listen
