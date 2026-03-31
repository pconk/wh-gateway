package middleware

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"wh-gateway/internal/pb"

	"github.com/vektah/gqlparser/v2/gqlerror"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type AuthContextKey string

const UserInfoKey AuthContextKey = "userInfo"
const TokenKey AuthContextKey = "token"

// GRPCCodeToHTTPStatus maps gRPC status codes to HTTP status codes.
// This is a helper function that might be better placed in a common helper package.
func GRPCCodeToHTTPStatus(code codes.Code) int {
	switch code {
	case codes.OK:
		return http.StatusOK
	case codes.Canceled:
		return http.StatusRequestTimeout
	case codes.Unknown:
		return http.StatusInternalServerError
	case codes.InvalidArgument:
		return http.StatusBadRequest
	case codes.DeadlineExceeded:
		return http.StatusGatewayTimeout
	case codes.NotFound:
		return http.StatusNotFound
	case codes.AlreadyExists:
		return http.StatusConflict
	case codes.PermissionDenied:
		return http.StatusForbidden
	case codes.Unauthenticated:
		return http.StatusUnauthorized
	case codes.ResourceExhausted:
		return http.StatusTooManyRequests
	case codes.FailedPrecondition:
		return http.StatusBadRequest
	case codes.Aborted:
		return http.StatusConflict
	case codes.OutOfRange:
		return http.StatusBadRequest
	case codes.Unimplemented:
		return http.StatusNotImplemented
	case codes.Internal:
		return http.StatusInternalServerError
	case codes.Unavailable:
		return http.StatusServiceUnavailable
	case codes.DataLoss:
		return http.StatusInternalServerError
	default:
		return http.StatusInternalServerError
	}
}

func AuthMiddleware(authClient pb.AuthServiceClient) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			authHeader := r.Header.Get("Authorization")
			if authHeader == "" {
				// gqlErr := gqlerror.Errorf("Authorization header is required")
				// gqlErr.Extensions = map[string]interface{}{"code": "UNAUTHENTICATED", "http_status": http.StatusUnauthorized}

				// w.Header().Set("Content-Type", "application/json")
				// w.WriteHeader(http.StatusUnauthorized)
				// json.NewEncoder(w).Encode(map[string]interface{}{
				// 	"errors": []*gqlerror.Error{gqlErr},
				// })

				// Biarkan request lewat tanpa menyuntikkan user info ke context.
				// Ini memungkinkan query Introspection (Doc) tetap berjalan.
				next.ServeHTTP(w, r)
				return
			}

			token := strings.TrimPrefix(authHeader, "Bearer ")

			// Panggil gRPC Auth Service untuk validasi
			resp, err := authClient.ValidateToken(r.Context(), &pb.ValidateTokenRequest{
				Token: token,
			})

			if err != nil {
				st, ok := status.FromError(err)
				if !ok {
					st = status.New(codes.Internal, "internal server error") // Fallback
				}

				gqlErr := gqlerror.Errorf("%s", st.Message())
				httpStatus := GRPCCodeToHTTPStatus(st.Code())
				gqlErr.Extensions = map[string]interface{}{"code": st.Code().String(), "http_status": httpStatus}

				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(httpStatus)
				json.NewEncoder(w).Encode(map[string]interface{}{
					"errors": []*gqlerror.Error{gqlErr},
				})
				return
			}

			// Simpan info user ke context
			ctx := r.Context()
			ctx = context.WithValue(ctx, UserInfoKey, resp)
			// Simpan token mentah agar bisa diteruskan ke service lain
			ctx = context.WithValue(ctx, TokenKey, token)

			// Tambahkan info user ke log trace group
			AddUserToLog(ctx, resp.Id, resp.Username, resp.Role)

			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func GetUserInfo(ctx context.Context) *pb.UserResponse {
	raw, _ := ctx.Value(UserInfoKey).(*pb.UserResponse)
	return raw
}

func GetToken(ctx context.Context) string {
	token, ok := ctx.Value(TokenKey).(string)
	if !ok {
		return ""
	}
	return token
}

// HasRole mengecek apakah user di context memiliki role yang diizinkan
func HasRole(ctx context.Context, requiredRole string) bool {
	user := GetUserInfo(ctx)
	if user == nil {
		return false
	}
	return strings.EqualFold(user.Role, requiredRole)
}
