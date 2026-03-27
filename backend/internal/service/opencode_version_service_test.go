package service

import (
	"testing"

	pkgcopilot "github.com/Wei-Shaw/sub2api/internal/pkg/copilot"
	"github.com/stretchr/testify/require"
)

func TestStaticOpenCodeVersionServiceUserAgent(t *testing.T) {
	t.Parallel()

	svc := NewStaticOpenCodeVersionService()
	require.Equal(t, pkgcopilot.DefaultOpenCodeUserAgent, svc.UserAgent())
}
