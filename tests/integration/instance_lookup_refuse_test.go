package integration

import (
	"testing"
)

func TestInstanceLookupRefuse(t *testing.T) {
	bin := supervisorBin(t)
	env, regPath := isolatedEnv(t)

	specs := []struct {
		name                string
		command             string
		badUsage            [][]string
		assertRegistryAfter bool
	}{
		{
			name:    "screenshot",
			command: "screenshot",
			badUsage: [][]string{
				{"screenshot"},
				{"screenshot", "   "},
				{"screenshot", "some-id", "extra"},
			},
			assertRegistryAfter: true,
		},
		{
			name:    "html",
			command: "html",
			badUsage: [][]string{
				{"html"},
				{"html", "   "},
				{"html", "some-id", "extra"},
			},
		},
	}

	for _, spec := range specs {
		t.Run(spec.name, func(t *testing.T) {
			assertUsageExit2(t, bin, env, spec.badUsage, nil)
			assertInstanceNotFound(t, bin, env, spec.command, "missing-id")

			seedStartingAndStopped(t, regPath, nil)
			assertInstanceNotRunning(t, bin, env, spec.command, "start1", "stop1")

			if spec.assertRegistryAfter {
				left := readDoc(t, regPath)
				if len(left.Instances) != 2 {
					t.Fatalf("registry changed: %+v", left.Instances)
				}
			}
		})
	}
}
