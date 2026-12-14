package userclient

import (
	"context"

	pb "github.com/go-park-mail-ru/2026_2_OnlySeans/shared/proto/user"
)

func (c *userClient) ReadProfileIdentity(ctx context.Context, req *pb.ReadProfileIdentityRequest) (*pb.ReadProfileIdentityResponse, error) {
	return c.client.ReadProfileIdentity(ctx, req)
}
func (c *userClient) ReadProfileSection(ctx context.Context, req *pb.ReadProfileSectionRequest) (*pb.ReadProfileSectionResponse, error) {
	return c.client.ReadProfileSection(ctx, req)
}
func (c *userClient) SetProfilePrivacy(ctx context.Context, req *pb.SetProfilePrivacyRequest) (*pb.SetProfilePrivacyResponse, error) {
	return c.client.SetProfilePrivacy(ctx, req)
}
