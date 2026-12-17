// Package kessel provides Kessel inventory client integration for workspace-based authorization.
//
// Coded in collaboration with AI
package kessel

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"strings"
	"time"

	"playbook-dispatcher/internal/common/utils"

	"github.com/patrickmn/go-cache"
	kesselv2 "github.com/project-kessel/kessel-sdk-go/kessel/inventory/v1beta2"
	"github.com/redhatinsights/platform-go-middlewares/v2/identity"
	"github.com/redhatinsights/platform-go-middlewares/v2/request_id"
	"go.uber.org/zap"
	"golang.org/x/sync/singleflight"
)

// KesselClientWithCache wraps the Kessel inventory client with application caching
type KesselClientWithCache struct {
	client            kesselv2.KesselInventoryServiceClient
	applicationCache  *cache.Cache
	applicationFlight singleflight.Group
	// permissionCheckFunc allows injecting a custom permission check function for testing
	// Defaults to CheckApplicationPermissions if nil
	permissionCheckFunc func(ctx context.Context, workspaceID string, serviceFilter string, log *zap.SugaredLogger) ([]string, error)
}

// NewKesselClientWithCache creates a new Kessel client wrapper with caching
func NewKesselClientWithCache(client kesselv2.KesselInventoryServiceClient) *KesselClientWithCache {
	return &KesselClientWithCache{
		client:              client,
		applicationCache:    cache.New(1*time.Minute, 30*time.Second),
		permissionCheckFunc: nil, // Will use CheckApplicationPermissions by default
	}
}

func getUserIDFromContext(ctx context.Context) string {
	// Extract identity from context
	// Note: In v2, GetIdentity returns an empty XRHID if identity is not in context
	xrhid := identity.GetIdentity(ctx)

	// Check if we got a valid identity (non-empty Type indicates presence)
	if xrhid.Identity.Type == "" {
		return ""
	}

	// Extract user ID based on identity type
	switch xrhid.Identity.Type {
	case "User":
		if xrhid.Identity.User != nil {
			return xrhid.Identity.User.UserID
		}
	case "ServiceAccount":
		if xrhid.Identity.ServiceAccount != nil {
			return xrhid.Identity.ServiceAccount.UserId
		}
	}

	return ""
}

// hashCacheKey creates a SHA-256 digest of the combined cache key components.
// Non-security use: this digest is only an in-process cache key, not a
// signature, integrity check, or credential. SHA-256 is intentional.
// Uses colon as delimiter to prevent ambiguity (e.g., "a"+"bc" vs "ab"+"c")
func hashCacheKey(parts ...string) string {
	combined := strings.Join(parts, ":")
	hash := sha256.Sum256([]byte(combined))
	return fmt.Sprintf("%x", hash)
}

func (r *rbacClientImpl) GetDefaultWorkspaceIDWithCache(ctx context.Context, orgID string) (string, error) {
	reqID := request_id.GetReqID(ctx)
	userID := getUserIDFromContext(ctx)

	// Validate all cache key components (security: prevent cache leakage)
	if reqID == "" {
		return "", errors.New("request_id is required for caching")
	}
	if orgID == "" {
		return "", errors.New("org_id is required for caching")
	}
	if userID == "" || userID == "unknown" {
		return "", errors.New("valid user_id is required for caching")
	}

	// NOTE: reqID can be externally provided by the calling application and may be
	// the same across multiple endpoint requests, enabling cross-request caching
	cacheKey := hashCacheKey("workspace", reqID, orgID, userID)

	// Check cache
	if cached, found := r.workspaceCache.Get(cacheKey); found {
		log := utils.GetLogFromContextIfAvailable(ctx)
		workspaceID, ok := cached.(string)
		if !ok {
			// Type mismatch - delete bad entry and fall through to API
			if log != nil {
				log.Warnw("Workspace cache type mismatch, deleting entry",
					"request_id", reqID,
					"internal_request_id", utils.GetInternalRequestID(ctx),
					"org_id", orgID,
					"cache_key", cacheKey)
			}
			r.workspaceCache.Delete(cacheKey)
			// Fall through to fetch from API
		} else {
			if log != nil {
				log.Debugw("Workspace cache hit",
					"request_id", reqID,
					"internal_request_id", utils.GetInternalRequestID(ctx),
					"org_id", orgID,
					"cache_key", cacheKey,
					"workspace_id", workspaceID)
			}
			return workspaceID, nil
		}
	}

	// Cache miss - deduplicate concurrent API calls for the same key.
	// Use context.WithoutCancel to prevent one caller's timeout from failing all deduplicated callers.
	// Backend calls are still bounded by the RBAC client timeout configured at client construction.
	result, err, shared := r.workspaceFlight.Do(cacheKey, func() (interface{}, error) {
		callCtx := context.WithoutCancel(ctx)
		return r.GetDefaultWorkspaceID(callCtx, orgID)
	})
	if err != nil {
		return "", err
	}

	workspaceID, ok := result.(string)
	if !ok {
		return "", fmt.Errorf("unexpected type from singleflight workspace lookup: %T", result)
	}

	// Log when request was deduped
	if shared {
		log := utils.GetLogFromContextIfAvailable(ctx)
		if log != nil {
			log.Debugw("Workspace lookup deduplicated via singleflight",
				"request_id", reqID,
				"internal_request_id", utils.GetInternalRequestID(ctx),
				"org_id", orgID,
				"cache_key", cacheKey,
				"workspace_id", workspaceID)
		}
	}

	r.workspaceCache.Set(cacheKey, workspaceID, cache.DefaultExpiration)

	return workspaceID, nil
}

// CheckApplicationPermissionsWithCache performs application permission checks with caching
// Cache key is a hash of: request_id + org_id + user_id + workspace_id + service_filter
func (k *KesselClientWithCache) CheckApplicationPermissionsWithCache(ctx context.Context, workspaceID string, serviceFilter string, log *zap.SugaredLogger) ([]string, error) {
	reqID := request_id.GetReqID(ctx)
	xrhid := identity.GetIdentity(ctx)
	orgID := xrhid.Identity.OrgID
	userID := getUserIDFromContext(ctx)

	// Validate critical fields required for cache operation
	if reqID == "" {
		return nil, errors.New("request_id is required")
	}
	if orgID == "" {
		return nil, errors.New("org_id is required")
	}
	if workspaceID == "" {
		return nil, errors.New("workspace_id is required")
	}
	if userID == "" || userID == "unknown" {
		return nil, errors.New("valid user_id is required")
	}

	// NOTE: reqID can be externally provided by the calling application and may be
	// the same across multiple endpoint requests, enabling cross-request caching
	cacheKey := hashCacheKey("applications", reqID, orgID, userID, workspaceID, serviceFilter)

	// Check cache
	if cached, found := k.applicationCache.Get(cacheKey); found {
		allowedApps, ok := cached.([]string)
		if !ok {
			// Type mismatch - delete bad entry and fall through to permission check
			if log != nil {
				log.Warnw("Application cache type mismatch, deleting entry",
					"request_id", reqID,
					"internal_request_id", utils.GetInternalRequestID(ctx),
					"org_id", orgID,
					"cache_key", cacheKey)
			}
			k.applicationCache.Delete(cacheKey)
			// Fall through to check permissions via Kessel
		} else {
			if log != nil {
				log.Debugw("Application cache hit",
					"request_id", reqID,
					"internal_request_id", utils.GetInternalRequestID(ctx),
					"org_id", orgID,
					"allowed_apps", allowedApps,
					"cache_key", cacheKey)
			}
			return allowedApps, nil
		}
	}

	// Cache miss - deduplicate concurrent permission checks for the same key
	// Use context.WithoutCancel to prevent one caller's timeout from failing all deduplicated callers.
	result, err, shared := k.applicationFlight.Do(cacheKey, func() (interface{}, error) {
		callCtx := context.WithoutCancel(ctx)
		checkFunc := k.permissionCheckFunc
		if checkFunc == nil {
			checkFunc = CheckApplicationPermissions
		}
		return checkFunc(callCtx, workspaceID, serviceFilter, log)
	})
	if err != nil {
		return nil, err
	}

	allowedApps, ok := result.([]string)
	if !ok {
		return nil, fmt.Errorf("unexpected type from singleflight application permissions lookup: %T", result)
	}

	// Log when request was deduped
	if shared {
		log := utils.GetLogFromContextIfAvailable(ctx)
		if log != nil {
			log.Debugw("Application permissions lookup deduplicated via singleflight",
				"request_id", reqID,
				"internal_request_id", utils.GetInternalRequestID(ctx),
				"org_id", orgID,
				"workspace_id", workspaceID,
				"service_filter", serviceFilter,
				"cache_key", cacheKey)
		}
	}

	k.applicationCache.Set(cacheKey, allowedApps, cache.DefaultExpiration)

	return allowedApps, nil
}
