package bootstrap

import (
	"context"
	"testing"
)

func TestSetupRejectsInvalidSource(t *testing.T) {
	if _, err := Setup(context.Background(), t.TempDir(), t.TempDir(), "main", nil); err == nil {
		t.Fatal("accepted unpinned engine version")
	}
	if _, err := Setup(context.Background(), t.TempDir(), t.TempDir(), "dev", nil); err == nil {
		t.Fatal("accepted source without central tool manifest")
	}
}
