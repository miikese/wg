//go:build race

package bot_test

// Race instrumentation changes scheduling and CPU cost; correctness checks
// remain identical, while production performance is verified without -race.
const raceInstrumentation = true
