package loader

import (
	"context"
	"fmt"
	"net/http"
	"sync"
	"time"
	"wh-gateway/internal/pb"

	"github.com/graph-gophers/dataloader/v7"
)

// userCacheTTL menentukan berapa lama data user disimpan di memori
const userCacheTTL = 10 * time.Minute

type cachedUser struct {
	user   *pb.UserResponse
	expiry time.Time
}

func init() {
	// Background worker untuk membersihkan cache yang expired secara berkala setiap 15 menit
	go func() {
		ticker := time.NewTicker(15 * time.Minute)
		for range ticker.C {
			now := time.Now()
			userGlobalCache.Range(func(key, value any) bool {
				if item, ok := value.(cachedUser); ok && now.After(item.expiry) {
					userGlobalCache.Delete(key)
				}
				return true
			})
		}
	}()
}

// userGlobalCache menyimpan data user lintas request untuk mengurangi beban gRPC Auth Service
var userGlobalCache sync.Map

type ctxKey string

const loadersKey ctxKey = "dataloaders"

type Loaders struct {
	UserLoader *dataloader.Loader[int64, *pb.UserResponse]
}

func Middleware(authClient pb.AuthServiceClient) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := context.WithValue(r.Context(), loadersKey, &Loaders{
				UserLoader: dataloader.NewBatchedLoader(func(ctx context.Context, ids []int64) []*dataloader.Result[*pb.UserResponse] {
					results := make([]*dataloader.Result[*pb.UserResponse], len(ids))
					var missingIds []int64
					missingIdIndexes := make(map[int64][]int)

					// 1. Cek Global Cache dulu
					for i, id := range ids {
						hit := false
						if val, ok := userGlobalCache.Load(id); ok {
							item := val.(cachedUser)
							if time.Now().Before(item.expiry) {
								results[i] = &dataloader.Result[*pb.UserResponse]{Data: item.user}
								hit = true
							} else {
								// Hapus jika sudah expired (Check-on-Read)
								userGlobalCache.Delete(id)
							}
						}

						if !hit {
							if _, exists := missingIdIndexes[id]; !exists {
								missingIds = append(missingIds, id)
							}
							missingIdIndexes[id] = append(missingIdIndexes[id], i)
						}
					}

					// 2. Jika ada yang tidak ada di cache, panggil gRPC
					if len(missingIds) > 0 {
						resp, err := authClient.GetUsersByIds(ctx, &pb.GetUsersRequest{Ids: missingIds})
						if err != nil {
							for _, id := range missingIds {
								for _, idx := range missingIdIndexes[id] {
									results[idx] = &dataloader.Result[*pb.UserResponse]{Error: err}
								}
							}
						} else {
							for _, u := range resp.Users {
								// Simpan ke Global Cache untuk request berikutnya
								userGlobalCache.Store(u.Id, cachedUser{
									user:   u,
									expiry: time.Now().Add(userCacheTTL),
								})
								// Isi semua posisi di results yang mereferensikan user ini
								for _, idx := range missingIdIndexes[u.Id] {
									results[idx] = &dataloader.Result[*pb.UserResponse]{Data: u}
								}
							}
						}
					}

					// 3. Tangani ID yang tetap tidak ditemukan setelah panggil gRPC
					for i, res := range results {
						if res == nil {
							results[i] = &dataloader.Result[*pb.UserResponse]{Error: fmt.Errorf("user not found: %d", ids[i])}
						}
					}

					return results
				}),
			})
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func GetUser(ctx context.Context, userID int64) (*pb.UserResponse, error) {
	loaders := ctx.Value(loadersKey).(*Loaders)
	return loaders.UserLoader.Load(ctx, userID)()
}
