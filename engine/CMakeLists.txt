cmake_minimum_required(VERSION 3.24)
project(muse_engine VERSION 0.0.0 LANGUAGES CXX)

set(CMAKE_CXX_STANDARD 20)
set(CMAKE_CXX_STANDARD_REQUIRED ON)
set(CMAKE_CXX_EXTENSIONS OFF)

add_executable(muse-engine src/main.cpp)
target_compile_definitions(muse-engine PRIVATE MUSE_ENGINE_VERSION="${PROJECT_VERSION}-dev")
