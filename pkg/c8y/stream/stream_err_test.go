package stream_test

import (
	"context"
	"errors"
	"testing"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/stream"
	"github.com/stretchr/testify/assert"
)

func TestConfigErr(t *testing.T) {
	want := errors.New("refused")
	cleanups := 0
	s := stream.New[string](stream.Config[string]{Ctx: context.Background(), Err: want, Cleanup: func() { cleanups++ }})

	assert.ErrorIs(t, s.Err(), want, "the error is there before the stream is read")
	var got []error
	for _, err := range s.Items() {
		got = append(got, err)
	}
	assert.Equal(t, []error{want}, got)
	for range s.Items() {
		t.Fatal("the error is yielded once")
	}
	assert.NoError(t, s.Close())
	assert.NoError(t, s.Close())
	assert.Equal(t, 1, cleanups)
	assert.ErrorIs(t, s.Err(), want)
}

func TestConfigErr_Documents(t *testing.T) {
	want := errors.New("refused")
	s := stream.New[string](stream.Config[string]{Err: want})
	var got []error
	for _, err := range s.Documents() {
		got = append(got, err)
	}
	assert.Equal(t, []error{want}, got)
}

func TestConfigErr_Closed(t *testing.T) {
	s := stream.New[string](stream.Config[string]{Err: errors.New("refused")})
	assert.NoError(t, s.Close())
	for range s.Items() {
		t.Fatal("a closed stream yields nothing")
	}
}
