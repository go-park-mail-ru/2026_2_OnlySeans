package releases

import (
	"testing"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/tests/testutil"
)

func TestJSONContracts(t *testing.T) {
	testutil.CheckJSON(t, true,
		notificationDTO{},
		notificationPageResponse{},
		pushConfigurationResponse{},
		pushKeys{},
		pushSubscriptionRequest{},
		subscriptionRequest{},
		unreadNotificationCountResponse{},
	)
	testutil.CheckJSON(t, false,
		releaseDTO{},
		releasePageResponse{},
	)
}
