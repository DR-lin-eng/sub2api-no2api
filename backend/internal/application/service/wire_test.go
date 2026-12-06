package service

import (
	"testing"
	"testing/synctest"
	"time"

	background "github.com/DR-lin-eng/sub2api-no2api/internal/application/background"
	"github.com/stretchr/testify/require"
)

func TestProvideTimingWheelService_Starts(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		svc, err := background.ProvideTimingWheelService()
		require.NoError(t, err)
		defer svc.Stop()
		fired := make(chan struct{}, 1)
		svc.Schedule("once", time.Second, func() { fired <- struct{}{} })
		time.Sleep(time.Second)
		synctest.Wait()
		require.Len(t, fired, 1)
	})
}
