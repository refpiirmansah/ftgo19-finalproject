package delivery

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"

	"service-rental/internal/domain"
	"service-rental/internal/usecase"
)

type Config struct {
	JWTSecret   string
	InternalKey string
	Ping        func() error
}

type handler struct{ s *usecase.Service }

// by memberi Service identitas pengguna untuk riwayat.
func (h handler) by(c *gin.Context) *usecase.Service {
	return h.s.As(domain.Actor{ID: user(c).ID, Source: "USER"})
}

// requestID memberi nomor pada tiap request supaya mudah dicari di log.
func requestID(c *gin.Context) {
	rid := c.GetHeader("X-Request-ID")
	if rid == "" || len(rid) > 64 {
		rid = rand.Text()
	}
	c.Set("request_id", rid)
	c.Header("X-Request-ID", rid)
	c.Next()
	log.Printf("request_id=%q %s %s status=%d", rid, c.Request.Method, c.FullPath(), c.Writer.Status())
}

// reply mengirim data, atau error dengan kode HTTP yang sesuai.
func reply(c *gin.Context, code int, data any, err error) {
	if err == nil {
		c.JSON(code, gin.H{"data": data})
		return
	}
	for target, status := range map[error]int{
		domain.ErrNotFound: 404, domain.ErrForbidden: 403, domain.ErrConflict: 409,
		domain.ErrInvalid: 400, domain.ErrUpstream: 502,
	} {
		if errors.Is(err, target) {
			if status == 502 { // penyebab asli dicatat supaya bisa dicari
				log.Printf("request_id=%q upstream: %v", c.GetString("request_id"), err)
			}
			c.JSON(status, gin.H{"error": target.Error()})
			return
		}
	}
	log.Printf("request_id=%q error: %v", c.GetString("request_id"), err)
	c.JSON(500, gin.H{"error": "terjadi kesalahan di server"})
}

// auth memeriksa token dan peran pemanggil.
func auth(secret string, roles ...string) gin.HandlerFunc {
	return func(c *gin.Context) {
		var claims struct {
			UserID     string `json:"user_id"`
			Role       string `json:"role"`
			HospitalID string `json:"hospital_id"`
			jwt.RegisteredClaims
		}
		raw, ok := strings.CutPrefix(c.GetHeader("Authorization"), "Bearer ")
		_, err := jwt.ParseWithClaims(raw, &claims, func(*jwt.Token) (any, error) { return []byte(secret), nil },
			jwt.WithValidMethods([]string{"HS256"}), jwt.WithExpirationRequired())
		if !ok || err != nil || !domain.ValidID(claims.UserID) ||
			(claims.Role == domain.RoleHospital && !domain.ValidID(claims.HospitalID)) {
			c.AbortWithStatusJSON(401, gin.H{"error": "token tidak valid"})
			return
		}
		if !slices.Contains(roles, claims.Role) {
			c.AbortWithStatusJSON(403, gin.H{"error": "peran tidak diizinkan"})
			return
		}
		c.Set("user", domain.User{ID: claims.UserID, Role: claims.Role, HospitalID: claims.HospitalID})
	}
}

// Data pemanggil dari token.
func user(c *gin.Context) domain.User { return c.MustGet("user").(domain.User) }

// id membaca UUID dari alamat, misalnya /contracts/{id}.
func id(c *gin.Context) (string, bool) {
	v := c.Param("id")
	if !domain.ValidID(v) {
		reply(c, 0, nil, domain.ErrInvalid)
		return "", false
	}
	return v, true
}

// Halaman dan jumlah data per halaman.
func paging(c *gin.Context) (page, limit int) {
	page, _ = strconv.Atoi(c.Query("page"))
	limit, _ = strconv.Atoi(c.Query("limit"))
	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 20
	}
	return page, limit
}

// Teks YYYY-MM-DD menjadi tanggal.
func date(value string) (time.Time, error) {
	t, err := time.ParseInLocation(time.DateOnly, value, time.Local)
	if err != nil {
		err = domain.ErrInvalid
	}
	return t, err
}

// Router mendaftarkan semua alamat API.
func Router(s *usecase.Service, cfg Config) *gin.Engine {
	h := handler{s}
	r := gin.Default()
	r.Use(requestID)

	r.GET("/health", func(c *gin.Context) {
		if err := cfg.Ping(); err != nil {
			c.JSON(503, gin.H{"status": "database mati"})
			return
		}
		c.JSON(200, gin.H{"status": "ok"})
	})
	r.StaticFile("/openapi.yaml", "docs/openapi.yaml")
	r.StaticFile("/swagger", "docs/swagger.html")

	v1 := r.Group("/api/v1")
	v1.POST("/payments/notification", h.notify) // dijaga tanda tangan Midtrans

	all := auth(cfg.JWTSecret, domain.RoleHospital, domain.RoleStaff, domain.RoleAdmin)
	vendor := auth(cfg.JWTSecret, domain.RoleStaff, domain.RoleAdmin)
	admin := auth(cfg.JWTSecret, domain.RoleAdmin)
	hospital := auth(cfg.JWTSecret, domain.RoleHospital)

	v1.POST("/contracts", vendor, h.create)
	v1.GET("/contracts", all, h.list)
	v1.GET("/contracts/:id", all, h.detail)
	v1.PATCH("/contracts/:id/activate", vendor, h.action((*usecase.Service).Activate))
	v1.PATCH("/contracts/:id/undo-activate", admin, h.action((*usecase.Service).UndoActivate))
	v1.PATCH("/contracts/:id/complete", vendor, h.close(domain.Completed))
	v1.PATCH("/contracts/:id/cancel", vendor, h.close(domain.Cancelled))
	v1.PATCH("/contracts/:id/terminate", admin, h.close(domain.Terminated))
	v1.POST("/contracts/:id/renew", auth(cfg.JWTSecret, domain.RoleHospital, domain.RoleAdmin), h.renew)
	v1.GET("/contracts/:id/invoices", all, h.invoices)

	v1.GET("/invoices", vendor, h.allInvoices)
	v1.POST("/invoices/:id/pay-link", hospital, h.payLink)
	v1.POST("/invoices/:id/check-status", all, h.checkStatus)
	v1.GET("/invoices/:id/transactions", all, h.history)
	v1.GET("/invoices/:id/receipt", all, h.receipt)
	v1.GET("/reports/transactions", admin, h.report)
	v1.GET("/reports/late-returns", vendor, h.lateReturns)
	v1.PATCH("/transactions/:id/refunded", admin, h.action((*usecase.Service).MarkRefunded))

	// Dipanggil Cloud Scheduler.
	jobs := v1.Group("/internal/jobs", func(c *gin.Context) {
		if subtle.ConstantTimeCompare([]byte(c.GetHeader("X-Internal-API-Key")), []byte(cfg.InternalKey)) != 1 {
			c.AbortWithStatusJSON(401, gin.H{"error": "kunci internal salah"})
		}
	})
	jobs.POST("/run", func(c *gin.Context) { reply(c, 200, "selesai", s.As(domain.Actor{Source: "JOB"}).RunJobs()) })
	jobs.POST("/reminders", func(c *gin.Context) {
		sent, err := s.Remind()
		reply(c, 200, gin.H{"sent": sent}, err)
	})
	return r
}

// Buat kontrak.
func (h handler) create(c *gin.Context) {
	var req struct {
		InquiryID string `json:"inquiry_id" binding:"required"`
		StartDate string `json:"start_date" binding:"required"`
	}
	if c.ShouldBindJSON(&req) != nil || !domain.ValidID(req.InquiryID) {
		reply(c, 0, nil, domain.ErrInvalid)
		return
	}
	start, err := date(req.StartDate)
	if err != nil {
		reply(c, 0, nil, err)
		return
	}
	data, err := h.by(c).Create(req.InquiryID, start)
	reply(c, http.StatusCreated, data, err)
}

// Daftar kontrak.
func (h handler) list(c *gin.Context) {
	page, limit := paging(c)
	data, err := h.s.List(user(c), page, limit)
	reply(c, 200, data, err)
}

// Detail kontrak.
func (h handler) detail(c *gin.Context) {
	if n, ok := id(c); ok {
		data, err := h.s.Get(user(c), n)
		reply(c, 200, data, err)
	}
}

// Endpoint yang hanya butuh ID.
func (h handler) action(do func(*usecase.Service, string) error) gin.HandlerFunc {
	return func(c *gin.Context) {
		if n, ok := id(c); ok {
			reply(c, 200, "berhasil", do(h.by(c), n))
		}
	}
}

// Selesai, batal, atau hentikan kontrak.
func (h handler) close(to string) gin.HandlerFunc {
	return h.action(func(s *usecase.Service, n string) error { return s.Close(n, to) })
}

// Perpanjang kontrak.
func (h handler) renew(c *gin.Context) {
	n, ok := id(c)
	if !ok {
		return
	}
	var req struct {
		Periods int    `json:"periods" binding:"required"`
		EndDate string `json:"current_end_date" binding:"required"`
	}
	if c.ShouldBindJSON(&req) != nil {
		reply(c, 0, nil, domain.ErrInvalid)
		return
	}
	data, err := h.by(c).Renew(user(c), n, req.Periods, req.EndDate)
	reply(c, 200, data, err)
}

// Tagihan satu kontrak.
func (h handler) invoices(c *gin.Context) {
	if n, ok := id(c); ok {
		data, err := h.s.Invoices(user(c), n)
		reply(c, 200, data, err)
	}
}

// Semua tagihan, untuk vendor.
func (h handler) allInvoices(c *gin.Context) {
	page, limit := paging(c)
	data, err := h.s.AllInvoices(c.Query("status"), page, limit)
	reply(c, 200, data, err)
}

// Minta link bayar.
func (h handler) payLink(c *gin.Context) {
	if n, ok := id(c); ok {
		data, err := h.by(c).PayLink(user(c), n)
		reply(c, 200, data, err)
	}
}

// Cek status pembayaran.
func (h handler) checkStatus(c *gin.Context) {
	if n, ok := id(c); ok {
		data, err := h.by(c).CheckStatus(user(c), n)
		reply(c, 200, data, err)
	}
}

// Riwayat transaksi tagihan.
func (h handler) history(c *gin.Context) {
	if n, ok := id(c); ok {
		data, err := h.s.History(user(c), n)
		reply(c, 200, data, err)
	}
}

// Daftar alat yang telat kembali.
func (h handler) lateReturns(c *gin.Context) {
	data, err := h.s.LateReturns()
	reply(c, 200, data, err)
}

// Laporan transaksi.
func (h handler) report(c *gin.Context) {
	from, err1 := date(c.Query("from"))
	to, err2 := date(c.Query("to"))
	if err := errors.Join(err1, err2); err != nil {
		reply(c, 0, nil, err)
		return
	}
	data, err := h.s.Report(from, to, c.Query("status"))
	reply(c, 200, data, err)
}

// Menerima notifikasi Midtrans.
func (h handler) notify(c *gin.Context) {
	var n usecase.Notification
	body, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, 64<<10))
	if err != nil || json.Unmarshal(body, &n) != nil {
		reply(c, 0, nil, domain.ErrInvalid)
		return
	}
	n.Raw = string(body)
	err = h.s.As(domain.Actor{Source: "WEBHOOK"}).Notify(n)
	// Tombol "test" di dashboard Midtrans mengirim order_id yang tidak ada.
	if errors.Is(err, domain.ErrNotFound) {
		err = nil
	}
	reply(c, 200, "diterima", err)
}
