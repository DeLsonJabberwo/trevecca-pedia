package components

import "context"

type navigationRolesContextKey struct{}

func WithNavigationRoles(ctx context.Context, roles []string) context.Context {
	return context.WithValue(ctx, navigationRolesContextKey{}, roles)
}

func canViewDashboard(ctx context.Context) bool {
	roles, _ := ctx.Value(navigationRolesContextKey{}).([]string)
	for _, role := range roles {
		if role == "moderator" || role == "admin" {
			return true
		}
	}
	return false
}
