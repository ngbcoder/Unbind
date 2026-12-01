package engine

import (
	"context"
	"testing"

	"github.com/ngbcoder/Unbind/internal/naming"
	"github.com/ngbcoder/Unbind/internal/settings"
)

func TestConvertEmpty(t *testing.T) {
	s := settings.DefaultSettings()
	c := New(s, &naming.Resources{}, "")
	if err := c.Convert(context.Background(), nil, nil, nil); err != nil {
		t.Fatal(err)
	}
}
