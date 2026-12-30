package repository

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestCheckRelease(t *testing.T) {
	assert.NoError(t, checkRelease(2, 0, 2))
	assert.NoError(t, checkRelease(2, 1, 1))
	assert.ErrorIs(t, checkRelease(2, 1, 2), ErrReleaseExceedsReserved)
	assert.ErrorIs(t, checkRelease(2, 2, 1), ErrReleaseExceedsReserved)
	assert.ErrorIs(t, checkRelease(0, 0, 1), ErrReservationNotFound)
}
