package main

import (
	"testing"
	"time"

	"github.com/maxb1906/socle/v2/suite/conformance"
)

// Conformité au contrat suite v2 (kit du socle).
func TestSuiteConformance(t *testing.T) {
	exe := conformance.Build(t, ".", "")
	conformance.Test(t, conformance.Options{Command: []string{exe}, Tool: "baluchon", Profiles: []string{"detection"}, Deadline: 2 * time.Minute})
}
