package identity

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	jwt "github.com/golang-jwt/jwt/v5"
)

const (
	embeddedCapabilityIssuer     = "sub2api:embedded-capability"
	embeddedCapabilityTokenUse   = "embedded_permission"
	embeddedCapabilityPermission = "custom_menu:access"
	embeddedCapabilityTTL        = 90 * time.Second
	embeddedCapabilityKeyContext = "sub2api/embedded-capability/signing-key/v1"
)

type EmbeddedCapabilityClaims struct {
	UserID       int64    `json:"user_id"`
	Role         string   `json:"role"`
	TokenVersion int64    `json:"token_version"`
	TokenUse     string   `json:"token_use"`
	MenuID       string   `json:"menu_id"`
	Origin       string   `json:"origin"`
	Permissions  []string `json:"permissions"`
	jwt.RegisteredClaims
}

type EmbeddedCapabilityIssueResult struct {
	Token     string
	ExpiresAt time.Time
	Target    domain.EmbeddedCapabilityTarget
}

func embeddedCapabilitySigningKey(secret string) []byte {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(embeddedCapabilityKeyContext))
	return mac.Sum(nil)
}

func (s *AuthService) IssueEmbeddedCapability(
	user *domain.User,
	target domain.EmbeddedCapabilityTarget,
) (*EmbeddedCapabilityIssueResult, error) {
	if s == nil || s.cfg == nil || user == nil || !user.IsActive() || strings.TrimSpace(s.cfg.JWT.Secret) == "" {
		return nil, appsettings.ErrEmbeddedCapabilityDenied
	}
	origin, err := appsettings.NormalizeEmbeddedCapabilityOrigin(target.Origin)
	if err != nil || target.MenuID == "" {
		return nil, appsettings.ErrEmbeddedCapabilityDenied
	}
	now := time.Now().UTC()
	expiresAt := now.Add(embeddedCapabilityTTL)
	jti, err := randomHexString(16)
	if err != nil {
		return nil, fmt.Errorf("generate embedded capability id: %w", err)
	}
	claims := &EmbeddedCapabilityClaims{
		UserID:       user.ID,
		Role:         user.Role,
		TokenVersion: resolvedTokenVersion(user),
		TokenUse:     embeddedCapabilityTokenUse,
		MenuID:       target.MenuID,
		Origin:       origin,
		Permissions:  []string{embeddedCapabilityPermission},
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    embeddedCapabilityIssuer,
			Subject:   strconv.FormatInt(user.ID, 10),
			Audience:  jwt.ClaimStrings{origin},
			ExpiresAt: jwt.NewNumericDate(expiresAt),
			NotBefore: jwt.NewNumericDate(now),
			IssuedAt:  jwt.NewNumericDate(now),
			ID:        jti,
		},
	}
	tokenString, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).
		SignedString(embeddedCapabilitySigningKey(s.cfg.JWT.Secret))
	if err != nil {
		return nil, fmt.Errorf("sign embedded capability: %w", err)
	}
	return &EmbeddedCapabilityIssueResult{
		Token:     tokenString,
		ExpiresAt: expiresAt,
		Target:    domain.EmbeddedCapabilityTarget{MenuID: target.MenuID, Origin: origin},
	}, nil
}

func (s *AuthService) VerifyEmbeddedCapability(
	ctx context.Context,
	tokenString string,
	audience string,
) (*EmbeddedCapabilityClaims, error) {
	if s == nil || s.cfg == nil || s.userRepo == nil || s.settingService == nil ||
		len(tokenString) == 0 || len(tokenString) > maxTokenLength {
		return nil, appsettings.ErrEmbeddedCapabilityInvalid
	}
	origin, err := appsettings.NormalizeEmbeddedCapabilityOrigin(audience)
	if err != nil {
		return nil, appsettings.ErrEmbeddedCapabilityInvalid
	}
	parser := jwt.NewParser(
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Name}),
		jwt.WithIssuer(embeddedCapabilityIssuer),
		jwt.WithAudience(origin),
		jwt.WithExpirationRequired(),
	)
	token, err := parser.ParseWithClaims(tokenString, &EmbeddedCapabilityClaims{}, func(token *jwt.Token) (any, error) {
		if token.Method != jwt.SigningMethodHS256 {
			return nil, appsettings.ErrEmbeddedCapabilityInvalid
		}
		return embeddedCapabilitySigningKey(s.cfg.JWT.Secret), nil
	})
	if err != nil || token == nil || !token.Valid {
		return nil, appsettings.ErrEmbeddedCapabilityInvalid
	}
	claims, ok := token.Claims.(*EmbeddedCapabilityClaims)
	if !ok || claims.TokenUse != embeddedCapabilityTokenUse || claims.UserID <= 0 ||
		claims.Subject != strconv.FormatInt(claims.UserID, 10) || claims.Origin != origin ||
		claims.MenuID == "" || len(claims.Permissions) != 1 || claims.Permissions[0] != embeddedCapabilityPermission {
		return nil, appsettings.ErrEmbeddedCapabilityInvalid
	}

	user, err := s.userRepo.GetByID(ctx, claims.UserID)
	if err != nil || user == nil || !user.IsActive() || user.Role != claims.Role ||
		resolvedTokenVersion(user) != claims.TokenVersion {
		return nil, appsettings.ErrEmbeddedCapabilityInvalid
	}
	if _, err := s.settingService.ResolveEmbeddedCapabilityTarget(ctx, claims.MenuID, origin, user.Role); err != nil {
		if errors.Is(err, appsettings.ErrEmbeddedCapabilityDenied) {
			return nil, appsettings.ErrEmbeddedCapabilityInvalid
		}
		return nil, err
	}
	return claims, nil
}
