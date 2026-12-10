package service

import (
	"context"

	"github.com/MACOS-DO/sub4api/internal/config"
	"github.com/MACOS-DO/sub4api/internal/pkg/pagination"
)

type teamKeysRepository interface {
	ListTeamKeys(context.Context, int64, *int64, pagination.PaginationParams, APIKeyListFilters) ([]APIKey, *pagination.PaginationResult, error)
	ListAllTeamKeys(context.Context, int64, *int64, APIKeyListFilters) ([]APIKey, error)
	GetOwnedTeamKeySecret(context.Context, int64, int64, int64) (string, error)
	MutateTeamKeys(context.Context, int64, int64, int64, func(context.Context) error) error
}

type teamKeyScope struct {
	teamID       int64
	generatedKey string
}
type teamKeyScopeContextKey struct{}

func teamKeyScopeFromContext(ctx context.Context) teamKeyScope {
	scope, _ := ctx.Value(teamKeyScopeContextKey{}).(teamKeyScope)
	return scope
}

func (s *APIKeyService) SetTeamRepository(repo TeamRepository) { s.teamRepo = repo }
func (s *APIKeyService) teamKeyRepo() (teamKeysRepository, error) {
	repo, ok := s.apiKeyRepo.(teamKeysRepository)
	if !ok || s.teamRepo == nil {
		return nil, ErrServiceUnavailable
	}
	if s.cfg != nil && s.cfg.RunMode == config.RunModeSimple {
		return nil, ErrTeamsDisabled
	}
	return repo, nil
}

func (s *APIKeyService) ListTeamAPIKeys(ctx context.Context, teamID, actor int64, params pagination.PaginationParams, filters APIKeyListFilters) ([]APIKey, *pagination.PaginationResult, error) {
	repo, err := s.teamKeyRepo()
	if err != nil {
		return nil, nil, err
	}
	member, err := s.teamRepo.GetMember(ctx, teamID, actor)
	if err != nil {
		return nil, nil, err
	}
	if member == nil || member.Status != TeamMemberStatusActive {
		return nil, nil, ErrTeamNotMember
	}
	var onlyUser *int64
	if member.Role == TeamRoleMember {
		onlyUser = &actor
	}
	if normalizedAPIKeySortBy(params.SortBy) == apiKeySortCurrentConcurrency {
		keys, err := repo.ListAllTeamKeys(ctx, teamID, onlyUser, filters)
		if err != nil {
			return nil, nil, err
		}
		s.fillCurrentConcurrency(ctx, keys)
		sortAPIKeysByCurrentConcurrency(keys, params.NormalizedSortOrder(pagination.SortOrderDesc))
		return paginateAPIKeys(keys, params), apiKeyPaginationResult(int64(len(keys)), params), nil
	}
	keys, result, err := repo.ListTeamKeys(ctx, teamID, onlyUser, params, filters)
	if err != nil {
		return nil, nil, err
	}
	s.fillCurrentConcurrency(ctx, keys)
	return keys, result, nil
}

func (s *APIKeyService) GetOwnedTeamAPIKeySecret(ctx context.Context, teamID, keyID, actor int64) (string, error) {
	repo, err := s.teamKeyRepo()
	if err != nil {
		return "", err
	}
	return repo.GetOwnedTeamKeySecret(ctx, teamID, keyID, actor)
}

func (s *APIKeyService) CreateTeamAPIKey(ctx context.Context, teamID, actor int64, req CreateAPIKeyRequest) (*APIKey, error) {
	repo, err := s.teamKeyRepo()
	if err != nil {
		return nil, err
	}
	if req.CustomKey != nil && *req.CustomKey != "" {
		return nil, ErrTeamInvalidInput
	}
	var key *APIKey
	req.FundingSource = "balance"
	err = repo.MutateTeamKeys(ctx, teamID, actor, 0, func(txCtx context.Context) error {
		var err error
		key, err = s.Create(context.WithValue(txCtx, teamKeyScopeContextKey{}, teamKeyScope{teamID: teamID}), actor, req)
		return err
	})
	if err != nil {
		return nil, err
	}
	s.InvalidateAuthCacheByKey(ctx, key.Key)
	return key, nil
}

func (s *APIKeyService) UpdateTeamAPIKey(ctx context.Context, teamID, keyID, actor int64, req UpdateAPIKeyRequest, rotate bool) (*APIKey, error) {
	repo, err := s.teamKeyRepo()
	if err != nil {
		return nil, err
	}
	var key *APIKey
	var previousKey string
	req.FundingSource = nil
	err = repo.MutateTeamKeys(ctx, teamID, actor, keyID, func(txCtx context.Context) error {
		previous, e := s.apiKeyRepo.GetByID(txCtx, keyID)
		if e != nil {
			return e
		}
		previousKey = previous.Key
		if (req.GroupID != nil || req.GroupIDs != nil) && previous.UserID != actor {
			user, err := s.userRepo.GetByID(txCtx, actor)
			if err != nil {
				return err
			}
			var routes []int64
			if req.GroupIDs != nil {
				routes = *req.GroupIDs
			}
			if _, _, err := s.validateAPIKeyGroupRoutes(txCtx, user, req.GroupID, routes); err != nil {
				return err
			}
		}
		scope := teamKeyScope{teamID: teamID}
		if rotate {
			// 管理员可以撤销其它成员的密钥，但不能为之签发明文凭据。
			if previous.UserID != actor {
				return ErrTeamForbidden
			}
			scope.generatedKey, e = s.GenerateKey()
			if e != nil {
				return e
			}
		}
		key, e = s.Update(context.WithValue(txCtx, teamKeyScopeContextKey{}, scope), keyID, previous.UserID, req)
		return e
	})
	if err != nil {
		return nil, err
	}
	s.InvalidateAuthCacheByKey(ctx, previousKey)
	s.InvalidateAuthCacheByKey(ctx, key.Key)
	return key, nil
}

func (s *APIKeyService) DeleteTeamAPIKey(ctx context.Context, teamID, keyID, actor int64) error {
	repo, err := s.teamKeyRepo()
	if err != nil {
		return err
	}
	var previous string
	if err := repo.MutateTeamKeys(ctx, teamID, actor, keyID, func(txCtx context.Context) error {
		key, e := s.apiKeyRepo.GetByID(txCtx, keyID)
		if e != nil {
			return e
		}
		previous = key.Key
		return s.apiKeyRepo.DeleteWithAudit(txCtx, keyID)
	}); err != nil {
		return err
	}
	s.InvalidateAuthCacheByKey(ctx, previous)
	return nil
}
