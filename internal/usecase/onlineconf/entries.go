package onlineconf

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"kvmm/internal/domain"
	sessionusecase "kvmm/internal/usecase/session"
)

var (
	ErrForbidden     = errors.New("onlineconf admin access required")
	ErrInvalidEntry  = errors.New("invalid onlineconf entry")
	ErrInvalidAdmin  = errors.New("invalid onlineconf administrator")
	ErrEntryNotFound = domain.ErrOnlineConfEntryNotFound
	ErrEntryConflict = domain.ErrOnlineConfEntryConflict
	ErrAdminNotFound = domain.ErrOnlineConfAdminNotFound
	ErrAdminConflict = domain.ErrOnlineConfAdminConflict
)

var onlineConfNamePattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,127}$`)

type entryRepository interface {
	CreateEntry(context.Context, domain.CreateOnlineConfEntryParams) (domain.OnlineConfEntry, error)
	UpdateEntry(context.Context, string, domain.UpdateOnlineConfEntryParams) (domain.OnlineConfEntry, error)
	ReadEntry(context.Context, string) (domain.OnlineConfEntry, error)
	ReadEntryByScopeName(context.Context, domain.OnlineConfScope, string) (domain.OnlineConfEntry, error)
	ListEntries(context.Context, domain.OnlineConfScope, string) ([]domain.OnlineConfEntry, error)
	Snapshot(context.Context, domain.OnlineConfScope) (domain.OnlineConfSnapshot, error)
}

// EvaluateFlag показывает, применится ли конкретный feature flag к пользователю.
func (u *AdminUseCase) EvaluateFlag(
	ctx context.Context,
	sessionToken string,
	scope domain.OnlineConfScope,
	name string,
	profileUID string,
) (domain.FeatureFlagEvaluationResponse, error) {
	if _, err := u.authorizeRead(ctx, sessionToken); err != nil {
		return domain.FeatureFlagEvaluationResponse{}, err
	}
	if !isOnlineConfScope(scope) {
		return domain.FeatureFlagEvaluationResponse{}, fmt.Errorf("%w: unknown scope", ErrInvalidEntry)
	}
	name = strings.TrimSpace(name)
	profileUID = strings.ToLower(strings.TrimSpace(profileUID))
	if name == "" || profileUID == "" {
		return domain.FeatureFlagEvaluationResponse{}, fmt.Errorf("%w: name and profile_uid are required", ErrInvalidEntry)
	}
	entry, err := u.entries.ReadEntryByScopeName(ctx, scope, name)
	if err != nil {
		return domain.FeatureFlagEvaluationResponse{}, err
	}
	if entry.Kind != domain.OnlineConfEntryFlag || entry.Rollout == nil {
		return domain.FeatureFlagEvaluationResponse{}, fmt.Errorf("%w: entry must have kind flag", ErrInvalidEntry)
	}
	profileID, err := u.profiles.GetProfileIDByUID(ctx, profileUID)
	if err != nil {
		if errors.Is(err, domain.ErrProfileNotFound) {
			return domain.FeatureFlagEvaluationResponse{}, fmt.Errorf("%w: profile does not exist", ErrInvalidEntry)
		}
		return domain.FeatureFlagEvaluationResponse{}, err
	}
	bucket := domain.FeatureFlagBucket(profileID, scope, name)
	response := domain.FeatureFlagEvaluationResponse{
		Scope:      scope,
		Name:       name,
		ProfileUID: profileUID,
		Rollout:    *entry.Rollout,
		Bucket:     bucket,
	}
	if containsUID(entry.Exclude, profileUID) {
		response.Reason = "exclude"
		return response, nil
	}
	if containsUID(entry.Include, profileUID) {
		response.Enabled = true
		response.Reason = "include"
		return response, nil
	}
	response.Enabled = bucket < *entry.Rollout
	response.Reason = "rollout"
	return response, nil
}

type adminRepository interface {
	CreateAdmin(context.Context, domain.CreateOnlineConfAdminParams) (domain.OnlineConfAdmin, error)
	ReadAdminByProfileID(context.Context, int64) (domain.OnlineConfAdmin, error)
	ListAdmins(context.Context) ([]domain.OnlineConfAdmin, error)
	DeleteAdmin(context.Context, int64) error
}

type profileResolver interface {
	GetProfileIDByUID(context.Context, string) (int64, error)
}

// AdminUseCase содержит сценарии управления конфигурациями и feature flags из админки.
type AdminUseCase struct {
	entries   entryRepository
	admins    adminRepository
	sessions  *sessionusecase.UseCase
	profiles  profileResolver
	bootstrap ProfileIdentity
}

// NewAdminUseCase создаёт usecase административного API OnlineConf.
func NewAdminUseCase(
	entries entryRepository,
	admins adminRepository,
	sessions *sessionusecase.UseCase,
	profiles profileResolver,
	bootstrap ProfileIdentity,
) *AdminUseCase {
	return &AdminUseCase{
		entries:   entries,
		admins:    admins,
		sessions:  sessions,
		profiles:  profiles,
		bootstrap: bootstrap,
	}
}

// ListAdmins возвращает bootstrap и дополнительных администраторов OnlineConf.
func (u *AdminUseCase) ListAdmins(ctx context.Context, sessionToken string) ([]domain.OnlineConfAdmin, error) {
	if _, err := u.authorizeRead(ctx, sessionToken); err != nil {
		return nil, err
	}
	admins, err := u.admins.ListAdmins(ctx)
	if err != nil {
		return nil, err
	}
	bootstrap := domain.OnlineConfAdmin{
		ProfileUID:  u.bootstrap.UID,
		CreatedAt:   u.bootstrap.CreatedAt,
		IsBootstrap: true,
	}
	return append([]domain.OnlineConfAdmin{bootstrap}, admins...), nil
}

// GrantAdmin выдаёт обычному пользователю Nexly доступ к админке OnlineConf.
func (u *AdminUseCase) GrantAdmin(
	ctx context.Context,
	sessionToken string,
	csrfToken string,
	req domain.GrantOnlineConfAdminRequest,
) (domain.OnlineConfAdmin, error) {
	grantedByID, err := u.authorizeWrite(ctx, sessionToken, csrfToken)
	if err != nil {
		return domain.OnlineConfAdmin{}, err
	}
	profileUID := strings.ToLower(strings.TrimSpace(req.ProfileUID))
	if profileUID == "" {
		return domain.OnlineConfAdmin{}, fmt.Errorf("%w: profile_uid is required", ErrInvalidAdmin)
	}
	profileID, err := u.profiles.GetProfileIDByUID(ctx, profileUID)
	if err != nil {
		if errors.Is(err, domain.ErrProfileNotFound) {
			return domain.OnlineConfAdmin{}, fmt.Errorf("%w: profile does not exist", ErrInvalidAdmin)
		}
		return domain.OnlineConfAdmin{}, err
	}
	if profileID == u.bootstrap.ID {
		return domain.OnlineConfAdmin{}, fmt.Errorf("%w: bootstrap administrator already has access", ErrInvalidAdmin)
	}
	return u.admins.CreateAdmin(ctx, domain.CreateOnlineConfAdminParams{
		ProfileID:          profileID,
		ProfileUID:         profileUID,
		GrantedByProfileID: grantedByID,
	})
}

// RevokeAdmin отзывает дополнительный доступ пользователя к админке OnlineConf.
func (u *AdminUseCase) RevokeAdmin(
	ctx context.Context,
	sessionToken string,
	csrfToken string,
	profileUID string,
) error {
	if _, err := u.authorizeWrite(ctx, sessionToken, csrfToken); err != nil {
		return err
	}
	profileUID = strings.ToLower(strings.TrimSpace(profileUID))
	if profileUID == "" {
		return fmt.Errorf("%w: profile_uid is required", ErrInvalidAdmin)
	}
	profileID, err := u.profiles.GetProfileIDByUID(ctx, profileUID)
	if err != nil {
		if errors.Is(err, domain.ErrProfileNotFound) {
			return fmt.Errorf("%w: profile does not exist", ErrInvalidAdmin)
		}
		return err
	}
	if profileID == u.bootstrap.ID {
		return fmt.Errorf("%w: bootstrap administrator access cannot be revoked", ErrInvalidAdmin)
	}
	return u.admins.DeleteAdmin(ctx, profileID)
}

// CheckAccess проверяет, что пользователь текущей Nexly-сессии имеет доступ к админке.
func (u *AdminUseCase) CheckAccess(ctx context.Context, sessionToken string) error {
	_, err := u.authorizeRead(ctx, sessionToken)
	return err
}

// ListEntries возвращает конфигурации и feature flags с необязательной фильтрацией.
func (u *AdminUseCase) ListEntries(
	ctx context.Context,
	sessionToken string,
	scope domain.OnlineConfScope,
	query string,
) ([]domain.OnlineConfEntry, error) {
	if _, err := u.authorizeRead(ctx, sessionToken); err != nil {
		return nil, err
	}
	if scope != "" && !isOnlineConfScope(scope) {
		return nil, fmt.Errorf("%w: unknown scope", ErrInvalidEntry)
	}
	return u.entries.ListEntries(ctx, scope, query)
}

// CreateEntry создаёт новую конфигурацию или feature flag.
func (u *AdminUseCase) CreateEntry(
	ctx context.Context,
	sessionToken string,
	csrfToken string,
	req domain.CreateOnlineConfEntryRequest,
) (domain.OnlineConfEntry, error) {
	adminID, err := u.authorizeWrite(ctx, sessionToken, csrfToken)
	if err != nil {
		return domain.OnlineConfEntry{}, err
	}
	if err := validateNewEntry(req); err != nil {
		return domain.OnlineConfEntry{}, err
	}
	targets, err := u.resolveTargets(ctx, req.Include, req.Exclude)
	if err != nil {
		return domain.OnlineConfEntry{}, err
	}
	return u.entries.CreateEntry(ctx, domain.CreateOnlineConfEntryParams{
		Scope:              req.Scope,
		Name:               strings.TrimSpace(req.Name),
		Kind:               req.Kind,
		Value:              req.Value,
		Rollout:            req.Rollout,
		Targets:            targets,
		CreatedByProfileID: adminID,
	})
}

// UpdateEntry изменяет значение конфигурации, rollout или персональные правила feature flag.
func (u *AdminUseCase) UpdateEntry(
	ctx context.Context,
	sessionToken string,
	csrfToken string,
	entryUID string,
	req domain.UpdateOnlineConfEntryRequest,
) (domain.OnlineConfEntry, error) {
	adminID, err := u.authorizeWrite(ctx, sessionToken, csrfToken)
	if err != nil {
		return domain.OnlineConfEntry{}, err
	}
	entry, err := u.entries.ReadEntry(ctx, entryUID)
	if err != nil {
		return domain.OnlineConfEntry{}, err
	}

	if entry.Scope == domain.OnlineConfScopeFrontend && entry.Name == "demo_feed" && (req.Rollout != nil && *req.Rollout != 0 || req.Include != nil && len(*req.Include) > 1 || req.Exclude != nil && len(*req.Exclude) > 0) {
		return domain.OnlineConfEntry{}, fmt.Errorf("%w: demo_feed requires 0%% rollout and at most one included profile", ErrInvalidEntry)
	}
	params := domain.UpdateOnlineConfEntryParams{
		Value:              req.Value,
		Rollout:            req.Rollout,
		UpdatedByProfileID: adminID,
	}
	switch entry.Kind {
	case domain.OnlineConfEntryConfig:
		if req.Value == nil || req.Rollout != nil || req.Include != nil || req.Exclude != nil {
			return domain.OnlineConfEntry{}, fmt.Errorf("%w: config can update only value", ErrInvalidEntry)
		}
		if !json.Valid(*req.Value) {
			return domain.OnlineConfEntry{}, fmt.Errorf("%w: value must be valid JSON", ErrInvalidEntry)
		}
		if err := validateProductConfig(entry.Scope, entry.Name, *req.Value); err != nil {
			return domain.OnlineConfEntry{}, err
		}
	case domain.OnlineConfEntryFlag:
		if req.Value != nil || (req.Rollout == nil && req.Include == nil && req.Exclude == nil) {
			return domain.OnlineConfEntry{}, fmt.Errorf("%w: flag requires rollout or target changes", ErrInvalidEntry)
		}
		if req.Rollout != nil && (*req.Rollout < 0 || *req.Rollout > 100) {
			return domain.OnlineConfEntry{}, fmt.Errorf("%w: rollout must be between 0 and 100", ErrInvalidEntry)
		}
		if req.Include != nil || req.Exclude != nil {
			include, exclude := entry.Include, entry.Exclude
			if req.Include != nil {
				include = *req.Include
			}
			if req.Exclude != nil {
				exclude = *req.Exclude
			}
			targets, resolveErr := u.resolveTargets(ctx, include, exclude)
			if resolveErr != nil {
				return domain.OnlineConfEntry{}, resolveErr
			}
			params.ReplaceTargets = true
			params.Targets = targets
		}
	default:
		return domain.OnlineConfEntry{}, fmt.Errorf("%w: unknown entry kind", ErrInvalidEntry)
	}
	return u.entries.UpdateEntry(ctx, entryUID, params)
}

// Snapshot возвращает снимок scope для gRPC-контракта продуктовых сервисов.
func (u *AdminUseCase) Snapshot(ctx context.Context, scope domain.OnlineConfScope) (domain.OnlineConfSnapshot, error) {
	if !isOnlineConfScope(scope) {
		return domain.OnlineConfSnapshot{}, fmt.Errorf("%w: unknown scope", ErrInvalidEntry)
	}
	return u.entries.Snapshot(ctx, scope)
}

func (u *AdminUseCase) authorizeRead(ctx context.Context, sessionToken string) (int64, error) {
	profileID, _, err := u.sessions.Read(sessionToken)
	if err != nil {
		return 0, err
	}
	if err := u.ensureAdmin(ctx, profileID); err != nil {
		return 0, err
	}
	return profileID, nil
}

func (u *AdminUseCase) authorizeWrite(ctx context.Context, sessionToken, csrfToken string) (int64, error) {
	profileID, err := u.sessions.Authorize(sessionToken, csrfToken)
	if err != nil {
		return 0, err
	}
	if err := u.ensureAdmin(ctx, profileID); err != nil {
		return 0, err
	}
	return profileID, nil
}

func (u *AdminUseCase) ensureAdmin(ctx context.Context, profileID int64) error {
	if profileID == u.bootstrap.ID {
		return nil
	}
	if _, err := u.admins.ReadAdminByProfileID(ctx, profileID); err != nil {
		if errors.Is(err, domain.ErrOnlineConfAdminNotFound) {
			return ErrForbidden
		}
		return err
	}
	return nil
}

func validateNewEntry(req domain.CreateOnlineConfEntryRequest) error {
	if !isOnlineConfScope(req.Scope) {
		return fmt.Errorf("%w: unknown scope", ErrInvalidEntry)
	}
	name := strings.TrimSpace(req.Name)
	if req.Scope == domain.OnlineConfScopeFrontend && name == "demo_feed" && (req.Kind != domain.OnlineConfEntryFlag || req.Rollout == nil || *req.Rollout != 0 || len(req.Include) > 1 || len(req.Exclude) > 0) {
		return fmt.Errorf("%w: demo_feed requires 0%% rollout and at most one included profile", ErrInvalidEntry)
	}
	if !onlineConfNamePattern.MatchString(name) {
		return fmt.Errorf("%w: name must contain lowercase latin letters, digits and _", ErrInvalidEntry)
	}
	switch req.Kind {
	case domain.OnlineConfEntryConfig:
		if len(req.Value) == 0 || !json.Valid(req.Value) || req.Rollout != nil || len(req.Include) > 0 || len(req.Exclude) > 0 {
			return fmt.Errorf("%w: config requires only valid JSON value", ErrInvalidEntry)
		}
		if req.Scope == domain.OnlineConfScopePosts && name == "likes_enabled" {
			return fmt.Errorf("%w: posts.likes_enabled must have kind flag", ErrInvalidEntry)
		}
		return validateProductConfig(req.Scope, name, req.Value)
	case domain.OnlineConfEntryFlag:
		if len(req.Value) > 0 || req.Rollout == nil || *req.Rollout < 0 || *req.Rollout > 100 {
			return fmt.Errorf("%w: flag requires rollout between 0 and 100", ErrInvalidEntry)
		}
		if req.Scope == domain.OnlineConfScopePosts && name == "likes_enabled" {
			return nil
		}
		return nil
	default:
		return fmt.Errorf("%w: kind must be config or flag", ErrInvalidEntry)
	}
}

func validateProductConfig(scope domain.OnlineConfScope, name string, value json.RawMessage) error {
	if scope != domain.OnlineConfScopePosts || name != "max_text_length" {
		return nil
	}
	var length int
	if err := json.Unmarshal(value, &length); err != nil || length < 1 || length > 2048 {
		return fmt.Errorf("%w: posts.max_text_length must be an integer between 1 and 2048", ErrInvalidEntry)
	}
	return nil
}

func (u *AdminUseCase) resolveTargets(
	ctx context.Context,
	include []string,
	exclude []string,
) ([]domain.OnlineConfFlagTarget, error) {
	targets := make([]domain.OnlineConfFlagTarget, 0, len(include)+len(exclude))
	seen := make(map[string]struct{}, len(include)+len(exclude))
	appendTargets := func(values []string, mode domain.OnlineConfFlagTargetMode) error {
		for _, value := range values {
			uid := strings.ToLower(strings.TrimSpace(value))
			if uid == "" {
				return fmt.Errorf("%w: profile UUID is required", ErrInvalidEntry)
			}
			if _, exists := seen[uid]; exists {
				return fmt.Errorf("%w: profile UUID cannot be repeated in include or exclude", ErrInvalidEntry)
			}
			profileID, err := u.profiles.GetProfileIDByUID(ctx, uid)
			if err != nil {
				if errors.Is(err, domain.ErrProfileNotFound) {
					return fmt.Errorf("%w: profile %s does not exist", ErrInvalidEntry, uid)
				}
				return err
			}
			seen[uid] = struct{}{}
			targets = append(targets, domain.OnlineConfFlagTarget{ProfileID: profileID, ProfileUID: uid, Mode: mode})
		}
		return nil
	}
	if err := appendTargets(include, domain.OnlineConfTargetInclude); err != nil {
		return nil, err
	}
	if err := appendTargets(exclude, domain.OnlineConfTargetExclude); err != nil {
		return nil, err
	}
	return targets, nil
}

func isOnlineConfScope(scope domain.OnlineConfScope) bool {
	switch scope {
	case domain.OnlineConfScopeFrontend,
		domain.OnlineConfScopeAuth,
		domain.OnlineConfScopeUser,
		domain.OnlineConfScopePosts,
		domain.OnlineConfScopeCommunity,
		domain.OnlineConfScopeBackend:
		return true
	default:
		return false
	}
}

func containsUID(values []string, value string) bool {
	for _, item := range values {
		if item == value {
			return true
		}
	}
	return false
}

// AuthorizeStickerWrite проверяет права администратора и CSRF перед изменением стикерпаков.
func (u *AdminUseCase) AuthorizeStickerWrite(ctx context.Context, sessionToken, csrfToken string) error {
	_, err := u.authorizeWrite(ctx, sessionToken, csrfToken)
	return err
}
