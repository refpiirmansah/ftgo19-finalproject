package main

import (
	"cmp"
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"
	_ "time/tzdata"

	"github.com/joho/godotenv"

	"service-rental/internal/client"
	"service-rental/internal/delivery"
	"service-rental/internal/domain"
	"service-rental/internal/repository"
	"service-rental/internal/usecase"
)

// must menghentikan program kalau pengaturan penting belum diisi.
func must(key string) string {
	v := os.Getenv(key)
	if v == "" {
		log.Fatalf("%s belum diisi di .env", key)
	}
	return v
}

// main menyiapkan semua bagian lalu menyalakan server.
func main() {
	_ = godotenv.Load()

	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		log.Fatal(err)
	}
	time.Local = loc

	repo, err := repository.Open(must("DB_DSN"))
	if err != nil {
		log.Fatal(err)
	}

	other := client.Services{
		InquiryURL:   os.Getenv("INQUIRY_URL"),
		EquipmentURL: os.Getenv("EQUIPMENT_URL"),
		NotifyURL:    os.Getenv("NOTIFY_URL"),
		InternalKey:  must("INTERNAL_API_KEY"),
	}
	hours, err := strconv.Atoi(cmp.Or(os.Getenv("PAYMENT_DEADLINE_HOURS"), "24"))
	if err != nil {
		log.Fatal("PAYMENT_DEADLINE_HOURS harus angka")
	}
	s := &usecase.Service{
		PaymentDeadline: time.Duration(hours) * time.Hour,
		Repo:            repo, Inquiries: other, Equipment: other, Notifier: other, Now: time.Now,
		RequirePayment: os.Getenv("REQUIRE_FIRST_PAYMENT") == "true",
		Gateway: client.Midtrans{
			ServerKey: must("MIDTRANS_SERVER_KEY"),
			SnapURL:   cmp.Or(os.Getenv("MIDTRANS_SNAP_URL"), "https://app.sandbox.midtrans.com"),
			APIURL:    cmp.Or(os.Getenv("MIDTRANS_API_URL"), "https://api.sandbox.midtrans.com"),
		},
	}
	if os.Getenv("MOCK_SERVICES") == "true" {
		s.Inquiries, s.Equipment = client.Mock{}, client.Mock{}
		log.Print("PERHATIAN: layanan Tawar dan Alat memakai data pura-pura")
	}

	// Tugas berkala di dalam aplikasi (untuk lokal; di Cloud Run pakai Cloud Scheduler).
	go func() {
		for range time.Tick(5 * time.Minute) {
			if err := s.As(domain.Actor{Source: "JOB"}).RunJobs(); err != nil {
				log.Print(err)
			}
		}
	}()

	r := delivery.Router(s, delivery.Config{
		JWTSecret: must("JWT_SECRET"), InternalKey: other.InternalKey, Ping: repo.Ping,
	})
	serve(&http.Server{
		Addr:    ":" + cmp.Or(os.Getenv("PORT"), "8084"),
		Handler: r,
		// Batas waktu supaya koneksi lambat tidak menumpuk.
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       60 * time.Second,
	})
}

// serve menjalankan server; saat diminta berhenti, request yang berjalan diselesaikan dulu.
func serve(srv *http.Server) {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go func() {
		if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
			log.Fatal(err)
		}
	}()
	log.Print("server jalan di ", srv.Addr)

	<-ctx.Done()
	log.Print("mematikan server...")
	wait, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(wait); err != nil {
		log.Print(err)
	}
}
