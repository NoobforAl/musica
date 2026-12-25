// The conversation with the musica command: one JSON message on each line. docs/spec/protocol.md
// lists the messages.
#pragma once

#include <iosfwd>
#include <string>

namespace musica::protocol {

constexpr int kVersion = 1;

// Answers messages until "quit" or the end of the input. Returns the exit code of the program.
int serve(std::istream& in, std::ostream& out, const std::string& engineVersion);

} // namespace musica::protocol
