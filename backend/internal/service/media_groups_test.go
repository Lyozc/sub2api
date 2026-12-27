//go:build unit

package service

import (
	"context"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
	"github.com/stretchr/testify/require"
)

func TestMediaEntryKeyReuseAndIsolation(t *testing.T) {
	entries := []Group{{ID: 101, Name: "Images", Platform: MediaImage, Status: StatusActive}, {ID: 102, Name: "Videos", Platform: MediaVideo, Status: StatusActive}}
	repo := &ensureStudioAPIKeyRepo{}
	repo.list = func(_ context.Context, uid int64, _ pagination.PaginationParams, filters APIKeyListFilters) ([]APIKey, *pagination.PaginationResult, error) {
		require.Empty(t, filters.Status)
		for _, k := range repo.created {
			if k.UserID == uid && *k.GroupID == *filters.GroupID {
				return []APIKey{*k}, nil, nil
			}
		}
		return nil, nil, nil
	}
	svc := newEnsureStudioService(repo, entries)
	for _, idx := range []int{0, 0, 1, 0, 1} {
		k, err := svc.EnsureMediaKey(context.Background(), 7, &entries[idx])
		require.NoError(t, err)
		require.Equal(t, int64(idx+1), k.ID)
		require.Equal(t, entries[idx].ID, *k.GroupID)
	}
	repo.created[0].Status = StatusAPIKeyDisabled
	existing, err := svc.EnsureMediaKey(context.Background(), 7, &entries[0])
	require.NoError(t, err)
	require.Equal(t, StatusAPIKeyDisabled, existing.Status)
	require.Len(t, repo.created, 2)
}

func TestMediaEntryDoesNotGrantNewSources(t *testing.T) {
	groups := []Group{
		{ID: 1, Platform: MediaImage, Status: StatusActive},
		{ID: 2, Platform: MediaVideo, Status: StatusActive},
		{ID: 3, Platform: PlatformFlow, Status: StatusActive, AllowImageGeneration: true},
		{ID: 4, Platform: PlatformOpenAI, Status: StatusActive, AllowImageGeneration: true, IsExclusive: true},
	}
	svc := newEnsureStudioService(&ensureStudioAPIKeyRepo{}, groups)
	available, err := svc.GetAvailableGroups(context.Background(), 7)
	require.NoError(t, err)
	require.Nil(t, MediaEntry(available, MediaImage))
	require.NotNil(t, MediaEntry(available, MediaVideo))
	require.Len(t, available, 2)
	videos, err := svc.VideoStudioGroups(context.Background(), 7)
	require.NoError(t, err)
	require.Len(t, videos, 1)
	require.Equal(t, int64(3), videos[0].ID)
}
