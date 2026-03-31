package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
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
	args := m.Called(ctx, in)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*pb.UserResponse), args.Error(1)
}
func (m *mockAuthClient) GetUserProfile(ctx context.Context, in *pb.GetUserRequest, opts ...grpc.CallOption) (*pb.UserResponse, error) {
	return nil, nil
}
func (m *mockAuthClient) GetUsersByIds(ctx context.Context, in *pb.GetUsersRequest, opts ...grpc.CallOption) (*pb.UsersResponse, error) {
	return nil, nil
}

func TestAuthMiddleware(t *testing.T) {
	authClient := new(mockAuthClient)

	t.Run("Success Validation", func(t *testing.T) {
		expectedUser := &pb.UserResponse{Id: 123, Username: "pconk", Role: "admin"}
		authClient.On("ValidateToken", mock.Anything, &pb.ValidateTokenRequest{Token: "valid-token"}).
			Return(expectedUser, nil).Once()

		mw := AuthMiddleware(authClient)
		nextHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			user := GetUserInfo(r.Context())
			assert.Equal(t, expectedUser.Id, user.Id)
			assert.Equal(t, "valid-token", GetToken(r.Context()))
			w.WriteHeader(http.StatusOK)
		})

		req := httptest.NewRequest("POST", "/query", nil)
		req.Header.Set("Authorization", "Bearer valid-token")
		rec := httptest.NewRecorder()
		mw(nextHandler).ServeHTTP(rec, req)

		assert.Equal(t, http.StatusOK, rec.Code)
	})

	t.Run("Allow Anonymous - Missing Header", func(t *testing.T) {
		mw := AuthMiddleware(authClient)
		rec := httptest.NewRecorder()
		req := httptest.NewRequest("POST", "/query", nil)

		nextCalled := false
		nextHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			nextCalled = true
			user := GetUserInfo(r.Context())
			assert.Nil(t, user) // Verify no user info is injected
			w.WriteHeader(http.StatusOK)
		})

		mw(nextHandler).ServeHTTP(rec, req)

		assert.Equal(t, http.StatusOK, rec.Code)
		assert.True(t, nextCalled)
	})
}
