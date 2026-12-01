package middleware

import (
	"context"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/accountrole"
)

type userIDCtxKey struct{}

func ContextWithUserID(ctx context.Context, id int64) context.Context {
	return context.WithValue(ctx, userIDCtxKey{}, id)
}

func UserIDFromContext(ctx context.Context) (int64, bool) {
	id, ok := ctx.Value(userIDCtxKey{}).(int64)
	return id, ok
}

type userRoleCtxKey struct{}

func ContextWithRole(ctx context.Context, role accountrole.Role) context.Context {
	return context.WithValue(ctx, userRoleCtxKey{}, role)
}

func RoleFromContext(ctx context.Context) (accountrole.Role, bool) {
	role, ok := ctx.Value(userRoleCtxKey{}).(accountrole.Role)
	return role, ok
}
