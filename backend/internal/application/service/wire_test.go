package service

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"
)

func TestProvideTimingWheelService_Starts(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		svc, err := ProvideTimingWheelService()
		require.NoError(t, err)
		defer svc.Stop()
		fired := make(chan struct{}, 1)
		svc.Schedule("once", time.Second, func() { fired <- struct{}{} })
		time.Sleep(time.Second)
		synctest.Wait()
		require.Len(t, fired, 1)
	})
}
