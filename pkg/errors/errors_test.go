package errors_test

import (
	"testing"

	pkgerrors "github.com/LiXiaolong/echosoul/pkg/errors"
	"github.com/stretchr/testify/assert"
)

func TestSentinels_AreDistinct(t *testing.T) {
	assert.NotEqual(t, pkgerrors.ErrNotFound, pkgerrors.ErrInvalidInput)
	assert.NotEqual(t, pkgerrors.ErrNotFound, pkgerrors.ErrInternal)
	assert.NotEqual(t, pkgerrors.ErrInvalidInput, pkgerrors.ErrInternal)
}

func TestNotFound(t *testing.T) {
	err := pkgerrors.NotFound("document abc")
	assert.ErrorIs(t, err, pkgerrors.ErrNotFound)
	assert.Contains(t, err.Error(), "document abc")
	assert.True(t, pkgerrors.IsNotFound(err))
}

func TestInvalidInput(t *testing.T) {
	err := pkgerrors.InvalidInput("title is required")
	assert.ErrorIs(t, err, pkgerrors.ErrInvalidInput)
	assert.Contains(t, err.Error(), "title is required")
	assert.True(t, pkgerrors.IsInvalidInput(err))
}

func TestInternal(t *testing.T) {
	err := pkgerrors.Internal("db connection failed")
	assert.ErrorIs(t, err, pkgerrors.ErrInternal)
	assert.Contains(t, err.Error(), "db connection failed")
	assert.True(t, pkgerrors.IsInternal(err))
}

func TestIs_DoesNotCrossMatch(t *testing.T) {
	assert.False(t, pkgerrors.IsNotFound(pkgerrors.ErrInternal))
	assert.False(t, pkgerrors.IsInvalidInput(pkgerrors.ErrNotFound))
	assert.False(t, pkgerrors.IsInternal(pkgerrors.ErrInvalidInput))
}

func TestIs_NilError(t *testing.T) {
	assert.False(t, pkgerrors.IsNotFound(nil))
	assert.False(t, pkgerrors.IsInvalidInput(nil))
	assert.False(t, pkgerrors.IsInternal(nil))
}
