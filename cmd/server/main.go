package main

import (
	"log"
	"net/http"

	"coldchain/internal/clock"
	"coldchain/internal/httpapi"
	"coldchain/internal/service"
	"coldchain/internal/store"
)

func main() {
	memStore := store.NewMemoryStore()
	svc := service.NewService(memStore, clock.RealClock{})
	handler := httpapi.NewHandler(svc)

	log.Println("冷链药箱温控服务启动 :8080")
	if err := http.ListenAndServe(":8080", handler); err != nil {
		log.Fatal(err)
	}
}
