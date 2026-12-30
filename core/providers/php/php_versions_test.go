package php

import (
	"testing"

	"github.com/Masterminds/semver/v3"
	"github.com/stretchr/testify/require"
)

func TestComposerPHPConstraint(t *testing.T) {
	tests := []struct {
		constraint      string
		allowed, denied []string
	}{
		{"^8.3", []string{"8.3.0", "8.4.3"}, []string{"8.2.9", "9.0.0"}},
		{">= 8.4.1 < 8.5", []string{"8.4.1", "8.4.3"}, []string{"8.4.0", "8.5.0"}},
		{"~8.3", []string{"8.3.1", "8.4.2"}, []string{"8.2.9", "9.0.0"}},
		{"~8.3.1", []string{"8.3.1", "8.3.10"}, []string{"8.3.0", "8.4.0"}},
		{"^7.4|^8.3", []string{"7.4.1", "8.4.2"}, []string{"8.0.0", "9.0.0"}},
		{"8.4", []string{"8.4.0"}, []string{"8.4.1", "8.5.0"}},
		{"8.4.*", []string{"8.4.0", "8.4.3"}, []string{"8.3.10", "8.5.0"}},
		{"<=8.4", []string{"8.3.10", "8.4.0"}, []string{"8.4.1", "8.5.0"}},
		{"!=8.4", []string{"8.4.1", "8.5.0"}, []string{"8.4.0"}},
	}
	for _, tc := range tests {
		t.Run(tc.constraint, func(t *testing.T) {
			constraint, err := composerPHPConstraint(tc.constraint)
			require.NoError(t, err)
			for _, v := range tc.allowed {
				require.True(t, constraint.Check(semver.MustParse(v)), "expected %s to match %s", v, tc.constraint)
			}
			for _, v := range tc.denied {
				require.False(t, constraint.Check(semver.MustParse(v)), "expected %s not to match %s", v, tc.constraint)
			}
		})
	}
	_, err := composerPHPConstraint("dev-main")
	require.Error(t, err)
}
