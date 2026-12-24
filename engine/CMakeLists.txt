cmake_minimum_required(VERSION 3.28)
project(muse_engine VERSION 0.0.0 LANGUAGES C CXX)

set(CMAKE_CXX_STANDARD 20)
set(CMAKE_CXX_STANDARD_REQUIRED ON)
set(CMAKE_CXX_EXTENSIONS OFF)

option(MUSE_TESTS "Build the engine tests" ON)

include(cmake/dependencies.cmake)

add_executable(muse-engine src/main.cpp)
target_compile_definitions(muse-engine PRIVATE MUSE_ENGINE_VERSION="${PROJECT_VERSION}-dev")

if(MUSE_TESTS)
    enable_testing()
    add_executable(muse-deps-test tests/deps_test.cpp)
    target_link_libraries(muse-deps-test PRIVATE
        muse_miniaudio sfizz::static nlohmann_json::nlohmann_json muse_doctest)
    add_test(NAME deps COMMAND muse-deps-test)
endif()
