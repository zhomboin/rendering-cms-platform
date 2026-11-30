package albums

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"rendering-cms-platform/backend/internal/database/dbgen"
)

func TestAlbumVisibilityTracksAssetStatus(t *testing.T) {
	ctx := context.Background()
	f := albumDatabaseFixture(t)
	cover := f.singlePhoto(t)
	if res := f.upload(t); res.Code != http.StatusCreated {
		t.Fatal(res.Body.String())
	}
	if err := f.handler.SetCoverPhoto(ctx, f.id, cover.PhotoID); err != nil {
		t.Fatal(err)
	}
	if err := f.handler.PublishAlbumRecord(ctx, f.id); err != nil {
		t.Fatal(err)
	}
	photos, err := f.queries.ListAlbumPhotos(ctx, f.id)
	if err != nil || len(photos) != 2 {
		t.Fatalf("seed photos: %v, %v", photos, err)
	}
	next := photos[1]
	change := func(id pgtype.UUID, status dbgen.AssetStatus) {
		t.Helper()
		_, err := f.queries.UpdateAssetStatus(ctx, dbgen.UpdateAssetStatusParams{
			AssetID: id, Status: status,
			DeletedAt: pgtype.Timestamptz{Time: time.Now(), Valid: status == dbgen.AssetStatusDeleted},
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	router := chi.NewRouter()
	f.handler.RegisterPublicReadRoutes(router)
	const slug = "test-album"
	listPhotos := func(etag string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("GET", "/api/v1/photos/"+slug+"/photos?limit=1", nil)
		req.Header.Set("If-None-Match", etag)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}
	previous := listPhotos("").Header().Get("ETag")
	for _, status := range []dbgen.AssetStatus{dbgen.AssetStatusArchived, dbgen.AssetStatusDeleted} {
		change(cover.AssetID, status)
		album, err := f.queries.GetPublishedPhotoAlbumBySlug(ctx, slug)
		if err != nil || album.CoverUrl != next.PublicUrl || album.PhotoCount != 1 {
			t.Fatalf("public album: %+v, %v", album, err)
		}
		index, err := f.queries.ListPublishedPhotoAlbums(ctx, dbgen.ListPublishedPhotoAlbumsParams{Limit: 1})
		if err != nil || len(index) != 1 || index[0].CoverUrl != next.PublicUrl || index[0].PhotoCount != 1 {
			t.Fatalf("public index: %+v, %v", index, err)
		}
		page := listPhotos(previous)
		var body struct {
			Data  []struct{ URL string }
			Total int
		}
		if page.Code != 200 || json.Unmarshal(page.Body.Bytes(), &body) != nil || body.Total != 1 || len(body.Data) != 1 || body.Data[0].URL != next.PublicUrl.String {
			t.Fatalf("public page: %d %s", page.Code, page.Body.String())
		}
		if res := listPhotos(page.Header().Get("ETag")); res.Code != 304 {
			t.Fatalf("stable page: %d", res.Code)
		}
		admin, err := f.queries.ListAlbumPhotos(ctx, f.id)
		if err != nil || len(admin) != 2 || mapAdminPhotos(admin)[0]["url"] != nil || admin[0].PhotoID != cover.PhotoID {
			t.Fatalf("management list: %+v, %v", admin, err)
		}
		mcp, err := f.queries.ListMCPPhotos(ctx, dbgen.ListMCPPhotosParams{AlbumID: f.id, Limit: 2})
		if err != nil || len(mcp) != 2 || mcp[0].PhotoID != cover.PhotoID || mcp[0].PublicUrl.Valid || mcp[1].PublicUrl != next.PublicUrl {
			t.Fatalf("MCP list: %+v, %v", mcp, err)
		}
	}
	change(next.AssetID, dbgen.AssetStatusArchived)
	album, err := f.queries.GetPublishedPhotoAlbumBySlug(ctx, slug)
	if err != nil || album.CoverUrl.Valid || album.PhotoCount != 0 {
		t.Fatalf("empty album: %+v, %v", album, err)
	}
	if _, err := f.queries.UnpublishPhotoAlbum(ctx, f.id); err != nil {
		t.Fatal(err)
	}
	if err := f.handler.PublishAlbumRecord(ctx, f.id); !errors.Is(err, ErrAlbumEmpty) {
		t.Fatalf("publish album without active photos: %v", err)
	}
	change(cover.AssetID, dbgen.AssetStatusActive)
	if err := f.handler.PublishAlbumRecord(ctx, f.id); err != nil {
		t.Fatal(err)
	}
	album, err = f.queries.GetPublishedPhotoAlbumBySlug(ctx, slug)
	if err != nil || album.CoverUrl != cover.PublicUrl || album.PhotoCount != 1 {
		t.Fatalf("restored album: %+v, %v", album, err)
	}
}

func TestPageOffsetBounds(t *testing.T) {
	for _, tc := range []struct {
		page, limit, want int
		ok                bool
	}{
		{1, 12, 0, true}, {math.MaxInt32, 1, math.MaxInt32 - 1, true},
		{math.MaxInt, 100, 0, false}, {math.MaxInt32, 2, 0, false}, {1, 0, 0, false},
	} {
		if got, ok := pageOffset(tc.page, tc.limit); got != tc.want || ok != tc.ok {
			t.Errorf("pageOffset(%d, %d) = (%d, %t)", tc.page, tc.limit, got, ok)
		}
	}
}
