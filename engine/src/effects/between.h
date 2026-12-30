// Values between known ones.
#pragma once

#include <algorithm>
#include <cmath>
#include <cstdint>
#include <iterator>
#include <vector>

namespace musica::effects {

struct Point {
    std::int64_t at; // in samples
    float value;
};
using Curve = std::vector<Point>; // by time, and never empty when it is asked

// Between two points a value changes evenly. For a frequency, even means the same number of
// octaves in the same time, because that is how it sounds.
inline float value(const Curve& curve, std::int64_t at, bool octaves = false) {
    const auto after = std::partition_point(curve.begin(), curve.end(), [&](const Point& p) { return p.at <= at; });
    if (after == curve.begin()) return curve.front().value;
    if (after == curve.end()) return curve.back().value;
    const auto& before = *std::prev(after);
    const auto done = float(at - before.at), all = float(after->at - before.at);
    if (octaves) return before.value * std::pow(after->value / before.value, done / all);
    return before.value + ((after->value - before.value) * done / all);
}

// A smooth line through four samples, at a place between b and c.
inline double smooth(double a, double b, double c, double d, double t) {
    const double c1 = (c - a) / 2, c2 = a - (2.5 * b) + (2 * c) - (d / 2), c3 = ((d - a) / 2) + (1.5 * (b - c));
    return (((((c3 * t) + c2) * t) + c1) * t) + b;
}

} // namespace musica::effects
