package tools

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestClampListLimit(t *testing.T) {
	for in, want := range map[int]int{
		-5: defaultListLimit, 0: defaultListLimit, 1: 1, 50: 50, 200: 200, 201: maxListLimit, 1 << 30: maxListLimit,
	} {
		assert.Equal(t, want, clampListLimit(in), "limit %d", in)
	}
}
