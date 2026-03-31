[![Go CI](https://github.com/pconk/wh-gateway/actions/workflows/ci.yml/badge.svg)](https://github.com/pconk/wh-gateway/actions/workflows/ci.yml)
![GraphQL](https://img.shields.io/badge/API-GraphQL-E10098?style=flat&logo=graphql)

------------------------------
### Warehouse Gateway (BFF) 🌐
**WH-Gateway** adalah API Gateway berbasis GraphQL yang berfungsi sebagai *Backend for Frontend* (BFF). Gateway ini mengagregasi berbagai microservices (Warehouse API, Auth, dan Audit) ke dalam satu titik akses yang efisien, aman, dan teroptimasi.

🚀 **Fitur Utama**

*   **GraphQL Aggregation**: Menggabungkan data dari berbagai sumber (REST & gRPC) dalam satu query tunggal.
*   **Hybrid Communication**:
    *   **gRPC**: Komunikasi performa tinggi ke *Auth Service* dan *Audit Service*.
    *   **REST Client**: Integrasi ke *Warehouse Management API*.
*   **Centralized Authentication**: Middleware yang memvalidasi token JWT ke *Auth Service* sebelum meneruskan request ke resolver.
*   **Distributed Tracing**: Propagasi `x-request-id` secara otomatis dari HTTP header ke metadata gRPC untuk pelacakan request antar-layanan (*End-to-End Tracing*).
*   **Security & DoS Protection**: 
    *   **Query Complexity Limit**: Membatasi berat query untuk mencegah resource exhaustion.
    *   **Fixed Depth Limit**: Mencegah query rekursif yang terlalu dalam.
*   **Unified Error Handling**: Pemetaan error gRPC/REST ke format standar GraphQL tanpa membocorkan detail teknis internal.

🚀 **Advanced Optimization**

📨 **Smart DataLoader (Batching & De-duplication)**
Mengatasi masalah *N+1 query* saat mengambil data relasional (seperti User di dalam Log Audit).
*   **De-duplication**: Jika 100 log merujuk pada User ID yang sama, Gateway hanya melakukan 1 pemanggilan unik ke gRPC.
*   **Custom Index Mapping**: Logika pemetaan canggih yang menjamin data dikembalikan ke posisi array yang tepat meskipun terdapat ID duplikat.

💾 **Global Intelligent Cache**
*   **Thread-Safe Cache**: Menggunakan `sync.Map` untuk menyimpan profil user lintas request guna meminimalkan beban pada *Auth Service*.
*   **TTL (Time To Live)**: Data cache otomatis basi setelah 10 menit.
*   **Background Reaper**: Goroutine otomatis yang membersihkan memori dari data expired setiap 15 menit.

---

🛠️ **Tech Stack**

*   **Language**: Go (Golang)
*   **GraphQL Engine**: gqlgen (Schema-first)
*   **Communication**: gRPC (Protobuf) & REST
*   **Router**: go-chi/chi (v5)
*   **Optimasi**: dataloader (v7)
*   **Logging**: slog (Structured Logging)

---

🏗 **Architecture Overview**

```text
      [ Frontend / Mobile / Insomnia ]
                    │
                    ▼
          ┌──────────────────┐
          │    WH-GATEWAY    │ (Port 8000/Configurable)
          └────────┬─────────┘
                   │
         ┌─────────┼──────────┐
         │         │          │
         ▼         ▼          ▼
  ┌──────────┐ ┌──────────┐ ┌───────────────┐
  │   AUTH   │ │  AUDIT   │ │ WAREHOUSE API │
  │ (gRPC)   │ │ (gRPC)   │ │    (REST)     │
  └──────────┘ └──────────┘ └───────────────┘
```

---

📁 **Struktur Project**

```text
.
├── cmd/api/main.go          # Entry point aplikasi
├── graph/                   # GraphQL Schema & Resolvers
├── internal/
│   ├── client/              # REST Client (Warehouse API)
│   ├── config/              # Configuration loader
│   ├── loader/              # DataLoader & Cache Logic (UserLoader)
│   ├── middleware/          # Auth, Logger, Tracing Interceptors
│   └── pb/                  # Generated gRPC Protobuf
└── proto/                   # File definisi .proto
```

---

🚥 **Endpoint Gateway**

| Method | Endpoint | Description |
| :--- | :--- | :--- |
| GET | `/` | GraphQL Playground (Interactive UI) |
| POST | `/query` | GraphQL Execution Endpoint |
| GET | `/health` | Health Check (Gateway & Downstream Status) |

---

⚙️ **Cara Menjalankan**

1.  **Environment Setup**:
    Buat file `.env` berdasarkan `.env.example`.
    ```bash
    APP_PORT=8082
    AUTH_SERVICE_ADDR=localhost:50051
    AUDIT_SERVICE_ADDR=localhost:50052
    WAREHOUSE_API_URL=http://localhost:8080
    ```

2.  **Generate GraphQL Code**:
    ```bash
    go run github.com/99designs/gqlgen generate
    ```

3.  **Run Application**:
    ```bash
    go mod tidy
    go run cmd/api/main.go
    ```

4.  **Menggunakan docker-compose**:
    ```bash
    1. docker network create warehouse-network #ini untuk buat network yang sama di semua service
    2. auth-service, audit-service, warehouse-api juga sudah download dan docker compose up -d --build
    3. docker compose up -d --build
    ```
5. **Testing bisa menggunakan api_test.http**
---
