package service

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/3dev/photo/db"
	"github.com/3dev/photo/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

type mockPhotoRepo struct{ mock.Mock }

func (m *mockPhotoRepo) Create(ctx context.Context, p *model.Photo) error {
	return m.Called(ctx, p).Error(0)
}
func (m *mockPhotoRepo) FindByID(ctx context.Context, userID, photoID string) (*model.Photo, error) {
	a := m.Called(ctx, userID, photoID)
	if a.Get(0) == nil {
		return nil, a.Error(1)
	}
	return a.Get(0).(*model.Photo), a.Error(1)
}
func (m *mockPhotoRepo) List(ctx context.Context, userID, status string, page, limit int) ([]model.Photo, int64, int64, error) {
	a := m.Called(ctx, userID, status, page, limit)
	return a.Get(0).([]model.Photo), a.Get(1).(int64), a.Get(2).(int64), a.Error(3)
}
func (m *mockPhotoRepo) Save(ctx context.Context, p *model.Photo) error {
	return m.Called(ctx, p).Error(0)
}
func (m *mockPhotoRepo) Delete(ctx context.Context, userID, photoID string) error {
	return m.Called(ctx, userID, photoID).Error(0)
}
func (m *mockPhotoRepo) CountPhotosWithPerson(ctx context.Context, userID, personID string) (int64, error) {
	a := m.Called(ctx, userID, personID)
	return a.Get(0).(int64), a.Error(1)
}
func (m *mockPhotoRepo) FindAllTaggedFacePoints(ctx context.Context) ([]model.FaceVectorPoint, error) {
	a := m.Called(ctx)
	if a.Get(0) == nil {
		return nil, a.Error(1)
	}
	return a.Get(0).([]model.FaceVectorPoint), a.Error(1)
}
func (m *mockPhotoRepo) RenamePersonInFaces(ctx context.Context, userID, personID, newDisplay, newNormalized string, now time.Time) error {
	return m.Called(ctx, userID, personID, newDisplay, newNormalized, now).Error(0)
}
func (m *mockPhotoRepo) MergePersonInFaces(ctx context.Context, userID, sourceID, targetID, targetDisplay, targetNormalized string, now time.Time) error {
	return m.Called(ctx, userID, sourceID, targetID, targetDisplay, targetNormalized, now).Error(0)
}
func (m *mockPhotoRepo) ClearPersonFromFaces(ctx context.Context, userID, personID string, now time.Time) error {
	return m.Called(ctx, userID, personID, now).Error(0)
}

type mockPersonRepo struct{ mock.Mock }

func (m *mockPersonRepo) Create(ctx context.Context, person *model.Person) error {
	return m.Called(ctx, person).Error(0)
}
func (m *mockPersonRepo) FindByID(ctx context.Context, userID, personID string) (*model.Person, error) {
	a := m.Called(ctx, userID, personID)
	if a.Get(0) == nil {
		return nil, a.Error(1)
	}
	return a.Get(0).(*model.Person), a.Error(1)
}
func (m *mockPersonRepo) FindByNormalizedName(ctx context.Context, userID, normalized string) (*model.Person, error) {
	a := m.Called(ctx, userID, normalized)
	if a.Get(0) == nil {
		return nil, a.Error(1)
	}
	return a.Get(0).(*model.Person), a.Error(1)
}
func (m *mockPersonRepo) List(ctx context.Context, userID, prefix string) ([]model.Person, error) {
	a := m.Called(ctx, userID, prefix)
	return a.Get(0).([]model.Person), a.Error(1)
}
func (m *mockPersonRepo) SetPhotoCount(ctx context.Context, userID, personID string, count int64, now time.Time) error {
	return m.Called(ctx, userID, personID, count, now).Error(0)
}
func (m *mockPersonRepo) Rename(ctx context.Context, userID, personID, newDisplay, newNormalized string, now time.Time) error {
	return m.Called(ctx, userID, personID, newDisplay, newNormalized, now).Error(0)
}
func (m *mockPersonRepo) Delete(ctx context.Context, userID, personID string) error {
	return m.Called(ctx, userID, personID).Error(0)
}

type mockStorage struct{ mock.Mock }

func (m *mockStorage) Save(relPath string, data []byte) error {
	return m.Called(relPath, data).Error(0)
}
func (m *mockStorage) Open(relPath string) (io.ReadCloser, int64, error) {
	a := m.Called(relPath)
	if a.Get(0) == nil {
		return nil, 0, a.Error(2)
	}
	return a.Get(0).(io.ReadCloser), a.Get(1).(int64), a.Error(2)
}
func (m *mockStorage) Delete(relPath string) error {
	return m.Called(relPath).Error(0)
}
func (m *mockStorage) DeleteDir(relDir string) error {
	return m.Called(relDir).Error(0)
}

type mockPub struct{ mock.Mock }

func (m *mockPub) PublishUploaded(ctx context.Context, ev *model.PhotoUploadedEvent) error {
	return m.Called(ctx, ev).Error(0)
}
func (m *mockPub) PublishTagged(ctx context.Context, ev *model.PhotoTaggedEvent) error {
	return m.Called(ctx, ev).Error(0)
}
func (m *mockPub) PublishDeleted(ctx context.Context, ev *model.PhotoDeletedEvent) error {
	return m.Called(ctx, ev).Error(0)
}
func (m *mockPub) PublishPersonRenamed(ctx context.Context, ev *model.PersonRenamedEvent) error {
	return m.Called(ctx, ev).Error(0)
}
func (m *mockPub) PublishPersonMerged(ctx context.Context, ev *model.PersonMergedEvent) error {
	return m.Called(ctx, ev).Error(0)
}
func (m *mockPub) PublishPersonDeleted(ctx context.Context, ev *model.PersonDeletedEvent) error {
	return m.Called(ctx, ev).Error(0)
}

type mockVectorStore struct{ mock.Mock }

func (m *mockVectorStore) CountPoints(ctx context.Context) (uint64, error) {
	a := m.Called(ctx)
	return a.Get(0).(uint64), a.Error(1)
}
func (m *mockVectorStore) UpsertFace(ctx context.Context, pt model.FaceVectorPoint) error {
	return m.Called(ctx, pt).Error(0)
}
func (m *mockVectorStore) UpsertBatch(ctx context.Context, pts []model.FaceVectorPoint) error {
	return m.Called(ctx, pts).Error(0)
}
func (m *mockVectorStore) DeleteFace(ctx context.Context, faceID string) error {
	return m.Called(ctx, faceID).Error(0)
}
func (m *mockVectorStore) DeleteByPhoto(ctx context.Context, userID, photoID string) error {
	return m.Called(ctx, userID, photoID).Error(0)
}
func (m *mockVectorStore) DeleteByPerson(ctx context.Context, userID, personID string) error {
	return m.Called(ctx, userID, personID).Error(0)
}
func (m *mockVectorStore) UpdatePersonPayload(ctx context.Context, userID, oldPersonID, newPersonID, newPersonName string) error {
	return m.Called(ctx, userID, oldPersonID, newPersonID, newPersonName).Error(0)
}
func (m *mockVectorStore) SearchSimilar(ctx context.Context, userID string, embedding []float64, limit int, scoreThreshold float64) ([]model.VectorMatch, error) {
	a := m.Called(ctx, userID, embedding, limit, scoreThreshold)
	if a.Get(0) == nil {
		return nil, a.Error(1)
	}
	return a.Get(0).([]model.VectorMatch), a.Error(1)
}

func newTestPhotoSvc() (*PhotoService, *mockPhotoRepo, *mockPersonRepo, *mockStorage, *mockPub, *mockVectorStore, *SSEHub) {
	pr, pp, st, pub, vec, hub := new(mockPhotoRepo), new(mockPersonRepo), new(mockStorage), new(mockPub), new(mockVectorStore), NewSSEHub()
	svc := NewPhotoService(pr, pp, st, NewImageProcessor(5*1024*1024, 400), pub, hub, vec, 0.38, 5)
	return svc, pr, pp, st, pub, vec, hub
}

func TestPhotoService_UploadAndScan(t *testing.T) {
	ctx := context.Background()
	svc, pr, _, st, pub, vec, hub := newTestPhotoSvc()

	_, err := svc.UploadBatch(ctx, "u1", nil)
	require.ErrorIs(t, err, ErrInvalidInput)

	st.On("Save", mock.Anything, mock.Anything).Return(nil)
	st.On("Delete", mock.Anything).Return(nil)
	pr.On("Create", mock.Anything, mock.Anything).Return(nil)
	pub.On("PublishUploaded", mock.Anything, mock.Anything).Return(nil)

	res, err := svc.UploadBatch(ctx, "u1", []UploadFile{
		{Filename: "valid.jpg", Data: makeJPEG(t, 500, 400)},
		{Filename: "bad.txt", Data: []byte("not an image")},
	})
	require.NoError(t, err)
	assert.Len(t, res.Uploaded, 1)
	assert.Len(t, res.Rejected, 1)

	ch := hub.Subscribe("u1")
	defer hub.Unsubscribe("u1", ch)

	existing := &model.Photo{
		ID:     "p1",
		UserID: "u1",
		Status: model.PhotoStatusScanning,
		Faces:  []model.Face{{FaceID: "man1", Source: model.FaceSourceManual, Status: model.FaceStatusUntagged}},
	}
	pr.On("FindByID", mock.Anything, "u1", "p1").Return(existing, nil).Once()
	vec.On("SearchSimilar", mock.Anything, "u1", []float64{0.6, 0.8}, 5, 0.38).Return([]model.VectorMatch{
		{FaceID: "fac_ref", PersonID: "per_mary", PersonName: "Mary", Score: 0.9999},
	}, nil).Once()
	pr.On("Save", mock.Anything, mock.Anything).Return(nil).Once()
	err = svc.HandleScanned(ctx, model.PhotoScannedEvent{
		PhotoID: "p1", UserID: "u1", Status: "ok",
		Faces: []model.DetectedFace{{BBox: model.BBox{X: 0.1, Y: 0.1, W: 0.2, H: 0.2}, Confidence: 0.9, Embedding: []float64{0.6, 0.8}}},
	})
	require.NoError(t, err)
	assert.Equal(t, model.PhotoStatusNeedsTagging, existing.Status)
	assert.Len(t, existing.Faces, 2)
	assert.Equal(t, 2, existing.UntaggedCount)
	require.NotNil(t, existing.Faces[1].SuggestedPerson)
	assert.Equal(t, "Mary", existing.Faces[1].SuggestedPerson.PersonName)
	assert.InDelta(t, 1.0, existing.Faces[1].SuggestedPerson.Score, 1e-3)
	ev := <-ch
	assert.Equal(t, "photo.scanned", ev.Type)

	// GetPhoto refreshes suggestions dynamically for untagged faces with embeddings.
	untaggedWithEmb := &model.Photo{
		ID: "p_dyn", UserID: "u1", Status: model.PhotoStatusNeedsTagging,
		Faces: []model.Face{{FaceID: "fd1", Status: model.FaceStatusUntagged, Embedding: []float64{1, 0}}},
	}
	pr.On("FindByID", mock.Anything, "u1", "p_dyn").Return(untaggedWithEmb, nil).Once()
	vec.On("SearchSimilar", mock.Anything, "u1", []float64{1, 0}, 5, 0.38).Return([]model.VectorMatch{
		{FaceID: "fac_paul", PersonID: "per_paul", PersonName: "Paul", Score: 0.98},
	}, nil).Once()
	fetched, err := svc.GetPhoto(ctx, "u1", "p_dyn")
	require.NoError(t, err)
	require.NotNil(t, fetched.Faces[0].SuggestedPerson)
	assert.Equal(t, "Paul", fetched.Faces[0].SuggestedPerson.PersonName)

	// Deleted photo while scanning is ignored cleanly.
	pr.On("FindByID", mock.Anything, "u1", "gone").Return(nil, db.ErrNotFound).Once()
	require.NoError(t, svc.HandleScanned(ctx, model.PhotoScannedEvent{PhotoID: "gone", UserID: "u1", Status: "ok"}))

	// Scan failed marks scan_failed.
	errMsg := "corrupt"
	failPhoto := &model.Photo{ID: "p2", UserID: "u1", Status: model.PhotoStatusScanning}
	pr.On("FindByID", mock.Anything, "u1", "p2").Return(failPhoto, nil).Once()
	pr.On("Save", mock.Anything, mock.Anything).Return(nil).Once()
	require.NoError(t, svc.HandleScanned(ctx, model.PhotoScannedEvent{PhotoID: "p2", UserID: "u1", Status: "failed", Error: &errMsg}))
	assert.Equal(t, model.PhotoStatusScanFailed, failPhoto.Status)
}

func TestPhotoService_FacesAndMedia(t *testing.T) {
	ctx := context.Background()
	svc, pr, pp, st, pub, vec, _ := newTestPhotoSvc()

	photo := &model.Photo{
		ID: "p1", UserID: "u1", StoragePath: "u1/p1/n.jpg", ThumbnailPath: "u1/p1/t.jpg", ContentType: "image/jpeg",
		Faces: []model.Face{
			{FaceID: "f1", Source: model.FaceSourceDetected, Status: model.FaceStatusUntagged, Embedding: []float64{0.6, 0.8}},
		},
		UntaggedCount: 1,
		Status:        model.PhotoStatusNeedsTagging,
	}

	// OpenMedia
	pr.On("FindByID", mock.Anything, "u1", "p1").Return(photo, nil)
	st.On("Open", "u1/p1/t.jpg").Return(io.NopCloser(strings.NewReader("thumb")), int64(5), nil).Once()
	rc, size, ct, err := svc.OpenMedia(ctx, "u1", "p1", true)
	require.NoError(t, err)
	assert.Equal(t, int64(5), size)
	assert.Equal(t, "image/jpeg", ct)
	_ = rc.Close()

	// OpenMedia serves JPEG content-type for PNG thumbnail and PNG for original
	pngPhoto := &model.Photo{
		ID: "p_png", UserID: "u1", StoragePath: "u1/p_png/original.png", ThumbnailPath: "u1/p_png/thumb.jpg", ContentType: "image/png",
	}
	pr.On("FindByID", mock.Anything, "u1", "p_png").Return(pngPhoto, nil)
	st.On("Open", "u1/p_png/thumb.jpg").Return(io.NopCloser(strings.NewReader("thumb")), int64(5), nil).Once()
	rc, _, ct, err = svc.OpenMedia(ctx, "u1", "p_png", true)
	require.NoError(t, err)
	assert.Equal(t, "image/jpeg", ct)
	_ = rc.Close()
	st.On("Open", "u1/p_png/original.png").Return(io.NopCloser(strings.NewReader("png")), int64(3), nil).Once()
	rc, _, ct, err = svc.OpenMedia(ctx, "u1", "p_png", false)
	require.NoError(t, err)
	assert.Equal(t, "image/png", ct)
	_ = rc.Close()

	// TagFace creates new person
	pp.On("FindByNormalizedName", mock.Anything, "u1", "mary").Return(nil, db.ErrNotFound).Once()
	pp.On("Create", mock.Anything, mock.Anything).Return(nil).Once()
	pr.On("Save", mock.Anything, mock.Anything).Return(nil)
	pr.On("CountPhotosWithPerson", mock.Anything, "u1", mock.Anything).Return(int64(1), nil)
	pp.On("SetPhotoCount", mock.Anything, "u1", mock.Anything, int64(1), mock.Anything).Return(nil)
	pub.On("PublishTagged", mock.Anything, mock.Anything).Return(nil)
	vec.On("UpsertFace", mock.Anything, mock.MatchedBy(func(pt model.FaceVectorPoint) bool {
		return pt.FaceID == "f1" && pt.UserID == "u1" && pt.PhotoID == "p1" && pt.PersonName == "Mary"
	})).Return(nil).Once()

	updated, err := svc.TagFace(ctx, "u1", "p1", "f1", model.TagFaceRequest{Action: "tag", Name: " Mary "})
	require.NoError(t, err)
	assert.Equal(t, model.PhotoStatusReady, updated.Status)
	assert.Equal(t, 0, updated.UntaggedCount)

	// Invalid tag action & missing face
	_, err = svc.TagFace(ctx, "u1", "p1", "f1", model.TagFaceRequest{Action: "weird"})
	require.ErrorIs(t, err, ErrInvalidInput)
	_, err = svc.TagFace(ctx, "u1", "p1", "missing", model.TagFaceRequest{Action: "ignore"})
	require.ErrorIs(t, err, ErrNotFound)

	// Ignore previously tagged face publishes updated snapshot and removes vector
	vec.On("DeleteFace", mock.Anything, "f1").Return(nil).Once()
	updated, err = svc.TagFace(ctx, "u1", "p1", "f1", model.TagFaceRequest{Action: "ignore"})
	require.NoError(t, err)
	assert.Equal(t, model.FaceStatusIgnored, updated.Faces[0].Status)

	// AddManualFace validation & success
	_, err = svc.AddManualFace(ctx, "u1", "p1", model.AddManualFaceRequest{BBox: model.BBox{X: 0, Y: 0, W: 0.001, H: 0.1}})
	require.ErrorIs(t, err, ErrInvalidInput)
	_, err = svc.AddManualFace(ctx, "u1", "p1", model.AddManualFaceRequest{BBox: model.BBox{X: 0.9, Y: 0, W: 0.5, H: 0.2}})
	require.ErrorIs(t, err, ErrInvalidInput)

	pp.On("FindByNormalizedName", mock.Anything, "u1", "paul").Return(&model.Person{ID: "per_paul", DisplayName: "Paul", NormalizedName: "paul"}, nil).Once()
	updated, err = svc.AddManualFace(ctx, "u1", "p1", model.AddManualFaceRequest{BBox: model.BBox{X: 0.2, Y: 0.2, W: 0.2, H: 0.2}, Name: "Paul"})
	require.NoError(t, err)
	require.Len(t, updated.Faces, 2)
	manualID := updated.Faces[1].FaceID

	// Delete manual face removes it completely
	updated, err = svc.DeleteOrResetFace(ctx, "u1", "p1", manualID)
	require.NoError(t, err)
	assert.Len(t, updated.Faces, 1)

	// Reset detected face sets it back to untagged
	updated, err = svc.DeleteOrResetFace(ctx, "u1", "p1", "f1")
	require.NoError(t, err)
	assert.Equal(t, model.FaceStatusUntagged, updated.Faces[0].Status)
	assert.Equal(t, model.PhotoStatusNeedsTagging, updated.Status)

	// CompleteTagging ignores remaining untagged faces
	updated, err = svc.CompleteTagging(ctx, "u1", "p1")
	require.NoError(t, err)
	assert.Equal(t, model.PhotoStatusReady, updated.Status)

	// ListPhotos defaults pagination
	pr.On("List", mock.Anything, "u1", "all", 1, 24).Return([]model.Photo{*photo}, int64(1), int64(0), nil).Once()
	list, err := svc.ListPhotos(ctx, "u1", "all", 0, 500)
	require.NoError(t, err)
	assert.Equal(t, int64(1), list.Total)

	// DeletePhoto
	pr.On("Delete", mock.Anything, "u1", "p1").Return(nil).Once()
	st.On("DeleteDir", "u1/p1").Return(nil).Once()
	vec.On("DeleteByPhoto", mock.Anything, "u1", "p1").Return(nil).Once()
	pub.On("PublishDeleted", mock.Anything, mock.Anything).Return(nil).Once()
	require.NoError(t, svc.DeletePhoto(ctx, "u1", "p1"))
}

func TestPhotoService_PeopleRenameAndMerge(t *testing.T) {
	ctx := context.Background()
	svc, pr, pp, _, pub, vec, _ := newTestPhotoSvc()

	mary := &model.Person{ID: "per_1", UserID: "u1", DisplayName: "Mary", NormalizedName: "mary"}
	maryJane := &model.Person{ID: "per_2", UserID: "u1", DisplayName: "Mary Jane", NormalizedName: "mary jane"}

	pp.On("List", mock.Anything, "u1", "ma").Return([]model.Person{*mary}, nil).Once()
	people, err := svc.ListPeople(ctx, "u1", "ma")
	require.NoError(t, err)
	assert.Len(t, people, 1)

	// Rename validation
	_, err = svc.RenamePerson(ctx, "u1", "per_1", model.RenamePersonRequest{DisplayName: "   "})
	require.ErrorIs(t, err, ErrInvalidInput)

	// Rename success when target name free
	pp.On("FindByID", mock.Anything, "u1", "per_1").Return(mary, nil)
	pp.On("FindByNormalizedName", mock.Anything, "u1", "maria").Return(nil, db.ErrNotFound).Once()
	pp.On("Rename", mock.Anything, "u1", "per_1", "Maria", "maria", mock.Anything).Return(nil).Once()
	pr.On("RenamePersonInFaces", mock.Anything, "u1", "per_1", "Maria", "maria", mock.Anything).Return(nil).Once()
	vec.On("UpdatePersonPayload", mock.Anything, "u1", "per_1", "per_1", "Maria").Return(nil).Once()
	pub.On("PublishPersonRenamed", mock.Anything, mock.Anything).Return(nil).Once()

	renamed, err := svc.RenamePerson(ctx, "u1", "per_1", model.RenamePersonRequest{DisplayName: "Maria"})
	require.NoError(t, err)
	assert.Equal(t, "Maria", renamed.DisplayName)

	// Rename conflict without merge=true returns PersonExistsError
	pp.On("FindByNormalizedName", mock.Anything, "u1", "mary jane").Return(maryJane, nil)
	_, err = svc.RenamePerson(ctx, "u1", "per_1", model.RenamePersonRequest{DisplayName: "Mary Jane", Merge: false})
	var existsErr *PersonExistsError
	require.ErrorAs(t, err, &existsErr)
	assert.Equal(t, "per_2", existsErr.Existing.ID)

	// Rename with merge=true merges into existing person
	pp.On("FindByID", mock.Anything, "u1", "per_2").Return(maryJane, nil)
	pr.On("MergePersonInFaces", mock.Anything, "u1", "per_1", "per_2", "Mary Jane", "mary jane", mock.Anything).Return(nil).Once()
	pp.On("Delete", mock.Anything, "u1", "per_1").Return(nil).Once()
	pr.On("CountPhotosWithPerson", mock.Anything, "u1", "per_2").Return(int64(4), nil).Once()
	pp.On("SetPhotoCount", mock.Anything, "u1", "per_2", int64(4), mock.Anything).Return(nil).Once()
	vec.On("UpdatePersonPayload", mock.Anything, "u1", "per_1", "per_2", "Mary Jane").Return(nil).Once()
	pub.On("PublishPersonMerged", mock.Anything, mock.Anything).Return(nil).Once()

	merged, err := svc.RenamePerson(ctx, "u1", "per_1", model.RenamePersonRequest{DisplayName: "Mary Jane", Merge: true})
	require.NoError(t, err)
	assert.Equal(t, "per_2", merged.ID)
	assert.Equal(t, int64(4), merged.PhotoCount)

	// Cannot merge person into self
	_, err = svc.MergePerson(ctx, "u1", "per_1", "per_1")
	require.ErrorIs(t, err, ErrInvalidInput)

	// DeletePerson clears faces, deletes record, publishes event
	pp.On("FindByID", mock.Anything, "u1", "per_del").Return(&model.Person{ID: "per_del", NormalizedName: "ghost"}, nil).Once()
	pr.On("ClearPersonFromFaces", mock.Anything, "u1", "per_del", mock.Anything).Return(nil).Once()
	pp.On("Delete", mock.Anything, "u1", "per_del").Return(nil).Once()
	vec.On("DeleteByPerson", mock.Anything, "u1", "per_del").Return(nil).Once()
	pub.On("PublishPersonDeleted", mock.Anything, mock.Anything).Return(nil).Once()
	require.NoError(t, svc.DeletePerson(ctx, "u1", "per_del"))

	pp.On("FindByID", mock.Anything, "u1", "per_missing").Return(nil, db.ErrNotFound).Once()
	require.ErrorIs(t, svc.DeletePerson(ctx, "u1", "per_missing"), ErrNotFound)
}

func TestPhotoService_BackfillVectorsIfEmpty(t *testing.T) {
	ctx := context.Background()

	t.Run("nil vector store is no-op", func(t *testing.T) {
		svc := NewPhotoService(new(mockPhotoRepo), new(mockPersonRepo), new(mockStorage), NewImageProcessor(1024, 100), new(mockPub), NewSSEHub(), nil, 0, 0)
		n, err := svc.BackfillVectorsIfEmpty(ctx)
		require.NoError(t, err)
		assert.Equal(t, 0, n)
	})

	t.Run("skips when already populated", func(t *testing.T) {
		svc, _, _, _, _, vec, _ := newTestPhotoSvc()
		vec.On("CountPoints", mock.Anything).Return(uint64(10), nil).Once()
		n, err := svc.BackfillVectorsIfEmpty(ctx)
		require.NoError(t, err)
		assert.Equal(t, 0, n)
	})

	t.Run("backfills when empty", func(t *testing.T) {
		svc, pr, _, _, _, vec, _ := newTestPhotoSvc()
		pts := []model.FaceVectorPoint{{FaceID: "fac_1", UserID: "u1", PhotoID: "p1", PersonID: "per1", PersonName: "Mary", Embedding: []float64{0.6, 0.8}}}
		vec.On("CountPoints", mock.Anything).Return(uint64(0), nil).Once()
		pr.On("FindAllTaggedFacePoints", mock.Anything).Return(pts, nil).Once()
		vec.On("UpsertBatch", mock.Anything, pts).Return(nil).Once()
		n, err := svc.BackfillVectorsIfEmpty(ctx)
		require.NoError(t, err)
		assert.Equal(t, 1, n)
	})

	t.Run("returns error when count fails", func(t *testing.T) {
		svc, _, _, _, _, vec, _ := newTestPhotoSvc()
		vec.On("CountPoints", mock.Anything).Return(uint64(0), errors.New("qdrant down")).Once()
		n, err := svc.BackfillVectorsIfEmpty(ctx)
		require.ErrorContains(t, err, "count vectors failed")
		assert.Equal(t, 0, n)
	})

	t.Run("skips upsert when no tagged face points exist", func(t *testing.T) {
		svc, pr, _, _, _, vec, _ := newTestPhotoSvc()
		vec.On("CountPoints", mock.Anything).Return(uint64(0), nil).Once()
		pr.On("FindAllTaggedFacePoints", mock.Anything).Return([]model.FaceVectorPoint{}, nil).Once()
		n, err := svc.BackfillVectorsIfEmpty(ctx)
		require.NoError(t, err)
		assert.Equal(t, 0, n)
		vec.AssertNotCalled(t, "UpsertBatch", mock.Anything, mock.Anything)
	})

	t.Run("returns error when loading tagged face points fails", func(t *testing.T) {
		svc, pr, _, _, _, vec, _ := newTestPhotoSvc()
		vec.On("CountPoints", mock.Anything).Return(uint64(0), nil).Once()
		pr.On("FindAllTaggedFacePoints", mock.Anything).Return(nil, errors.New("mongo error")).Once()
		n, err := svc.BackfillVectorsIfEmpty(ctx)
		require.ErrorContains(t, err, "load tagged face points failed")
		assert.Equal(t, 0, n)
	})

	t.Run("returns error when upsert batch fails", func(t *testing.T) {
		svc, pr, _, _, _, vec, _ := newTestPhotoSvc()
		pts := []model.FaceVectorPoint{{FaceID: "fac_1", UserID: "u1", PhotoID: "p1", PersonID: "per1", PersonName: "Mary", Embedding: []float64{0.6, 0.8}}}
		vec.On("CountPoints", mock.Anything).Return(uint64(0), nil).Once()
		pr.On("FindAllTaggedFacePoints", mock.Anything).Return(pts, nil).Once()
		vec.On("UpsertBatch", mock.Anything, pts).Return(errors.New("upsert failed")).Once()
		n, err := svc.BackfillVectorsIfEmpty(ctx)
		require.ErrorContains(t, err, "backfill vectors failed")
		assert.Equal(t, 0, n)
	})
}

func TestPhotoService_QdrantDegradation(t *testing.T) {
	ctx := context.Background()
	qdrantErr := errors.New("qdrant unavailable")
	emb := []float64{0.6, 0.8}

	t.Run("GetPhoto returns photo without suggestion on search error", func(t *testing.T) {
		svc, pr, _, _, _, vec, _ := newTestPhotoSvc()
		photo := &model.Photo{
			ID:     "p1",
			UserID: "u1",
			Faces: []model.Face{
				{FaceID: "f1", Status: model.FaceStatusUntagged, Embedding: emb},
			},
		}
		pr.On("FindByID", mock.Anything, "u1", "p1").Return(photo, nil).Once()
		vec.On("SearchSimilar", mock.Anything, "u1", emb, 5, 0.38).Return(nil, qdrantErr).Once()

		got, err := svc.GetPhoto(ctx, "u1", "p1")
		require.NoError(t, err)
		assert.Nil(t, got.Faces[0].SuggestedPerson)
	})

	t.Run("TagFace tag and ignore succeed on upsert and delete errors", func(t *testing.T) {
		svc, pr, pp, _, pub, vec, _ := newTestPhotoSvc()
		photo := &model.Photo{
			ID:     "p1",
			UserID: "u1",
			Status: model.PhotoStatusNeedsTagging,
			Faces: []model.Face{
				{FaceID: "f1", Source: model.FaceSourceDetected, Status: model.FaceStatusUntagged, Embedding: emb},
			},
		}
		mary := &model.Person{ID: "per1", UserID: "u1", DisplayName: "Mary", NormalizedName: "mary"}

		pr.On("FindByID", mock.Anything, "u1", "p1").Return(photo, nil)
		pp.On("FindByNormalizedName", mock.Anything, "u1", "mary").Return(mary, nil).Once()
		pr.On("Save", mock.Anything, mock.Anything).Return(nil)
		vec.On("UpsertFace", mock.Anything, mock.Anything).Return(qdrantErr).Once()
		pr.On("CountPhotosWithPerson", mock.Anything, "u1", "per1").Return(int64(1), nil)
		pp.On("SetPhotoCount", mock.Anything, "u1", "per1", int64(1), mock.Anything).Return(nil)
		pub.On("PublishTagged", mock.Anything, mock.Anything).Return(nil)

		updated, err := svc.TagFace(ctx, "u1", "p1", "f1", model.TagFaceRequest{Action: "tag", Name: "Mary"})
		require.NoError(t, err)
		assert.Equal(t, model.FaceStatusTagged, updated.Faces[0].Status)

		vec.On("DeleteFace", mock.Anything, "f1").Return(qdrantErr).Once()
		updated, err = svc.TagFace(ctx, "u1", "p1", "f1", model.TagFaceRequest{Action: "ignore"})
		require.NoError(t, err)
		assert.Equal(t, model.FaceStatusIgnored, updated.Faces[0].Status)
	})

	t.Run("DeleteOrResetFace succeeds on delete face error", func(t *testing.T) {
		svc, pr, pp, _, pub, vec, _ := newTestPhotoSvc()
		photo := &model.Photo{
			ID:     "p1",
			UserID: "u1",
			Faces: []model.Face{
				{FaceID: "f1", Source: model.FaceSourceDetected, Status: model.FaceStatusTagged, PersonID: "per1", Embedding: emb},
			},
		}
		pr.On("FindByID", mock.Anything, "u1", "p1").Return(photo, nil).Once()
		pr.On("Save", mock.Anything, mock.Anything).Return(nil).Once()
		vec.On("DeleteFace", mock.Anything, "f1").Return(qdrantErr).Once()
		pr.On("CountPhotosWithPerson", mock.Anything, "u1", "per1").Return(int64(0), nil).Once()
		pp.On("SetPhotoCount", mock.Anything, "u1", "per1", int64(0), mock.Anything).Return(nil).Once()
		pub.On("PublishTagged", mock.Anything, mock.Anything).Return(nil).Once()

		updated, err := svc.DeleteOrResetFace(ctx, "u1", "p1", "f1")
		require.NoError(t, err)
		assert.Equal(t, model.FaceStatusUntagged, updated.Faces[0].Status)
	})

	t.Run("DeletePhoto succeeds on delete by photo error", func(t *testing.T) {
		svc, pr, _, st, pub, vec, _ := newTestPhotoSvc()
		photo := &model.Photo{ID: "p1", UserID: "u1", Version: 1}
		pr.On("FindByID", mock.Anything, "u1", "p1").Return(photo, nil).Once()
		pr.On("Delete", mock.Anything, "u1", "p1").Return(nil).Once()
		st.On("DeleteDir", mock.Anything).Return(nil).Once()
		vec.On("DeleteByPhoto", mock.Anything, "u1", "p1").Return(qdrantErr).Once()
		pub.On("PublishDeleted", mock.Anything, mock.Anything).Return(nil).Once()

		require.NoError(t, svc.DeletePhoto(ctx, "u1", "p1"))
	})

	t.Run("RenamePerson succeeds on payload update error", func(t *testing.T) {
		svc, pr, pp, _, pub, vec, _ := newTestPhotoSvc()
		mary := &model.Person{ID: "per1", UserID: "u1", DisplayName: "Mary", NormalizedName: "mary"}
		pp.On("FindByID", mock.Anything, "u1", "per1").Return(mary, nil).Once()
		pp.On("FindByNormalizedName", mock.Anything, "u1", "maria").Return(nil, db.ErrNotFound).Once()
		pp.On("Rename", mock.Anything, "u1", "per1", "Maria", "maria", mock.Anything).Return(nil).Once()
		pr.On("RenamePersonInFaces", mock.Anything, "u1", "per1", "Maria", "maria", mock.Anything).Return(nil).Once()
		vec.On("UpdatePersonPayload", mock.Anything, "u1", "per1", "per1", "Maria").Return(qdrantErr).Once()
		pub.On("PublishPersonRenamed", mock.Anything, mock.Anything).Return(nil).Once()

		renamed, err := svc.RenamePerson(ctx, "u1", "per1", model.RenamePersonRequest{DisplayName: "Maria"})
		require.NoError(t, err)
		assert.Equal(t, "Maria", renamed.DisplayName)
	})

	t.Run("MergePerson succeeds on payload update error", func(t *testing.T) {
		svc, pr, pp, _, pub, vec, _ := newTestPhotoSvc()
		src := &model.Person{ID: "per1", UserID: "u1", DisplayName: "Mary", NormalizedName: "mary"}
		dst := &model.Person{ID: "per2", UserID: "u1", DisplayName: "Mary Jane", NormalizedName: "mary jane"}
		pp.On("FindByID", mock.Anything, "u1", "per1").Return(src, nil).Once()
		pp.On("FindByID", mock.Anything, "u1", "per2").Return(dst, nil).Once()
		pr.On("MergePersonInFaces", mock.Anything, "u1", "per1", "per2", "Mary Jane", "mary jane", mock.Anything).Return(nil).Once()
		pp.On("Delete", mock.Anything, "u1", "per1").Return(nil).Once()
		pr.On("CountPhotosWithPerson", mock.Anything, "u1", "per2").Return(int64(2), nil).Once()
		pp.On("SetPhotoCount", mock.Anything, "u1", "per2", int64(2), mock.Anything).Return(nil).Once()
		vec.On("UpdatePersonPayload", mock.Anything, "u1", "per1", "per2", "Mary Jane").Return(qdrantErr).Once()
		pub.On("PublishPersonMerged", mock.Anything, mock.Anything).Return(nil).Once()

		merged, err := svc.MergePerson(ctx, "u1", "per1", "per2")
		require.NoError(t, err)
		assert.Equal(t, "per2", merged.ID)
	})

	t.Run("DeletePerson succeeds on delete by person error", func(t *testing.T) {
		svc, pr, pp, _, pub, vec, _ := newTestPhotoSvc()
		person := &model.Person{ID: "per1", UserID: "u1", DisplayName: "Mary", NormalizedName: "mary"}
		pp.On("FindByID", mock.Anything, "u1", "per1").Return(person, nil).Once()
		pr.On("ClearPersonFromFaces", mock.Anything, "u1", "per1", mock.Anything).Return(nil).Once()
		pp.On("Delete", mock.Anything, "u1", "per1").Return(nil).Once()
		vec.On("DeleteByPerson", mock.Anything, "u1", "per1").Return(qdrantErr).Once()
		pub.On("PublishPersonDeleted", mock.Anything, mock.Anything).Return(nil).Once()

		require.NoError(t, svc.DeletePerson(ctx, "u1", "per1"))
	})
}

func TestPhotoService_UploadPreservesOriginalsAndScanCopy(t *testing.T) {
	ctx := context.Background()

	t.Run("upright jpeg saves original without scan copy", func(t *testing.T) {
		svc, pr, _, st, pub, _, _ := newTestPhotoSvc()
		raw := makeJPEG(t, 400, 300)

		var savedPaths []string
		var savedOriginal []byte
		st.On("Save", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
			p := args.String(0)
			savedPaths = append(savedPaths, p)
			if strings.HasSuffix(p, "/original.jpg") {
				savedOriginal = args.Get(1).([]byte)
			}
		}).Return(nil)
		var created *model.Photo
		pr.On("Create", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
			created = args.Get(1).(*model.Photo)
		}).Return(nil).Once()
		var published *model.PhotoUploadedEvent
		pub.On("PublishUploaded", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
			published = args.Get(1).(*model.PhotoUploadedEvent)
		}).Return(nil).Once()

		res, err := svc.UploadBatch(ctx, "u1", []UploadFile{{Filename: "upright.jpg", Data: raw}})
		require.NoError(t, err)
		require.Len(t, res.Uploaded, 1)
		assert.Equal(t, raw, savedOriginal)
		assert.Len(t, savedPaths, 2)
		assert.True(t, strings.HasSuffix(created.StoragePath, "/original.jpg"))
		assert.Equal(t, "image/jpeg", created.ContentType)
		assert.Equal(t, int64(len(raw)), created.FileSize)
		assert.True(t, strings.HasSuffix(published.StoragePath, "/original.jpg"))
	})

	t.Run("png preserves original bytes and content type", func(t *testing.T) {
		svc, pr, _, st, pub, _, _ := newTestPhotoSvc()
		raw := makePNG(t, 200, 200)

		var savedOriginal []byte
		st.On("Save", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
			if strings.HasSuffix(args.String(0), "/original.png") {
				savedOriginal = args.Get(1).([]byte)
			}
		}).Return(nil)
		var created *model.Photo
		pr.On("Create", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
			created = args.Get(1).(*model.Photo)
		}).Return(nil).Once()
		var published *model.PhotoUploadedEvent
		pub.On("PublishUploaded", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
			published = args.Get(1).(*model.PhotoUploadedEvent)
		}).Return(nil).Once()

		res, err := svc.UploadBatch(ctx, "u1", []UploadFile{{Filename: "pic.png", Data: raw}})
		require.NoError(t, err)
		require.Len(t, res.Uploaded, 1)
		assert.Equal(t, raw, savedOriginal)
		assert.True(t, strings.HasSuffix(created.StoragePath, "/original.png"))
		assert.Equal(t, "image/png", created.ContentType)
		assert.True(t, strings.HasSuffix(published.StoragePath, "/original.png"))
	})

	t.Run("rotated jpeg saves original and temporary scan copy deleted on scan", func(t *testing.T) {
		svc, pr, _, st, pub, _, _ := newTestPhotoSvc()
		raw := injectJPEGEXIF(t, makeJPEG(t, 600, 300), 6, binary.BigEndian, false)

		var savedPaths []string
		var savedOriginal []byte
		st.On("Save", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
			p := args.String(0)
			savedPaths = append(savedPaths, p)
			if strings.HasSuffix(p, "/original.jpg") {
				savedOriginal = args.Get(1).([]byte)
			}
		}).Return(nil)
		var created *model.Photo
		pr.On("Create", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
			created = args.Get(1).(*model.Photo)
		}).Return(nil).Once()
		var published *model.PhotoUploadedEvent
		pub.On("PublishUploaded", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
			published = args.Get(1).(*model.PhotoUploadedEvent)
		}).Return(nil).Once()

		res, err := svc.UploadBatch(ctx, "u1", []UploadFile{{Filename: "rotated.jpg", Data: raw}})
		require.NoError(t, err)
		require.Len(t, res.Uploaded, 1)
		assert.Equal(t, raw, savedOriginal)
		assert.Len(t, savedPaths, 3)
		assert.True(t, strings.HasSuffix(created.StoragePath, "/original.jpg"))
		assert.Equal(t, 300, created.Width)
		assert.Equal(t, 600, created.Height)
		assert.True(t, strings.HasSuffix(published.StoragePath, "/scan.jpg"))

		pr.On("FindByID", mock.Anything, "u1", created.ID).Return(created, nil).Once()
		pr.On("Save", mock.Anything, mock.Anything).Return(nil).Once()
		st.On("Delete", "u1/"+created.ID+"/scan.jpg").Return(nil).Once()

		require.NoError(t, svc.HandleScanned(ctx, model.PhotoScannedEvent{PhotoID: created.ID, UserID: "u1", Status: "ok"}))
		st.AssertCalled(t, "Delete", "u1/"+created.ID+"/scan.jpg")
	})
}
