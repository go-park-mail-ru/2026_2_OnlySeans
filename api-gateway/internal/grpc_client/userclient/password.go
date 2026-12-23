package userclient

import (
	"context"

	pb "github.com/go-park-mail-ru/2026_2_OnlySeans/shared/proto/user"
)

func (c *userClient) ChangePassword(ctx context.Context, userID int64, current, next string) error {
	_, err := c.client.ChangePassword(ctx, &pb.ChangePasswordRequest{
		UserId: userID, CurrentPassword: current, NewPassword: next,
	})

	return err
}
