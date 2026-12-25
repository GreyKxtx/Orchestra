//go:build race

package dbschema

// part is how much of the bound on work the tests of cost are given: the race
// detector makes every step several times slower.
const part = 4
