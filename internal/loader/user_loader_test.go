package loader

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"wh-gateway/internal/pb"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"google.golang.org/grpc"
)

type mockAuthClient struct {
	mock.Mock
}

func (m *mockAuthClient) ValidateToken(ctx context.Context, in *pb.ValidateTokenRequest, opts ...grpc.CallOption) (*pb.UserResponse, error) {
	return nil, nil
}
func (m *mockAuthClient) GetUserProfile(ctx context.Context, in *pb.GetUserRequest, opts ...grpc.CallOption) (*pb.UserResponse, error) {
	return nil, nil
}
func (m *mockAuthClient) GetUsersByIds(ctx context.Context, in *pb.GetUsersRequest, opts ...grpc.CallOption) (*pb.UsersResponse, error) {
	args := m.Called(ctx, in)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*pb.UsersResponse), args.Error(1)
}

func TestUserLoader(t *testing.T) {
	// Reset global cache untuk isolasi test
	userGlobalCache = sync.Map{}
	authClient := new(mockAuthClient)

	t.Run("De-duplication and Index Mapping", func(t *testing.T) {
		expectedUser := &pb.UserResponse{Id: 1, Username: "admin"}

		// Ekspektasi: Meskipun dipanggil berkali-kali, gRPC hanya dipanggil SEKALI dengan ID unik
		authClient.On("GetUsersByIds", mock.Anything, &pb.GetUsersRequest{Ids: []int64{1}}).Return(&pb.UsersResponse{
			Users: []*pb.UserResponse{expectedUser},
		}, nil).Once()

		mw := Middleware(authClient)
		srv := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := r.Context()

			// Simulasi pemanggilan paralel untuk ID yang sama (ID: 1)
			wg := sync.WaitGroup{}
			wg.Add(2)

			var u1, u2 *pb.UserResponse
			go func() {
				defer wg.Done()
				u1, _ = GetUser(ctx, 1)
			}()
			go func() {
				defer wg.Done()
				u2, _ = GetUser(ctx, 1)
			}()

			wg.Wait()

			assert.NotNil(t, u1)
			assert.Equal(t, u1.Id, u2.Id)
			assert.Equal(t, "admin", u1.Username)
		}))

		req := httptest.NewRequest("POST", "/query", nil)
		srv.ServeHTTP(httptest.NewRecorder(), req)
		authClient.AssertExpectations(t)
	})

	t.Run("Cache Hit Strategy", func(t *testing.T) {
		// ID 1 sudah ada di cache dari test sebelumnya
		// gRPC GetUsersByIds tidak boleh dipanggil lagi (AssertExpectations akan gagal jika dipanggil)

		mw := Middleware(authClient)
		srv := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			u, err := GetUser(r.Context(), 1)
			assert.NoError(t, err)
			assert.Equal(t, "admin", u.Username)
		}))

		req := httptest.NewRequest("POST", "/query", nil)
		srv.ServeHTTP(httptest.NewRecorder(), req)

		// Total call ke gRPC tetap 1 (dari subtest pertama)
		authClient.AssertNumberOfCalls(t, "GetUsersByIds", 1)
	})
}
