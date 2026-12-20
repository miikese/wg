// Package config loads AI tunables and difficulty profiles from content.
//
// Planned files (per docs/ai-design.md §9): difficulty profiles (easy,
// normal, hard, veteran) covering reaction time, accuracy, damage, health,
// vision/hearing range and flank chance, plus AI tick rate and budgets.
// Values are range-validated at load like other content packages; invalid
// profiles fail startup with a clear error. No wall-hack or free-aim fields
// exist in any profile.
package config
